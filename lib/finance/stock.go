package finance

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/injoyai/tdx/v2/protocol/market"
)

// Series 区分股票包中各自独立的指标编号。
type Series uint8

const (
	GP Series = iota // 证券
	BK               // 板块
	SC               // 市场统计
)

func (s Series) String() string {
	switch s {
	case GP:
		return "GP"
	case BK:
		return "BK"
	case SC:
		return "SC"
	}
	return ""
}

// StockRecord 是股票包中的一条记录。同一日期、同一编号可重复。
// Type 按 Series 解释。Value1、Value2 按各自含义换算为元、股、份、张等基本单位。
// 例如 GP25 为开盘、盘后成交股数，GP50 为对应成交额（元）。
type StockRecord struct {
	Code           string
	Date           string // YYYY-MM-DD 或 YYYY-MM，原始日期为零时为空
	Series         Series
	Type           uint8
	Value1, Value2 float64
}

// 各系列的编号相互独立。同一行也可能同时包含单价、金额、数量或时间。
// 只对换算后的离散数量取整，避免 float32 尾差导致调用方转整数时少计。
func (s *StockRecord) normalize() {
	switch s.Series {
	case GP:
		switch s.Type {
		case 25: // 开盘、盘后成交量，手转股或份
			s.Value1 = math.Round(s.Value1 * 100)
			s.Value2 = math.Round(s.Value2 * 100)
		case 19, 23: // 万股
			s.Value1 = math.Round(s.Value1 * 1e4)
			s.Value2 = math.Round(s.Value2 * 1e4)
		case 28, 43: // 元、万股
			s.Value2 = math.Round(s.Value2 * 1e4)
		case 30: // DAT 中派息金额为万元，送转数量为万股
			s.Value1 *= 1e4
			s.Value2 = math.Round(s.Value2 * 1e4)
		case 46: // 万股、占比
			s.Value1 = math.Round(s.Value1 * 1e4)
		case 52: // 万份、万元
			s.Value1 = math.Round(s.Value1 * 1e4)
			s.Value2 *= 1e4
		case 2, 11, 17, 18, 26, 42, 50: // 万元
			s.Value1 *= 1e4
			s.Value2 *= 1e4
		case 3, 7, 13, 14, 16, 33, 36, 47:
			s.Value1 *= 1e4
		case 4, 8, 9, 15, 24, 34:
			s.Value2 *= 1e4
		}
	case BK:
		switch s.Type {
		case 10, 11, 16, 19: // 亿元
			s.Value1 *= 1e8
			s.Value2 *= 1e8
		case 15:
			s.Value1 *= 1e4
			s.Value2 *= 1e4
		case 17: // 万元、万股
			s.Value1 *= 1e4
			s.Value2 = math.Round(s.Value2 * 1e4)
		}
	case SC:
		switch s.Type {
		case 1, 10, 11:
			s.Value1 *= 1e4
			s.Value2 *= 1e4
		case 8: // 亿份
			s.Value1 = math.Round(s.Value1 * 1e8)
			s.Value2 = math.Round(s.Value2 * 1e8)
		case 9: // 万户
			s.Value1 = math.Round(s.Value1 * 1e4)
		case 25: // 万元、万股
			s.Value1 *= 1e4
			s.Value2 = math.Round(s.Value2 * 1e4)
		case 2, 12, 15, 16, 17, 18, 19, 20, 33, 37, 38: // 亿元
			s.Value1 *= 1e8
			s.Value2 *= 1e8
		case 13, 14, 27:
			s.Value1 *= 1e8
		case 34: // 万手转股
			s.Value1 = math.Round(s.Value1 * 1e6)
			s.Value2 = math.Round(s.Value2 * 1e6)
		case 40: // 亿元、万笔。DAT 的 SC42 两列之和对应这里的笔数，不能按亿元放大。
			s.Value1 *= 1e8
			s.Value2 = math.Round(s.Value2 * 1e4)
		}
	}
}

// GPName 返回通达信股票指标名称。非 GP 记录和未收录的编号返回空字符串。
func (s StockRecord) GPName() string {
	if s.Series != GP || int(s.Type) >= len(gpNames) {
		return ""
	}
	return gpNames[s.Type]
}

// MarginBalance 返回 GP03 融资余额（元）和融券余量（股）。
func (s StockRecord) MarginBalance() (balance, shares float64, ok bool) {
	if s.Series != GP || s.Type != 3 {
		return 0, 0, false
	}
	return s.Value1, s.Value2, true
}

// MarginTrading 返回 GP11 融资买入额、偿还额（元）。
func (s StockRecord) MarginTrading() (bought, repaid float64, ok bool) {
	if s.Series != GP || s.Type != 11 {
		return 0, 0, false
	}
	return s.Value1, s.Value2, true
}

// ShortSelling 返回 GP12 融券卖出量、偿还量（股）。
func (s StockRecord) ShortSelling() (sold, repaid float64, ok bool) {
	if s.Series != GP || s.Type != 12 {
		return 0, 0, false
	}
	return s.Value1, s.Value2, true
}

// MarginNet 返回 GP13 融资净买入（元）和融券净卖出（股）。
func (s StockRecord) MarginNet() (bought, sold float64, ok bool) {
	if s.Series != GP || s.Type != 13 {
		return 0, 0, false
	}
	return s.Value1, s.Value2, true
}

// MarketCap 返回 GP16 总市值（元）。
func (s StockRecord) MarketCap() (float64, bool) {
	if s.Series != GP || s.Type != 16 {
		return 0, false
	}
	return s.Value1, true
}

// DividendYield 返回 GP21 股息率（百分点），3.5 表示 3.5%。
func (s StockRecord) DividendYield() (float64, bool) {
	if s.Series != GP || s.Type != 21 {
		return 0, false
	}
	return s.Value1, true
}

// Shareholders 返回 GP01 股东户数（户）。
func (s StockRecord) Shareholders() (float64, bool) {
	if s.Series != GP || s.Type != 1 {
		return 0, false
	}
	return s.Value1, true
}

// GetStocks 返回命中的全部记录。遍历全市场历史数据宜使用 WalkStocks。
func (a *Archive) GetStocks(q Query) ([]StockRecord, error) {
	var result []StockRecord
	err := a.WalkStocks(q, func(_ string, rows []StockRecord) error {
		result = append(result, rows...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// WalkStocks 按 ZIP 文件顺序逐证券读取，回调返回错误时停止。
func (a *Archive) WalkStocks(q Query, visit func(code string, rows []StockRecord) error) error {
	q, err := a.query(Stocks, q)
	if err != nil {
		return err
	}
	for _, e := range a.entries {
		if q.Code != "" && e.key != q.Code {
			continue
		}
		if err = a.ctx.Err(); err != nil {
			return err
		}
		b, err := a.read(e.file)
		if err != nil {
			return err
		}
		i, err := market.ParseInstrument(e.key)
		if err != nil {
			return err
		}
		series := GP
		switch i.Kind() {
		case market.SecurityBlock:
			series = BK
		case market.SecurityIndex:
			series = SC
		}
		rows, err := decodeStock(b, e.key, series, q)
		if err != nil {
			return fmt.Errorf("%s: %w", e.file.Name, err)
		}
		if err = visit(e.key, rows); err != nil {
			return err
		}
	}
	return nil
}

// DecodeStock 解析单只证券的 GP 数据。DAT 本身不含代码，Code 留空。
// 如需根据文件名识别板块 BK 和市场统计 SC，请使用 Archive。
func DecodeStock(data []byte) ([]StockRecord, error) {
	return decodeStock(data, "", GP, Query{})
}

type stockDate struct {
	value      string // 保留来源精度
	start, end string // 仅用于筛选，精确到日
}

func parseStockDate(n uint32) (stockDate, error) {
	switch {
	case n == 0:
		return stockDate{}, nil
	case n >= 100000 && n < 1000000:
		first, err := time.Parse("200601", strconv.FormatUint(uint64(n), 10))
		if err != nil {
			return stockDate{}, err
		}
		return stockDate{
			value: first.Format("2006-01"),
			start: first.Format(time.DateOnly),
			end:   first.AddDate(0, 1, -1).Format(time.DateOnly),
		}, nil
	default:
		day, err := parseDate(n)
		return stockDate{value: day, start: day, end: day}, err
	}
}

func decodeStock(data []byte, code string, series Series, q Query) ([]StockRecord, error) {
	const size = 13
	if len(data)%size != 0 {
		return nil, fmt.Errorf("股票数据长度 %d 不是 %d 的整数倍", len(data), size)
	}
	var rows []StockRecord
	if q.From == "" && q.To == "" {
		rows = make([]StockRecord, 0, len(data)/size)
	}
	for pos := 0; pos < len(data); pos += size {
		b := data[pos:]
		le := binary.LittleEndian
		date, err := parseStockDate(le.Uint32(b[1:]))
		if err != nil {
			return nil, fmt.Errorf("第 %d 行日期无效: %w", pos/size+1, err)
		}
		if !q.contains(date.start, date.end) {
			continue
		}
		r := StockRecord{Code: code, Date: date.value, Series: series, Type: b[0]}
		r.Value1 = float64(math.Float32frombits(le.Uint32(b[5:])))
		r.Value2 = float64(math.Float32frombits(le.Uint32(b[9:])))
		if !finite(r.Value1) || !finite(r.Value2) {
			return nil, fmt.Errorf("第 %d 行存在非有限数", pos/size+1)
		}
		r.normalize()
		rows = append(rows, r)
	}
	return rows, nil
}
