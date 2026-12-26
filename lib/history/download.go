package history

import (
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

const (
	Days  = "hsjday.zip"
	Stats = "ScJyData_zbca.zip"
)

var client = &http.Client{
	Timeout:       90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// 每个打开的 ZIP 都绑定 HEAD 返回的版本，禁止拼接不同交易日的分段。
type remote struct {
	ctx      context.Context
	url, tag string
	size     int64
	mu       sync.Mutex
	start    int64
	buf      []byte
}

func connect(ctx context.Context, name string) (*remote, error) {
	var url string
	switch name {
	case Days:
		url = "https://data.tdx.com.cn/vipdoc/" + Days
	case Stats:
		url = "https://www.tdx.com.cn/products/data/data/zbca/" + Stats
	default:
		return nil, fmt.Errorf("未知历史数据包 %q", name)
	}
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
	if res.StatusCode != http.StatusOK || res.ContentLength <= 0 || len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' || strings.ContainsAny(tag[1:len(tag)-1], "\" \t") {
		return nil, fmt.Errorf("%s HEAD 响应缺少有效长度或强 ETag，HTTP %d", name, res.StatusCode)
	}
	return &remote{ctx: ctx, url: url, tag: tag, size: res.ContentLength}, nil
}

func (r *remote) part(start, length int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	span := fmt.Sprintf("%d-%d", start, start+length-1)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("If-Match", r.tag)
	req.Header.Set("Range", "bytes="+span)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || res.Header.Get("ETag") != r.tag ||
		res.Header.Get("Content-Range") != fmt.Sprintf("bytes %s/%d", span, r.size) ||
		(res.ContentLength >= 0 && res.ContentLength != length) {
		return nil, fmt.Errorf("%s 分段 %s 版本或范围不符，HTTP %d", r.url, span, res.StatusCode)
	}
	b := make([]byte, length)
	if _, err = io.ReadFull(res.Body, b); err != nil {
		return nil, err
	}
	if n, err := res.Body.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("%s 分段 %s 响应未按预期结束 (%d, %v)", r.url, span, n, err)
	}
	return b, nil
}

const chunkSize = 8 << 20

// ZIP 先从文件末尾定位中央目录。单证券查询只预读一小段相邻数据。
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
		if off < r.start || off-r.start >= int64(len(r.buf)) {
			start := off
			length := int64(256 << 10)
			if r.size-off <= 1<<20 {
				start = max(0, r.size-(1<<20))
				length = r.size - start
			}
			b, err := r.part(start, min(r.size-start, length))
			if err != nil {
				return n, err
			}
			r.start, r.buf = start, b
		}
		k := copy(p[n:], r.buf[off-r.start:])
		n += k
		off += int64(k)
	}
	return n, nil
}

// Open 在线按需读取日线包或市场统计包。ctx 须在查询期间保持有效。
func Open(ctx context.Context, name string) (*Archive, error) {
	r, err := connect(ctx, name)
	if err != nil {
		return nil, err
	}
	return openArchive(ctx, r, r.size, name, false)
}

// Download 下载完整 ZIP，在目录、解压长度和 CRC 校验成功后替换同名文件。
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
		b, err := r.part(start, min(chunkSize, r.size-start))
		if err != nil {
			return "", err
		}
		if _, err = f.Write(b); err != nil {
			return "", err
		}
		start += int64(len(b))
	}
	if _, err = openArchive(ctx, f, r.size, name, true); err != nil {
		return "", err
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
