package protocol

import (
	"fmt"
	"strings"
)

// 一个小节可以包含多个报告期、多个交易事件或多张连续的表。
type f10Box struct {
	note  string
	lines []string
}

func (s f10Part) boxes() []f10Box {
	var boxes []f10Box
	start := -1
	note := s.note
	for i, line := range s.lines {
		v := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(v, "┌"):
			start = i + 1
		case strings.HasPrefix(v, "└") && start >= 0:
			boxes = append(boxes, f10Box{note, s.lines[start:i]})
			start = -1
			note = ""
		case start < 0 && v != "":
			note = v
		}
	}
	return boxes
}

type f10Grid struct {
	note   string
	header []string
	rows   [][]string
	foot   string
}

func joinCells(row, cells []string) {
	for i, v := range cells {
		row[i] += v
	}
}

// 多行表头由第一条横线结束。用不会折行的列（日期、序号或状态）定位记录起点。
// 续行可能同时包含公司名称、金额的小数部分等，须逐列拼接。
func (b f10Box) grid(key int) (f10Grid, error) {
	g := f10Grid{note: b.note}
	header := true
	for _, line := range b.lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "├") {
			header = false
			continue
		}
		if !strings.HasPrefix(line, "│") {
			continue
		}
		row := f10Cells(line)
		if len(row) == 1 {
			g.foot += row[0]
			continue
		}
		if g.header == nil {
			g.header = make([]string, len(row))
		}
		if len(row) != len(g.header) {
			return g, fmt.Errorf("表格列数变化: %d → %d", len(g.header), len(row))
		}
		if header {
			joinCells(g.header, row)
			continue
		}
		if key >= len(row) {
			return g, fmt.Errorf("表格缺少第 %d 列", key+1)
		}
		if len(g.rows) > 0 && row[key] == "" {
			joinCells(g.rows[len(g.rows)-1], row)
			continue
		}
		g.rows = append(g.rows, row)
	}
	return g, nil
}

// F10Period 保留列名和表头，按行业变化的其他指标写入 Other。
type F10Period struct {
	Period string     // 日期、年份或预测年度
	Group  string     // 表名及单位
	Other  []F10Field // 当前模型未列出的指标
}

func (p *F10Period) metadata() *F10Period { return p }

// 每列对应一条具名记录。同行的值按列写入，保留不同表中重复出现的报告期。
func f10Periods[T any, P interface {
	*T
	metadata() *F10Period
	set(string, string)
}](s f10Part) ([]T, error) {
	var out []T
	for _, b := range s.boxes() {
		g, err := b.grid(0)
		if err != nil {
			return nil, err
		}
		if len(g.header) < 2 {
			continue
		}
		group := g.header[0]
		if strings.HasPrefix(g.note, "【") {
			group = strings.Trim(g.note, "【】")
		}
		start := len(out)
		for _, period := range g.header[1:] {
			var r T
			*P(&r).metadata() = F10Period{Period: period, Group: group}
			out = append(out, r)
		}
		prefix, previous := "", ""
		for i := 0; i < len(g.rows); i++ {
			row := g.rows[i]
			key := row[0]
			if strings.HasSuffix(key, ":") || strings.HasSuffix(key, "：") {
				prefix = key
				continue
			}
			// 指标名较长时，续行只在第一列有文字。
			for i+1 < len(g.rows) {
				next := g.rows[i+1]
				if strings.HasSuffix(next[0], ":") || strings.HasSuffix(next[0], "：") || strings.Join(next[1:], "") != "" {
					break
				}
				key += next[0]
				i++
			}
			if key == "占流通A比(%)" {
				key = strings.TrimSuffix(previous, "持股(万股)") + key
			}
			for col, value := range row[1:] {
				P(&out[start+col]).set(prefix+key, f10Value(value))
			}
			previous = key
		}
	}
	return out, nil
}

// 无竖线的表格按 GBK 字节宽度排版，全角字符占两列。切分时不能用 UTF-8 字节下标。
func f10Columns(line string, starts []int) []string {
	cells := make([]string, len(starts))
	index, offset, start := 0, 0, 0
	for i, r := range line {
		if index+1 < len(starts) && offset >= starts[index+1] {
			cells[index] = strings.TrimSpace(line[start:i])
			index++
			start = i
		}
		offset++
		if r > 127 {
			offset++
		}
	}
	cells[index] = strings.TrimSpace(line[start:])
	return cells
}

type f10Line struct {
	note  string
	cells []string
}

func (s f10Part) fixed(prefix string, key int, starts ...int) []f10Line {
	var rows []f10Line
	active := false
	note := s.note
	for _, line := range s.lines {
		v := strings.TrimSpace(line)
		if strings.HasPrefix(v, "─") {
			continue
		}
		if strings.HasPrefix(v, prefix) {

			active = true
			continue
		}
		if strings.HasPrefix(v, "【") || strings.HasPrefix(v, "●") || strings.HasPrefix(v, "截止日期") || strings.Contains(v, "（共") && strings.HasSuffix(v, "家）") {
			note = v
			active = false
			continue
		}
		if strings.HasPrefix(v, "注:") || strings.HasPrefix(v, "注：") || strings.HasPrefix(v, "说明:") {
			active = false
			continue
		}
		if !active || strings.HasPrefix(v, "(股)") || v == "暂无数据" {
			continue
		}
		cells := f10Columns(line, starts)
		if len(rows) > 0 && cells[key] == "" {
			joinCells(rows[len(rows)-1].cells, cells)
			continue
		}
		rows = append(rows, f10Line{note, cells})
	}
	for _, row := range rows {
		for j, v := range row.cells {
			row.cells[j] = f10Value(v)
		}
	}
	return rows
}

// 只用行的形状判定续行，不依赖单只股票、日期或行数。
func f10Rows[T any](s f10Part, key, columns int, build func([]string, f10Grid) T) ([]T, error) {
	var out []T
	for _, b := range s.boxes() {
		g, err := b.grid(key)
		if err != nil {
			return nil, err
		}
		if len(g.header) != columns {
			return nil, fmt.Errorf("表头 %v 应有 %d 列", g.header, columns)
		}
		for _, row := range g.rows {
			for i, v := range row {
				row[i] = f10Value(v)
			}
			out = append(out, build(row, g))
		}
	}
	return out, nil
}
