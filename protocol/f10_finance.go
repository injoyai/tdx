package protocol

type F10Finance struct {
	Metrics       []F10Metrics       // 主要财务指标
	Solvency      []F10Solvency      // 偿债能力指标
	Efficiency    []F10Efficiency    // 营运能力指标
	Profitability []F10Profitability // 盈利能力指标
	Growth        []F10Growth        // 成长能力指标
	Bank          []F10Bank          // 银行专项指标
	Loans         []F10Loans         // 贷款五级分类
	Insurance     []F10Insurance     // 保险专项指标
	Broker        []F10Broker        // 券商专项指标
	BalanceSheet  []F10BalanceSheet  // 资产负债表摘要
	Income        []F10Income        // 利润表摘要
	CashFlow      []F10CashFlow      // 现金流量表摘要
	Changes       []F10MetricChange  // 指标变动说明
	Quarters      []F10Quarter       // 环比分析
}

func (p *F10Finance) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "主要财务指标":
		p.Metrics, err = f10Periods[F10Metrics](s)

	case "偿债能力指标":
		p.Solvency, err = f10Periods[F10Solvency](s)

	case "营运能力指标":
		p.Efficiency, err = f10Periods[F10Efficiency](s)

	case "盈利能力指标":
		p.Profitability, err = f10Periods[F10Profitability](s)

	case "成长能力指标":
		p.Growth, err = f10Periods[F10Growth](s)

	case "银行专项指标":
		p.Bank, err = f10Periods[F10Bank](s)

	case "贷款五级分类":
		p.Loans, err = f10Periods[F10Loans](s)

	case "保险专项指标":
		p.Insurance, err = f10Periods[F10Insurance](s)

	case "券商专项指标":
		p.Broker, err = f10Periods[F10Broker](s)

	case "资产负债表摘要":
		p.BalanceSheet, err = f10Periods[F10BalanceSheet](s)

	case "利润表摘要":
		p.Income, err = f10Periods[F10Income](s)

	case "现金流量表摘要":
		p.CashFlow, err = f10Periods[F10CashFlow](s)

	case "指标变动说明":
		p.Changes, err = f10Rows(s, 4, 5, func(r []string, g f10Grid) F10MetricChange {
			return F10MetricChange{
				Item: r[0], Reason: r[1], Current: r[2],
				Previous: r[3], Change: r[4], Date: f10Date.FindString(g.note),
			}
		})

	case "环比分析":
		p.Quarters, err = f10Rows(s, 0, 5, func(r []string, g f10Grid) F10Quarter {
			return F10Quarter{Quarter: r[0], Revenue: r[1], RevenueRatio: r[2], Profit: r[3], ProfitRatio: r[4], Year: g.header[0]}
		})

	default:
		return false, nil
	}
	return true, err
}

type F10Capital struct {
	Shares   []F10ShareCapital  // 股本结构
	Changes  []F10CapitalChange // 股本变化
	Unlocks  []F10Unlock        // 限售解禁
	Buybacks []F10Buyback       // 股票回购
}

func (p *F10Capital) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "股本结构":
		for _, b := range s.boxes() {
			g, e := b.grid(0)
			if e != nil {
				return true, e
			}
			if len(g.header) < 2 {
				continue
			}
			for i, v := range g.header[1:] {
				r := F10ShareCapital{Date: v}
				for _, row := range g.rows {
					value := f10Value(row[i+1])
					switch row[0] {
					case "总股本":
						r.Total = value
					case "A股合计":
						r.A = value
					case "B股":
						r.B = value
					case "H股/S股":
						r.HS = value
					case "其他":
						r.Others = value
					case "流通A股":
						r.Tradable = value
					case "限售A股":
						r.Restricted = value
					case "实际流通A股":
						r.Float = value
					default:
						r.Other = append(r.Other, F10Field{row[0], value})
					}
				}
				p.Shares = append(p.Shares, r)
			}
		}

	case "股本变化":
		p.Changes, err = f10Rows(s, 0, 5, func(r []string, g f10Grid) F10CapitalChange {
			return F10CapitalChange{Date: r[0], Reason: r[1], Total: r[2], A: r[3], Float: r[4]}
		})

	case "限售解禁":
		p.Unlocks, err = f10Rows(s, 0, 6, func(r []string, g f10Grid) F10Unlock {
			return F10Unlock{Index: r[0], Holder: r[1], Reason: r[2], Date: r[3], Shares: r[4], Status: r[5]}
		})

	case "股票回购":
		p.Buybacks, err = f10Periods[F10Buyback](s)

	default:
		return false, nil
	}
	return true, err
}

type F10Institutions struct {
	Summary    []F10InstitutionSummary // 机构持股汇总
	Northbound []F10Northbound         // 北向资金
	Holdings   []F10Institution        // 机构持股明细
}

func (p *F10Institutions) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "机构持股汇总":
		p.Summary, err = f10Periods[F10InstitutionSummary](s)

	case "北向资金":
		p.Northbound, err = f10Periods[F10Northbound](s)

	case "机构持股明细":
		p.Holdings, err = f10Rows(s, 5, 7, func(r []string, g f10Grid) F10Institution {
			return F10Institution{
				Name: r[0], Type: r[1], Shares: r[2],
				Change: r[3], Value: r[4], Ratio: r[5],
				ChangeRatio: r[6], Date: f10Date.FindString(g.note),
			}
		})

	default:
		return false, nil
	}
	return true, err
}

type F10MetricChange struct {
	Item     string // 变动科目
	Reason   string // 变动原因
	Current  string // 本期数值(万)
	Previous string // 上期或期初(万)
	Change   string // 变动幅度(%)
	Date     string // 截止日期
}

type F10Quarter struct {
	Quarter      string // 季度
	Revenue      string // 主营收入(万元)
	RevenueRatio string // 收入占比(%)
	Profit       string // 净利润(万元)
	ProfitRatio  string // 净利占比(%)
	Year         string // 年度
}

type F10CapitalChange struct {
	Date   string // 变更日期
	Reason string // 原因
	Total  string // 总股本(万股)
	A      string // A股合计(万股)
	Float  string // 实际流通A股(万股)
}

type F10Unlock struct {
	Index  string // 序号
	Holder string // 股东名称
	Reason string // 解禁原因
	Date   string // 解禁日期
	Shares string // 解禁数量(万股)
	Status string // 状态
}

type F10Institution struct {
	Name        string // 机构名称
	Type        string // 机构类型
	Shares      string // 持仓数量(万股)
	Change      string // 持仓变化量(万股)
	Value       string // 持仓市值(万元)
	Ratio       string // 占流通A股比例(%)
	ChangeRatio string // 变化量占比(%)
	Date        string // 报告期
}

// F10ShareCapital 为报告日股本结构，股数以原表万股计。
type F10ShareCapital struct {
	Date       string
	Total      string     // 总股本
	A          string     // A股合计
	B          string     // B股
	HS         string     // H股/S股
	Others     string     // 其他
	Tradable   string     // 流通A股
	Restricted string     // 限售A股
	Float      string     // 实际流通A股
	Other      []F10Field // 其他股种
}
