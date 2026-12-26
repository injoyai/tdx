// Package finance 下载、按需读取和离线解析通达信专业财务包和股票数据包。
//
// 下载保留原文件。在线查询、本地读取和 DAT 解析统一在解码时换算单位。
// 金额用元，股票用股，基金用份，合约用张，百分比用百分点。
// 数值由文件中的 float32 提升为 float64 后换算。按倍率换算的股数、份数、
// 户数和笔数四舍五入到整数，金额和价格不取整。源文件已丢失的精度无法恢复。
// 未确认含义的编号按文件数值返回，不推断倍率。
package finance

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 仅支持官方的两种归档。
const (
	Reports = "tdxfin.zip"
	Stocks  = "tdxgp.zip"
)

var client = &http.Client{
	Timeout:       90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// remote 在一次读取期间始终使用 HEAD 确认的同一个版本。
type remote struct {
	ctx      context.Context
	url, tag string
	size     int64
	mu       sync.Mutex
	start    int64
	data     []byte
}

func connect(ctx context.Context, name string) (*remote, error) {
	if name != Reports && name != Stocks {
		return nil, fmt.Errorf("未知财务包 %q", name)
	}
	url := "https://data.tdx.com.cn/vipdoc/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	tag := res.Header.Get("ETag")
	// 弱 ETag 不能用于 If-Match，也不能保证两个分段的字节表示相同。
	if res.StatusCode != http.StatusOK || res.ContentLength <= 0 || len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' || strings.Contains(tag[1:len(tag)-1], `"`) {
		return nil, fmt.Errorf("%s HEAD 响应缺少有效长度或强 ETag，HTTP %d", name, res.StatusCode)
	}
	return &remote{ctx: ctx, url: url, tag: tag, size: res.ContentLength}, nil
}

func (r *remote) part(start, end int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("If-Match", r.tag)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	size := end - start + 1
	if res.StatusCode != http.StatusPartialContent || res.Header.Get("ETag") != r.tag ||
		res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", start, end, r.size) ||
		(res.ContentLength >= 0 && res.ContentLength != size) {
		return nil, fmt.Errorf("%s 分段 %d-%d 版本或范围不符，HTTP %d", r.url, start, end, res.StatusCode)
	}
	buf := make([]byte, size)
	if _, err = io.ReadFull(res.Body, buf); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := res.Body.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("%s 分段 %d-%d 响应未按预期结束 (%d, %v)", r.url, start, end, n, err)
	}
	return buf, nil
}

const chunkSize = 8 << 20

// ReadAt 为 archive/zip 提供随机读取。先覆盖末尾目录，再向前顺序预读相邻成员。
func (r *remote) ReadAt(p []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for n < len(p) {
		if err := r.ctx.Err(); err != nil {
			return n, err
		}
		if off < 0 || off >= r.size {
			return n, io.EOF
		}
		if off < r.start || off-r.start >= int64(len(r.data)) {
			start := off
			if r.size-off < 2<<20 {
				start = max(0, r.size-(2<<20))
			}
			end := start + min(chunkSize, r.size-start) - 1
			data, err := r.part(start, end)
			if err != nil {
				return n, err
			}
			r.start, r.data = start, data
		}
		k := copy(p[n:], r.data[off-r.start:])
		n += k
		off += int64(k)
	}
	return n, nil
}

// Open 按需读取官方 ZIP。ctx 在整个 Archive 使用期间有效。
func Open(ctx context.Context, name string) (*Archive, error) {
	r, err := connect(ctx, name)
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(r, r.size)
	if err != nil {
		return nil, err
	}
	return index(ctx, z, name)
}

// Download 分段下载到 dir，校验完所有成员后替换同名 ZIP，返回文件路径。
func Download(ctx context.Context, name, dir string) (string, error) {
	r, err := connect(ctx, name)
	if err != nil {
		return "", err
	}
	dir = filepath.Clean(dir)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if f != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	for start := int64(0); start < r.size; {
		end := start + min(chunkSize, r.size-start) - 1
		b, err := r.part(start, end)
		if err != nil {
			return "", err
		}
		if _, err = f.Write(b); err != nil {
			return "", err
		}
		start = end + 1
	}
	z, err := zip.NewReader(f, r.size)
	if err != nil {
		return "", err
	}
	a, err := index(ctx, z, name)
	if err != nil {
		return "", err
	}
	for _, entry := range z.File {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		if err = a.copyMember(entry, io.Discard); err != nil {
			return "", err
		}
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	f = nil
	return path, nil
}
