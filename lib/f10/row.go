package f10

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Field 保留上游列名和 JSON 原值。相同列名可以出现多次。
type Field struct {
	Code  string
	Value json.RawMessage
}

// Row 按原始列序保留日期以外的字段。Date 为 YYYY-MM-DD，不代表公告日期。
type Row struct {
	Date   string
	Fields []Field
}

type resultSet struct {
	Count   *int
	ColName []string
	Content [][]json.RawMessage
}

func (s resultSet) rows(dateKey string) ([]Row, error) {
	pos := slices.Index(s.ColName, dateKey)
	if pos < 0 || slices.Contains(s.ColName[pos+1:], dateKey) {
		return nil, fmt.Errorf("F10 日期列 %s 缺失或重复", dateKey)
	}
	rows := make([]Row, len(s.Content))
	for i, cells := range s.Content {
		row := &rows[i]
		if err := json.Unmarshal(cells[pos], &row.Date); err != nil {
			return nil, fmt.Errorf("F10 第 %d 行日期: %w", i+1, err)
		}
		if _, err := time.Parse(time.DateOnly, row.Date); err != nil {
			return nil, fmt.Errorf("F10 第 %d 行日期: %w", i+1, err)
		}
		row.Fields = make([]Field, 0, len(cells)-1)
		for j, v := range cells {
			if j != pos {
				row.Fields = append(row.Fields, Field{s.ColName[j], v})
			}
		}
	}
	return rows, nil
}

// 只解读已核对的列。重复列仍保留在 Fields 中，不能取最后一个值覆盖前一个。
func (r Row) numbers(dst map[string]**float64) error {
	for _, f := range r.Fields {
		p, ok := dst[f.Code]
		if !ok {
			continue
		}
		if p == nil {
			return fmt.Errorf("F10 %s 数值列 %s 重复", r.Date, f.Code)
		}
		dst[f.Code] = nil
		if string(f.Value) == "null" {
			continue
		}
		var n json.Number
		if err := json.Unmarshal(f.Value, &n); err != nil {
			return fmt.Errorf("F10 %s %s: %w", r.Date, f.Code, err)
		}
		v, err := n.Float64()
		if err != nil {
			return fmt.Errorf("F10 %s %s: %w", r.Date, f.Code, err)
		}
		*p = &v
	}
	for k, p := range dst {
		if p != nil {
			return fmt.Errorf("F10 %s 缺少数值列 %s", r.Date, k)
		}
	}
	return nil
}
