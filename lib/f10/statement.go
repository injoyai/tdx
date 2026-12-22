package f10

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Statement 保留报表原始列和上游的 nhytype。同一列号在不同报表或行业中可能含义不同。
// 三张报表的金额均为元。未披露或未映射的数值为 nil。
type Statement struct {
	Row
	IndustryType int
}

// BalanceSheet 是报告期末的资产负债表。
type BalanceSheet struct {
	Statement
	TotalAssets      *float64 // 总资产
	TotalLiabilities *float64 // 总负债
	TotalEquity      *float64 // 股东权益合计
	RetainedEarnings *float64 // 未分配利润
}

// Income 是年初至报告期末的利润表。
type Income struct {
	Statement
	TotalRevenue    *float64 // 营业总收入
	Revenue         *float64 // 营业收入
	OperatingProfit *float64 // 营业利润
	TotalProfit     *float64 // 利润总额
	NetProfit       *float64 // 净利润
}

// CashFlow 是年初至报告期末的现金流量表。
type CashFlow struct {
	Statement
	Operating *float64 // 经营活动现金流量净额
	Investing *float64 // 投资活动现金流量净额
	Financing *float64 // 筹资活动现金流量净额
	NetChange *float64 // 现金及现金等价物净增加额
	Ending    *float64 // 期末现金及现金等价物余额
}

// GetBalanceSheet 查询一只股票的历史资产负债表。
func GetBalanceSheet(code string) ([]BalanceSheet, error) {
	return statements(code, "zcfzb", func(b *BalanceSheet, s Statement) error {
		b.Statement = s
		switch s.IndustryType {
		case 0:
			return s.numbers(map[string]**float64{
				"T039": &b.TotalAssets, "T062": &b.TotalLiabilities,
				"T071": &b.TotalEquity, "T067": &b.RetainedEarnings,
			})
		case 1:
			return s.numbers(map[string]**float64{
				"T048": &b.TotalAssets, "T083": &b.TotalLiabilities,
				"T093": &b.TotalEquity, "T089": &b.RetainedEarnings,
			})
		}
		return nil
	})
}

// GetIncome 查询一只股票的历史利润表。
func GetIncome(code string) ([]Income, error) {
	return statements(code, "lyb", func(i *Income, s Statement) error {
		i.Statement = s
		switch s.IndustryType {
		case 0:
			return s.numbers(map[string]**float64{
				"T035": &i.TotalRevenue, "T008": &i.Revenue, "T020": &i.OperatingProfit,
				"T026": &i.TotalProfit, "T029": &i.NetProfit,
			})
		case 1:
			return s.numbers(map[string]**float64{
				"T008": &i.Revenue, "T042": &i.OperatingProfit,
				"T047": &i.TotalProfit, "T050": &i.NetProfit,
			})
		}
		return nil
	})
}

// GetCashFlow 查询一只股票的历史现金流量表。
func GetCashFlow(code string) ([]CashFlow, error) {
	return statements(code, "xjllb", func(c *CashFlow, s Statement) error {
		c.Statement = s
		switch s.IndustryType {
		case 0:
			return s.numbers(map[string]**float64{
				"T017": &c.Operating, "T029": &c.Investing, "T038": &c.Financing,
				"T041": &c.NetChange, "T043": &c.Ending,
			})
		case 1:
			return s.numbers(map[string]**float64{
				"T033": &c.Operating, "T044": &c.Investing, "T055": &c.Financing,
				"T058": &c.NetChange, "T060": &c.Ending,
			})
		}
		return nil
	})
}

func statements[T any](code, table string, decode func(*T, Statement) error) ([]T, error) {
	sets, err := query(code, table)
	if err != nil {
		return nil, err
	}
	industry, err := metadata(sets, table)
	if err != nil {
		return nil, err
	}
	rows, err := sets[0].rows("rq")
	if err != nil {
		return nil, err
	}
	list := make([]T, len(rows))
	for i, row := range rows {
		if err := decode(&list[i], Statement{row, industry}); err != nil {
			return nil, fmt.Errorf("%s %s: %w", code, table, err)
		}
	}
	return list, nil
}

func metadata(sets []resultSet, table string) (int, error) {
	meta := sets[len(sets)-1]
	kind := slices.Index(meta.ColName, "rtype")
	industry := slices.Index(meta.ColName, "nhytype")
	if len(sets) < 2 || len(meta.Content) != 1 || kind < 0 || industry < 0 {
		return 0, fmt.Errorf("F10 %s 缺少报表类型或行业信息", table)
	}
	var name string
	var n *int
	if json.Unmarshal(meta.Content[0][kind], &name) != nil || name != table ||
		json.Unmarshal(meta.Content[0][industry], &n) != nil || n == nil {
		return 0, fmt.Errorf("F10 %s 报表类型或行业信息无效", table)
	}
	return *n, nil
}
