package f10

import "fmt"

// Metrics 分开返回报告期累计值和单季度值，各自保持上游顺序。
type Metrics struct {
	Reports  []ReportMetric
	Quarters []Metric
}

// Metric 中的利润单位为元，nil 表示缺失。
type Metric struct {
	Row
	ParentProfit   *float64 // 归母净利润
	AdjustedProfit *float64 // 扣非归母净利润
}

// ReportMetric 是报告期主要指标。
type ReportMetric struct {
	Metric
	EPS *float64 // 基本每股收益，元/股
}

// GetMetrics 查询一只股票的历史主要财务指标。
func GetMetrics(code string) (*Metrics, error) {
	sets, err := query(code, "zyzb")
	if err != nil {
		return nil, err
	}
	if len(sets) < 4 {
		return nil, fmt.Errorf("F10 主要指标结果集不完整")
	}
	if _, err := metadata(sets, "zyzb"); err != nil {
		return nil, err
	}
	quarters, err := sets[0].rows("T002")
	if err != nil {
		return nil, err
	}
	reports, err := sets[1].rows("rq")
	if err != nil {
		return nil, err
	}
	adjusted, err := sets[2].rows("rq")
	if err != nil {
		return nil, err
	}
	out := &Metrics{
		Reports:  make([]ReportMetric, len(reports)),
		Quarters: make([]Metric, len(quarters)),
	}
	for i, row := range quarters {
		q := &out.Quarters[i]
		q.Row = row
		if err := row.numbers(map[string]**float64{"jyr": &q.ParentProfit, "kfjlr": &q.AdjustedProfit}); err != nil {
			return nil, err
		}
	}
	// 扣非净利润单独返回，历史期数可能比主表少。
	byDate := make(map[string]*ReportMetric, len(reports))
	for i, row := range reports {
		if byDate[row.Date] != nil {
			return nil, fmt.Errorf("F10 主要指标报告期重复: %s", row.Date)
		}
		m := &out.Reports[i]
		m.Row = row
		if err := row.numbers(map[string]**float64{"mgsy": &m.EPS, "jyr": &m.ParentProfit}); err != nil {
			return nil, err
		}
		byDate[row.Date] = m
	}
	for _, row := range adjusted {
		m := byDate[row.Date]
		if m == nil {
			return nil, fmt.Errorf("F10 扣非净利润报告期重复或无法匹配: %s", row.Date)
		}
		if err := row.numbers(map[string]**float64{"kfjlr": &m.AdjustedProfit}); err != nil {
			return nil, err
		}
		m.Fields = append(m.Fields, row.Fields...)
		delete(byDate, row.Date)
	}
	return out, nil
}

// Shares 是股本结构记录。Date 可为非季末日期，Total 为总股本（股）。
type Shares struct {
	Row
	Total *float64
}

// GetShares 查询一只股票的历史股本结构。
func GetShares(code string) ([]Shares, error) {
	sets, err := query(code, "gbjg")
	if err != nil {
		return nil, err
	}
	rows, err := sets[0].rows("T002")
	if err != nil {
		return nil, err
	}
	list := make([]Shares, len(rows))
	for i, row := range rows {
		list[i].Row = row
		if err := row.numbers(map[string]**float64{"T003": &list[i].Total}); err != nil {
			return nil, err
		}
	}
	return list, nil
}
