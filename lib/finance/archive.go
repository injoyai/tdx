package finance

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2/protocol/market"
)

// Archive 按 ZIP 目录顺序遍历 DAT 文件。使用结束后调用 Close。
type Archive struct {
	ctx     context.Context
	file    *zip.ReadCloser
	kind    string
	entries []member
	sums    map[string]string
}

type member struct {
	file *zip.File
	key  string // 报告期或带市场的证券代码
}

// OpenFile 打开本地整包或单个报告期 ZIP，按成员名识别内容，不访问网络。
func OpenFile(path string) (*Archive, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	a, err := index(context.Background(), &z.Reader, "")
	if err != nil {
		z.Close()
		return nil, err
	}
	a.file = z
	return a, nil
}

// Close 释放本地文件或远程分段缓存。
func (a *Archive) Close() error {
	if a.entries == nil {
		return nil
	}
	a.entries = nil
	a.sums = nil
	if a.file != nil {
		return a.file.Close()
	}
	return nil
}

func index(ctx context.Context, z *zip.Reader, expected string) (*Archive, error) {
	a := &Archive{ctx: ctx, kind: expected}
	files := make(map[string]*zip.File, len(z.File))
	for _, f := range z.File {
		name := f.Name
		if files[name] != nil {
			return nil, fmt.Errorf("重复 ZIP 成员 %q", name)
		}
		files[name] = f
		if !strings.HasSuffix(name, ".dat") {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, fmt.Errorf("无效 DAT 成员 %q", name)
		}
		var kind, key string
		switch {
		case strings.HasPrefix(name, "gpcw"):
			t, err := time.Parse("gpcw20060102.dat", name)
			if err != nil {
				return nil, err
			}
			kind, key = Reports, t.Format(time.DateOnly)
		case strings.HasPrefix(name, "gp"):
			if len(name) != 14 || !digits(name[4:10]) || (name[2:4] != "sh" && name[2:4] != "sz" && name[2:4] != "bj") {
				return nil, fmt.Errorf("股票数据文件名无效 %q", name)
			}
			kind, key = Stocks, name[2:4]+"."+name[4:10]
		default:
			continue
		}
		if a.kind != "" && a.kind != kind {
			return nil, fmt.Errorf("%s 不属于 %s", name, a.kind)
		}
		a.kind = kind
		a.entries = append(a.entries, member{f, key})
	}
	if len(a.entries) == 0 {
		return nil, fmt.Errorf("ZIP 缺少财报或股票 DAT 文件")
	}
	list := "gpszsh.txt"
	if a.kind == Reports {
		list = "gpcw.txt"
	}
	if files[list] == nil {
		if expected != "" {
			return nil, fmt.Errorf("%s 缺少 %s", expected, list)
		}
		return a, nil // 本地单期包、裁剪后的样本可以只有 DAT。
	}
	data, err := a.read(files[list])
	if err != nil {
		return nil, err
	}
	a.sums = make(map[string]string)
	for line := range strings.Lines(string(data)) {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if len(fields) != 3 {
			return nil, fmt.Errorf("%s 清单格式错误", list)
		}
		name, sum := fields[0], fields[1]
		size, err := strconv.ParseUint(fields[2], 10, 64)
		if err != nil || files[name] == nil || files[name].UncompressedSize64 != size || a.sums[name] != "" {
			return nil, fmt.Errorf("%s 清单条目缺失、重复或大小不符 %q", list, name)
		}
		if _, err = hex.DecodeString(sum); err != nil || len(sum) != md5.Size*2 {
			return nil, fmt.Errorf("%s 摘要格式错误 %q", list, name)
		}
		if a.kind == Reports {
			// gpcw.txt 的摘要属于内嵌 ZIP，不能拿它校验外层同名 DAT。
			if !strings.HasSuffix(name, ".zip") || files[strings.TrimSuffix(name, ".zip")+".dat"] == nil {
				return nil, fmt.Errorf("%s 缺少对应 DAT %q", list, name)
			}
		} else if !strings.HasSuffix(name, ".dat") {
			return nil, fmt.Errorf("%s 不是 DAT 成员 %q", list, name)
		}
		a.sums[name] = strings.ToLower(sum)
	}
	if len(a.sums) == 0 {
		return nil, fmt.Errorf("%s 清单为空", list)
	}
	if a.kind == Reports {
		for _, e := range a.entries {
			if a.sums[strings.TrimSuffix(e.file.Name, ".dat")+".zip"] == "" {
				return nil, fmt.Errorf("清单缺少 %s 对应的 ZIP", e.file.Name)
			}
		}
	}
	return a, nil
}

func (a *Archive) copyMember(f *zip.File, dst io.Writer) error {
	src, err := f.Open()
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	defer src.Close()
	crc := crc32.NewIEEE()
	dst = io.MultiWriter(dst, crc)
	sum := a.sums[f.Name]
	var h hash.Hash
	if sum != "" {
		// 只用作官方清单的传输完整性校验。
		h = md5.New()
		dst = io.MultiWriter(dst, h)
	}
	n, err := io.Copy(dst, src)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	if uint64(n) != f.UncompressedSize64 {
		return fmt.Errorf("%s 长度不符", f.Name)
	}
	if crc.Sum32() != f.CRC32 {
		return fmt.Errorf("%s: %w", f.Name, zip.ErrChecksum)
	}
	if h != nil && hex.EncodeToString(h.Sum(nil)) != sum {
		return fmt.Errorf("%s 清单校验失败", f.Name)
	}
	return nil
}

func (a *Archive) read(f *zip.File) ([]byte, error) {
	var b bytes.Buffer
	if err := a.copyMember(f, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Query 为空时匹配全部。From 和 To 包含两端，财报按报告期末日筛选。
// 股票记录只有年月时，查询范围须覆盖整月。日期为空时仅在未指定范围时返回。
// Period 只用于财报，不能与 From、To 同用。日期格式均为 YYYY-MM-DD。
type Query struct {
	Code     string
	Period   string
	From, To string
}

func (q Query) contains(start, end string) bool {
	if start == "" {
		return q.From == "" && q.To == ""
	}
	return (q.From == "" || start >= q.From) && (q.To == "" || end <= q.To)
}

func (a *Archive) query(kind string, q Query) (Query, error) {
	if a.entries == nil {
		return q, os.ErrClosed
	}
	if a.kind != kind {
		return q, fmt.Errorf("请使用 %s 查询", kind)
	}
	if q.Period != "" {
		if kind != Reports || q.From != "" || q.To != "" {
			return q, fmt.Errorf("Period 仅用于指定单个财报期")
		}
		q.From, q.To = q.Period, q.Period
	}
	for _, s := range []string{q.From, q.To} {
		if s != "" {
			if _, err := time.Parse(time.DateOnly, s); err != nil {
				return q, err
			}
		}
	}
	if q.To != "" && q.From > q.To {
		return q, fmt.Errorf("开始日期晚于结束日期")
	}
	if q.Code != "" {
		i, err := market.ParseInstrument(q.Code)
		if err != nil {
			return q, err
		}
		if i.Exchange != market.ExchangeSH && i.Exchange != market.ExchangeSZ && i.Exchange != market.ExchangeBJ {
			return q, fmt.Errorf("仅支持沪深北市场 %s", q.Code)
		}
		if kind == Reports && i.Kind() != market.SecurityStock {
			return q, fmt.Errorf("财报查询仅支持沪深北 A 股 %s", q.Code)
		}
		q.Code = i.String()
	}
	return q, a.ctx.Err()
}
