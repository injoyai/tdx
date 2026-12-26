package protocol

import "strings"

type F10Shareholders struct {
	Control     []F10Control       // 控股股东与实际控股人
	Plans       []F10SharePlan     // 股东增减持计划
	Changes     []F10HolderChange  // 重要股东持股变动
	Top         []F10Holder        // 股东变化
	Counts      []F10HolderCount   // 股东人数变化
	Related     []F10RelatedStock  // 同大股东个股
	Funds       []F10Fund          // 基金持股
	ControlDate string             // 控制人统计日期
	Summaries   []F10HolderSummary // 十大股东持股汇总与一致行动人说明
	Exited      []F10Holder        // 较上期退出的股东
	FundSummary string             // 所有基金持股汇总
}

func (p *F10Shareholders) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "控股股东与实际控股人":
		for _, b := range s.boxes() {
			var v F10Control
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "控股股东":
					v.Controller = value
				case "第一大股东":
					v.Largest = value
				case "实际控制人":
					v.Owner = value
				case "控股关系":
					v.Relationship = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Control = append(p.Control, v)
		}
		p.ControlDate = f10Date.FindString(s.note)
	case "股东增减持计划":
		p.Plans, err = f10Rows(s, 3, 6, func(r []string, g f10Grid) F10SharePlan {
			return F10SharePlan{
				Name: r[0], Role: r[1], MaxShares: r[2],
				MaxRatio: r[3], MinAmount: r[4], MaxAmount: r[5],
				Date: f10Date.FindString(g.note), Direction: f10Between(g.note, "变动方向：", "，"), Status: f10Between(g.note, "进度：", "，"),
				Details: g.foot,
			}
		})

	case "重要股东持股变动":
		p.Changes, err = f10Rows(s, 2, 6, func(r []string, g f10Grid) F10HolderChange {
			return F10HolderChange{Period: r[0], Name: r[1], Change: r[2], Price: r[3], Shares: r[4], Method: r[5]}
		})

	case "股东变化":
		p.readTop(s.lines)
	case "股东人数变化":
		p.Counts, err = f10Rows(s, 0, 7, func(r []string, g f10Grid) F10HolderCount {
			return F10HolderCount{
				Date: r[0], Count: r[1], Change: r[2],
				ChangeRate: r[3], Average: r[4], AverageChange: r[5],
				Price: r[6],
			}
		})

	case "同大股东个股":
		for _, g := range s.fixed("排名", 0, 0, 7, 20, 31, 42, 55, 68, 83) {
			r := g.cells
			p.Related = append(p.Related, F10RelatedStock{
				Rank: r[0], Code: r[1], Name: r[2],
				Shares: r[3], Ratio: r[4], Change: r[5],
				Profit: r[6], AdjustedProfit: r[7], Holder: g.note,
				Date: f10Date.FindString(s.note),
			})
		}

	case "基金持股":
		for _, g := range s.fixed("基金名称", 1, 0, 33, 48, 65) {
			r := g.cells
			p.Funds = append(p.Funds, F10Fund{Name: r[0], Shares: r[1], Ratio: r[2], Value: r[3], Date: f10Date.FindString(g.note)})
		}
		if len(s.lines) > 0 {
			p.FundSummary = strings.TrimSpace(s.lines[0])
		}
	default:
		return false, nil
	}
	return true, err
}

type F10Control struct {
	Controller   string     // 控股股东
	Largest      string     // 第一大股东
	Owner        string     // 实际控制人
	Relationship string     // 控股关系
	Other        []F10Field // 扩展字段
}

type F10SharePlan struct {
	Name      string // 股东名称
	Role      string // 身份
	MaxShares string // 拟变动数量上限(股)
	MaxRatio  string // 上限占总股本比(%)
	MinAmount string // 拟变动资金下限(元)
	MaxAmount string // 拟变动资金上限(元)
	Date      string // 最新公告日期
	Direction string // 方向
	Status    string // 进度
	Details   string // 说明
}

type F10HolderChange struct {
	Period string // 变动期间
	Name   string // 变动人
	Change string // 变动股数(万)
	Price  string // 均价
	Shares string // 剩余股数(万)
	Method string // 变动途径
}

type F10HolderSummary struct {
	Date         string
	Tradable     bool
	Summary      string // 累计持有及占比
	Relationship string // 一致行动人关系组说明
}

// 每个报告期都有独立的持股表，表尾可能还有一致行动人说明和退出名单。
func (p *F10Shareholders) readTop(lines []string) {
	var summary *F10HolderSummary
	var rows *[]F10Holder
	pending := false
	for _, line := range lines {
		v := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(v, "●十大"):
			p.Summaries = append(p.Summaries, F10HolderSummary{Date: f10Date.FindString(v), Tradable: strings.HasPrefix(v, "●十大流通股东")})
			summary = &p.Summaries[len(p.Summaries)-1]
			rows = nil
		case summary == nil:
			continue
		case strings.HasPrefix(v, "股东名称"):
			rows = &p.Top
			pending = true
		case strings.HasPrefix(v, "较上个报告期退出"):
			rows = &p.Exited
			pending = true
		case strings.HasPrefix(v, "─"):
			if !pending {
				rows = nil
			}
			pending = false
		case rows == nil:
			if strings.HasPrefix(v, "前十大") || strings.HasPrefix(v, "主要股东") {
				summary.Summary += v
			} else {
				summary.Relationship += v
			}
		default:
			r := f10Columns(line, []int{0, 31, 44, 55, 68, 81})
			if r[2] == "" && len(*rows) > 0 {
				h := &(*rows)[len(*rows)-1]
				h.Name += r[0]
				h.Type += r[1]
				continue
			}
			h := F10Holder{Name: r[0], Type: r[1], Shares: f10Value(r[2]), Ratio: f10Value(r[3]), Change: f10Value(r[4]), Group: f10Value(r[5]), Date: summary.Date, Tradable: summary.Tradable}
			if h.Tradable {
				h.Ratio, h.ShareClass, _ = strings.Cut(h.Ratio, " ")
				h.ShareClass = strings.TrimSpace(h.ShareClass)
			}
			*rows = append(*rows, h)
		}
	}
}

type F10Holder struct {
	ShareClass string // 流通股种类
	Name       string // 股东名称
	Type       string // 股份性质或股东类别
	Shares     string // 持股数(万)
	Ratio      string // 持股比例(%)
	Change     string // 增减情况(万)
	Group      string // 一致行动人关系组
	Date       string // 截止日期
	Tradable   bool   // 是否十大流通股东
}

type F10HolderCount struct {
	Date          string // 截止日期
	Count         string // 股东人数(户)
	Change        string // 变动户数
	ChangeRate    string // 变动比率(%)
	Average       string // 人均流通股(股)
	AverageChange string // 较上期变化(%)
	Price         string // 股价(元)
}

type F10RelatedStock struct {
	Rank           string // 排名
	Code           string // 证券代码
	Name           string // 证券简称
	Shares         string // 持股数(股)
	Ratio          string // 占比(%)
	Change         string // 增减情况
	Profit         string // 归母净利润(元)
	AdjustedProfit string // 扣非净利润(元)
	Holder         string // 共同股东
	Date           string // 截止日期
}

type F10Fund struct {
	Name   string // 基金名称
	Shares string // 持股数量(万股)
	Ratio  string // 占流通A股比例(%)
	Value  string // 持有市值(万元)
	Date   string // 截止日期
}

func f10Between(s, start, end string) string {
	_, tail, _ := strings.Cut(s, start)
	v, _, _ := strings.Cut(tail, end)
	return strings.TrimSpace(v)
}
