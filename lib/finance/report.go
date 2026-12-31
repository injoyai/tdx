package finance

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/injoyai/tdx/v2/protocol/market"
)

// Report 是一个报告期内的一条原始财报。同一证券同一期可能出现多次。
type Report struct {
	Code     string // 例如 sh.600519。裸码无法唯一归属时为空。
	Symbol   string // 索引中的六位裸码
	Period   string // 报告期末日
	Announce string // FN314，缺失时为空
	Financials
	Values []float64 // 按文件列序排列，单位与具名字段一致
}

// FN 按从 1 开始的列号取值，金额为元、股数为股。布尔值表示文件中有这一列。
func (r *Report) FN(n int) (float64, bool) {
	if n < 1 || n > len(r.Values) {
		return 0, false
	}
	return r.Values[n-1], true
}

// GetReports 返回命中的全部财报。跨多期读取全市场时宜使用 WalkReports。
func (a *Archive) GetReports(q Query) ([]Report, error) {
	var result []Report
	err := a.WalkReports(q, func(_ string, rows []Report) error {
		result = append(result, rows...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// WalkReports 按文件遍历报告期。空报告期也会回调，回调返回错误时停止。
func (a *Archive) WalkReports(q Query, visit func(period string, rows []Report) error) error {
	q, err := a.query(Reports, q)
	if err != nil {
		return err
	}
	for _, e := range a.entries {
		if !q.contains(e.key, e.key) {
			continue
		}
		if err = a.ctx.Err(); err != nil {
			return err
		}
		b, err := a.read(e.file)
		if err != nil {
			return err
		}
		rows, err := decodeReports(b, e.key, q.Code)
		if err != nil {
			return fmt.Errorf("%s: %w", e.file.Name, err)
		}
		if err = visit(e.key, rows); err != nil {
			return err
		}
	}
	return nil
}

// DecodeReports 解析单个 gpcwYYYYMMDD.dat，保留原始行序和重复行。
func DecodeReports(data []byte) ([]Report, error) {
	return decodeReports(data, "", "")
}

func decodeReports(b []byte, period, code string) ([]Report, error) {
	if len(b) < 20 {
		return nil, fmt.Errorf("财报头不完整")
	}
	le := binary.LittleEndian
	date, err := parseDate(le.Uint32(b[2:]))
	if err != nil {
		return nil, err
	}
	if period != "" && date != period {
		return nil, fmt.Errorf("财报日期 %s 与文件名不符", date)
	}
	count := int(le.Uint16(b[6:]))
	width := uint64(le.Uint32(b[12:]))
	start := 20 + 11*count
	// 零行文件只有文件头，宽度字段可能并非有效列宽。
	if uint64(len(b)) != uint64(start)+uint64(count)*width || count > 0 && (width == 0 || width%4 != 0) {
		return nil, fmt.Errorf("财报行数 %d、行宽 %d 与文件长度 %d 不符", count, width, len(b))
	}
	var result []Report
	if code == "" {
		result = make([]Report, 0, count)
	}
	for j := range count {
		index := b[20+j*11:]
		pos := int(le.Uint32(index[7:]))
		symbol := string(index[:6])
		if !digits(symbol) || pos != start+j*int(width) {
			return nil, fmt.Errorf("第 %d 行证券代码或偏移无效", j+1)
		}
		if code != "" && symbol != code[3:] {
			continue
		}
		r := Report{Symbol: symbol, Period: date}
		if i, err := market.ParseInstrument(symbol); err == nil && i.Kind() == market.SecurityStock {
			r.Code = i.String()
		}
		if code != "" && r.Code != code {
			continue
		}
		r.Values = make([]float64, width/4)
		for i := range r.Values {
			v := float64(math.Float32frombits(le.Uint32(b[pos+i*4:])))
			if !finite(v) {
				return nil, fmt.Errorf("%s FN%d 非有限数", symbol, i+1)
			}
			r.Values[i] = reportValue(i+1, v)
		}
		if v, ok := r.FN(314); ok && v != 0 {
			// FN314 是 YYMMDD，2000 年代的前导零在数值中已消失。
			if v < 0 || v > 999999 || math.Trunc(v) != v {
				return nil, fmt.Errorf("%s FN314 无效 %v", symbol, v)
			}
			t, err := time.Parse("060102", fmt.Sprintf("%06d", int(v)))
			if err != nil {
				return nil, fmt.Errorf("%s FN314 公告日无效 %v", symbol, v)
			}
			r.Announce = t.Format(time.DateOnly)
		}
		r.Financials = financials(r.Values)
		result = append(result, r)
	}
	return result, nil
}

func digits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseDate(n uint32) (string, error) {
	t, err := time.Parse("20060102", strconv.FormatUint(uint64(n), 10))
	if err != nil {
		return "", err
	}
	return t.Format(time.DateOnly), nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
