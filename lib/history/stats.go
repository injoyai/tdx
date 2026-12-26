package history

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"
)

// Stat 保存市场统计原始列。Values 中空字符串表示该列当天留空，"0" 表示原文为零。
type Stat struct {
	Date   string
	Values map[string]string
}

// GetStats 返回日期范围内的市场统计，保留文件行序。
func (a *Archive) GetStats(q Query) ([]Stat, error) {
	var rows []Stat
	err := a.WalkStats(q, func(row Stat) error { rows = append(rows, row); return nil })
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// WalkStats 校验 CSV 成员后按行回调。日期筛选不改变行序。
func (a *Archive) WalkStats(q Query, visit func(Stat) error) error {
	q, err := a.query(Stats, q)
	if err != nil {
		return err
	}
	b, err := a.entries[0].read()
	if err != nil {
		return err
	}
	return walkStats(a.ctx, b, q, visit)
}

// DecodeStats 解析已解压的市场统计 CSV。
func DecodeStats(data []byte) ([]Stat, error) {
	var rows []Stat
	err := walkStats(context.Background(), data, Query{}, func(row Stat) error { rows = append(rows, row); return nil })
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func walkStats(ctx context.Context, data []byte, q Query, visit func(Stat) error) error {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	header, err := r.Read()
	if err != nil {
		return fmt.Errorf("市场统计表头: %w", err)
	}
	if len(header) < 2 || header[0] != "date" {
		return fmt.Errorf("市场统计表头缺少 date 或指标列")
	}
	seen := make(map[string]bool, len(header))
	for _, name := range header {
		if strings.TrimSpace(name) == "" || seen[name] {
			return fmt.Errorf("市场统计列名为空或重复 %q", name)
		}
		seen[name] = true
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		fields, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("市场统计: %w", err)
		}
		t, err := time.Parse("2006_01_02", fields[0])
		if err != nil {
			return fmt.Errorf("市场统计日期: %w", err)
		}
		date := t.Format(time.DateOnly)
		if !q.contains(date) {
			continue
		}
		values := make(map[string]string, len(fields)-1)
		for j := 1; j < len(fields); j++ {
			values[header[j]] = fields[j]
		}
		if err = visit(Stat{Date: date, Values: values}); err != nil {
			return err
		}
	}
}
