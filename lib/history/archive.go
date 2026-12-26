// Package history 按需读取、下载和离线解析通达信沪深北日线包和市场统计包。
package history

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// Archive 按原始目录顺序查询。使用完毕后调用 Close。
type Archive struct {
	ctx     context.Context
	file    *os.File
	kind    string
	entries []member
}

type member struct {
	file *zip.File
	code string
}

// OpenFile 按 ZIP 成员识别本地数据包，不访问网络。
func OpenFile(path string) (*Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	a, err := openArchive(context.Background(), f, info.Size(), "", false)
	if err != nil {
		f.Close()
		return nil, err
	}
	a.file = f
	return a, nil
}

// Close 释放本地文件或远程缓存。
func (a *Archive) Close() error {
	if a.entries == nil {
		return nil
	}
	a.entries = nil
	if a.file != nil {
		return a.file.Close()
	}
	return nil
}

func openArchive(ctx context.Context, src io.ReaderAt, size int64, expected string, verifyAll bool) (*Archive, error) {
	z, err := zip.NewReader(src, size)
	// 严格模式下官方包的反斜杠也会触发 ErrInsecurePath。逐项规范化后
	// 校验所有路径，包括目录及查询不会读取的成员。
	if err != nil && err != zip.ErrInsecurePath {
		return nil, err
	}
	a := &Archive{ctx: ctx, kind: expected}
	seen := make(map[string]bool, len(z.File))
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		base := strings.TrimSuffix(name, "/")
		if base == "." || !fs.ValidPath(base) || !filepath.IsLocal(base) || strings.ContainsAny(base, ":\x00") {
			return nil, fmt.Errorf("%q: %w", f.Name, zip.ErrInsecurePath)
		}
		if seen[name] {
			return nil, fmt.Errorf("重复 ZIP 成员 %q", name)
		}
		seen[name] = true
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, fmt.Errorf("无效 ZIP 成员 %q", name)
		}
		kind, code := Days, ""
		switch {
		case name == "ScJyData_zbca.csv":
			kind = Stats
		case strings.HasSuffix(name, ".day"):
			parts := strings.Split(name, "/")
			if len(parts) != 3 || (parts[0] != "sh" && parts[0] != "sz" && parts[0] != "bj") || parts[1] != "lday" || len(parts[2]) != 12 || !strings.HasPrefix(parts[2], parts[0]) {
				return nil, fmt.Errorf("无效日线路径 %q", name)
			}
			symbol := parts[2][2:8]
			// 官网还保留非数字代码的历史文件，整包校验保留它们，证券查询只接受六位数字。
			if strings.Trim(symbol, "0123456789") != "" {
				continue
			}
			code = parts[0] + "." + symbol
			if f.UncompressedSize64%recordSize != 0 {
				return nil, fmt.Errorf("%s 日线长度 %d: %w", name, f.UncompressedSize64, io.ErrUnexpectedEOF)
			}
		default:
			continue
		}
		if a.kind != "" && a.kind != kind {
			return nil, fmt.Errorf("%s 不属于 %s", name, a.kind)
		}
		a.kind = kind
		a.entries = append(a.entries, member{f, code})
	}
	if len(a.entries) == 0 {
		return nil, fmt.Errorf("ZIP 缺少沪深北日线或市场统计文件")
	}
	if verifyAll {
		for _, entry := range z.File {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := copyMember(entry, io.Discard); err != nil {
				return nil, err
			}
		}
	}
	return a, nil
}

func copyMember(f *zip.File, dst io.Writer) error {
	src, err := f.Open()
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	defer src.Close()
	crc := crc32.NewIEEE()
	n, err := io.Copy(io.MultiWriter(dst, crc), src)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	if uint64(n) != f.UncompressedSize64 || crc.Sum32() != f.CRC32 {
		return fmt.Errorf("%s: %w", f.Name, zip.ErrChecksum)
	}
	return nil
}

func (m member) read() ([]byte, error) {
	var b bytes.Buffer
	if err := copyMember(m.file, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Query 按证券及日期筛选。From、To 使用 YYYY-MM-DD，含两端，空条件匹配全部。
type Query struct {
	Code     string // 仅适用于日线
	From, To string
}

func (q Query) contains(date string) bool {
	return (q.From == "" || date >= q.From) && (q.To == "" || date <= q.To)
}

func (a *Archive) query(kind string, q Query) (Query, error) {
	if a.entries == nil {
		return q, os.ErrClosed
	}
	if a.kind != kind {
		return q, fmt.Errorf("请使用 %s 查询", kind)
	}
	for _, date := range []string{q.From, q.To} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return q, err
			}
		}
	}
	if q.To != "" && q.From > q.To {
		return q, fmt.Errorf("开始日期晚于结束日期")
	}
	if q.Code != "" {
		if kind != Days {
			return q, fmt.Errorf("市场统计不接受证券代码")
		}
		i, err := instrument(q.Code)
		if err != nil {
			return q, err
		}
		q.Code = i.String()
	}
	return q, a.ctx.Err()
}

func instrument(code string) (protocol.Instrument, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return i, err
	}
	if i.Exchange != protocol.ExchangeSH && i.Exchange != protocol.ExchangeSZ && i.Exchange != protocol.ExchangeBJ {
		return i, fmt.Errorf("仅支持沪深北市场 %s", code)
	}
	return i, nil
}
