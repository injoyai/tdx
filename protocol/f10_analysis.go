package protocol

import (
	"regexp"
	"strings"
)

type F10Business struct {
	MainBusiness    string        // 主营业务
	Segments        []F10Segment  // 主营构成分析
	Customers       []F10Customer // 前5名客户营业收入表
	Suppliers       []F10Supplier // 前5名供应商采购表
	Review          string        // 经营情况评述
	CustomerSummary string        // 前五大客户销售汇总
	SupplierSummary string        // 前五大供应商采购汇总
	ReviewDate      string        // 评述截止日期
}

func (p *F10Business) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "主营业务":
		p.MainBusiness = strings.TrimSpace(strings.Join(s.lines, ""))

	case "主营构成分析":
		for _, g := range s.fixed("项目名", 2, 0, 35, 48, 60, 74, 86) {
			r := g.cells
			p.Segments = append(p.Segments, F10Segment{
				Name: r[0], Revenue: r[1], RevenueRatio: r[2],
				Profit: r[3], ProfitRatio: r[4], Margin: r[5],
				Date: f10Date.FindString(g.note),
			})
		}

	case "前5名客户营业收入表":
		p.Customers, err = f10Rows(s, 2, 3, func(r []string, g f10Grid) F10Customer {
			return F10Customer{Name: r[0], Amount: r[1], Ratio: r[2], Date: s.date()}
		})
		p.CustomerSummary = s.summary()
	case "前5名供应商采购表":
		p.Suppliers, err = f10Rows(s, 2, 3, func(r []string, g f10Grid) F10Supplier {
			return F10Supplier{Name: r[0], Amount: r[1], Ratio: r[2], Date: s.date()}
		})
		p.SupplierSummary = s.summary()
	case "经营情况评述":
		p.ReviewDate = s.date()
		p.Review = strings.Join(s.lines, "\n")

	default:
		return false, nil
	}
	return true, err
}

type F10Industry struct {
	Name        string           // 所属行业
	Performance []F10Performance // 市场表现排名
	Size        []F10Size        // 公司规模排名
	Valuation   []F10Valuation   // 估值水平排名
	Financials  []F10PeerFinance // 财务状况排名
	Companies   string           // 行业内公司数量
}

func (p *F10Industry) read(s f10Part) (bool, error) {
	switch s.name {
	case "所属行业":
		for _, l := range s.lines {
			if _, v, ok := strings.Cut(l, ":"); ok {
				p.Name, _, _ = strings.Cut(v, "(共")
				p.Companies = f10Between(v, "(共", "家)")
			}
		}

	case "市场表现排名":
		for _, g := range s.fixed("排名", 0, 0, 9, 20, 35, 50, 65, 80) {
			r := g.cells
			p.Performance = append(p.Performance, F10Performance{
				Rank: r[0], Name: r[1], Week: r[2],
				Month: r[3], Quarter: r[4], HalfYear: r[5],
				Year: r[6], Date: f10Date.FindString(g.note),
			})
		}

	case "公司规模排名":
		for _, g := range s.fixed("排名", 0, 0, 9, 20, 35, 52, 69, 82) {
			r := g.cells
			p.Size = append(p.Size, F10Size{
				Rank: r[0], Name: r[1], MarketCap: r[2],
				FloatCap: r[3], Float: r[4], Total: r[5],
				Price: r[6], Date: f10Date.FindString(g.note),
			})
		}

	case "估值水平排名":
		for _, g := range s.fixed("排名", 0, 0, 9, 20, 35, 50, 65, 80) {
			r := g.cells
			p.Valuation = append(p.Valuation, F10Valuation{
				Rank: r[0], Name: r[1], PETTM: r[2],
				PELYR: r[3], PB: r[4], PS: r[5],
				PCF: r[6], Date: f10Date.FindString(g.note),
			})
		}

	case "财务状况排名":
		for _, g := range s.fixed("排名", 0, 0, 9, 20, 35, 50, 65, 80) {
			r := g.cells
			p.Financials = append(p.Financials, F10PeerFinance{
				Rank: r[0], Name: r[1], EPS: r[2],
				BPS: r[3], CashFlow: r[4], NetMargin: r[5],
				Growth: r[6], Date: f10Date.FindString(g.note),
			})
		}

	default:
		return false, nil
	}
	return true, nil
}

type F10Research struct {
	Ratings    []F10Rating   // 投资评级统计
	Forecasts  []F10Forecast // 盈利预测统计
	Estimates  []F10Estimate // 盈利预测明细
	Reports    []F10Article  // 研报摘要
	Visits     []F10Article  // 机构调研
	RatingDate string        // 最新评级日
	EPSYears   []string      // EPS1 至 EPS3 对应年度
}

func (p *F10Research) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "投资评级统计":
		for _, g := range s.fixed("时间段", 0, 0, 9, 22, 37, 52, 67, 82) {
			r := g.cells
			p.Ratings = append(p.Ratings, F10Rating{
				Period: r[0], Buy: r[1], Overweight: r[2],
				Neutral: r[3], Underweight: r[4], Sell: r[5],
				Total: r[6],
			})
		}
		p.RatingDate = f10Date.FindString(s.note)
	case "盈利预测统计":
		p.Forecasts, err = f10Periods[F10Forecast](s)

	case "盈利预测明细":
		for _, g := range s.fixed("日期", 0, 0, 15, 26, 35, 48, 59, 70, 81) {
			r := g.cells
			p.Estimates = append(p.Estimates, F10Estimate{
				Date: r[0], Rating: r[1], Change: r[2],
				Target: r[3], EPS1: r[4], EPS2: r[5],
				EPS3: r[6], Agency: r[7],
			})
		}
		for _, l := range s.lines {
			if strings.HasPrefix(l, "日期") {
				p.EPSYears = f10Year.FindAllString(l, -1)
				break
			}
		}
	case "研报摘要":
		p.Reports = s.articles()

	case "机构调研":
		p.Visits = s.articles()

	default:
		return false, nil
	}
	return true, err
}

type F10Segment struct {
	Name         string // 项目名
	Revenue      string // 营业收入(元)
	RevenueRatio string // 收入比例(%)
	Profit       string // 营业利润(元)
	ProfitRatio  string // 利润比例(%)
	Margin       string // 毛利率(%)
	Date         string // 截止日期
}

type F10Customer struct {
	Name   string // 客户名称
	Amount string // 营收额(万元)
	Ratio  string // 占比(%)
	Date   string // 截止日期
}

type F10Supplier struct {
	Name   string // 供应商名称
	Amount string // 采购额(万元)
	Ratio  string // 占比(%)
	Date   string // 截止日期
}

type F10Performance struct {
	Rank     string // 排名
	Name     string // 股票名称
	Week     string // 周涨跌幅(%)
	Month    string // 月涨跌幅(%)
	Quarter  string // 三月涨跌幅(%)
	HalfYear string // 半年涨跌幅(%)
	Year     string // 一年涨跌幅(%)
	Date     string // 截止日期
}

type F10Size struct {
	Rank      string // 排名
	Name      string // 股票名称
	MarketCap string // A股总市值(亿)
	FloatCap  string // A股流通市值(亿)
	Float     string // 实际流通A股(亿)
	Total     string // 总股本(亿)
	Price     string // 股价(元)
	Date      string // 截止日期
}

type F10Valuation struct {
	Rank  string // 排名
	Name  string // 股票名称
	PETTM string // 市盈率(TTM)
	PELYR string // 市盈率(LYR)
	PB    string // 市净率(MRQ)
	PS    string // 市销率(TTM)
	PCF   string // 市现率(TTM)
	Date  string // 截止日期
}

type F10PeerFinance struct {
	Rank      string // 排名
	Name      string // 股票名称
	EPS       string // 每股收益(元)
	BPS       string // 每股净资产(元)
	CashFlow  string // 每股现金流(元)
	NetMargin string // 销售净利率(%)
	Growth    string // 净利润增长率(%)
	Date      string // 截止日期
}

type F10Rating struct {
	Period      string // 时间段
	Buy         string // 买入
	Overweight  string // 增持
	Neutral     string // 中性
	Underweight string // 减持
	Sell        string // 卖出
	Total       string // 合计
}

type F10Estimate struct {
	Date   string // 日期
	Rating string // 评级
	Change string // 评级变化
	Target string // 目标价
	EPS1   string // 首年EPS
	EPS2   string // 次年EPS
	EPS3   string // 第三年EPS
	Agency string // 研究机构
}

var f10Year = regexp.MustCompile(`[0-9]{4}`)

func (s f10Part) date() string {
	for _, l := range s.lines {
		if strings.HasPrefix(strings.TrimSpace(l), "截止日期") {
			return f10Date.FindString(l)
		}
	}
	return f10Date.FindString(s.note)
}

func (s f10Part) summary() string {
	for _, l := range s.lines {
		if strings.HasPrefix(strings.TrimSpace(l), "前5") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
