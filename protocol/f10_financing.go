package protocol

type F10Financing struct {
	Summary        []F10Funding       // 募资派现
	Dividends      []F10Dividend      // 分红
	RightsPlans    []F10RightsPlan    // 配股预案
	Rights         []F10Rights        // 已实施配股
	PlacementPlans []F10PlacementPlan // 增发预案
	Placements     []F10Placement     // 已实施增发
	Incentives     []F10Incentive     // 股权激励
	Convertibles   []F10Convertible   // 可转债发行与上市
}

func (p *F10Financing) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "募资派现":
		for _, b := range s.boxes() {
			var v F10Funding
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "首发股数(万股)":
					v.IssueShares = value
				case "首发募资总额(万)":
					v.IPO = value
				case "已实施配股次数":
					v.RightsCount = value
				case "配股募资总额(万)":
					v.Rights = value
				case "已实施增发次数":
					v.PlacementCount = value
				case "增发募资总额(万)":
					v.Placement = value
				case "已实施股权激励和授予次数":
					v.IncentiveCount = value
				case "激励和授予募资总额(万)":
					v.Incentives = value
				case "派现次数":
					v.DividendCount = value
				case "派现总额(万)":
					v.Dividends = value
				case "募资与派现总额比":
					v.Ratio = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Summary = append(p.Summary, v)
		}

	case "分红":
		p.Dividends, err = f10Rows(s, 0, 7, func(r []string, g f10Grid) F10Dividend {
			return F10Dividend{Period: r[0], Plan: r[1], Status: r[2], RecordDate: r[3], ExDate: r[4], EPS: r[5], WeightedROE: r[6]}
		})

	case "配股预案":
		for _, g := range s.fixed("公告日期", 0, 0, 13, 26, 48, 63, 76) {
			r := g.cells
			p.RightsPlans = append(p.RightsPlans, F10RightsPlan{
				Date: r[0], Status: r[1], Shares: r[2],
				Ratio: r[3], Upper: r[4], Lower: r[5],
			})
		}

	case "已实施配股":
		for _, g := range s.fixed("公告日期", 0, 0, 13, 30, 45, 66, 79) {
			r := g.cells
			p.Rights = append(p.Rights, F10Rights{Date: r[0], Ratio: r[1], Price: r[2], Shares: r[3], RecordDate: r[4], ExDate: r[5]})
		}

	case "增发预案":
		for _, b := range s.boxes() {
			var v F10PlacementPlan
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "公告日期":
					v.Date = value
				case "方案进度":
					v.Status = value
				case "发行规模(万股)":
					v.Shares = value
				case "预计募资金额(万)":
					v.Proceeds = value
				case "发行对象":
					v.Targets = value
				case "定价方式":
					v.Pricing = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.PlacementPlans = append(p.PlacementPlans, v)
		}

	case "已实施增发":
		for _, g := range s.fixed("增发日期", 0, 0, 13, 40, 53, 80) {
			r := g.cells
			p.Placements = append(p.Placements, F10Placement{Date: r[0], Method: r[1], Price: r[2], Shares: r[3], ListingDate: r[4]})
		}

	case "股权激励":
		for _, b := range s.boxes() {
			var v F10Incentive
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "最新公告日期":
					v.Date = value
				case "激励方式":
					v.Method = value
				case "方案进度":
					v.Status = value
				case "股东大会公告日":
					v.MeetingDate = value
				case "首次实施公告日":
					v.StartDate = value
				case "增发股上市日":
					v.ListingDate = value
				case "激励总数(万股/万份)":
					v.Amount = value
				case "占当时总股本比例(%)":
					v.Ratio = value
				case "期权初始行权价格":
					v.ExercisePrice = value
				case "价格说明":
					v.Pricing = value
				case "激励对象":
					v.Targets = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Incentives = append(p.Incentives, v)
		}

	case "可转债发行与上市":
		for _, b := range s.boxes() {
			var v F10Convertible
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "债券发行起始日":
					v.Start = value
				case "债券发行终止日":
					v.End = value
				case "债券代码":
					v.Code = value
				case "债券简称":
					v.Name = value
				case "计划发行总量(亿)":
					v.Planned = value
				case "实际发行总量(亿)":
					v.Issued = value
				case "实际募资金额(亿)":
					v.Proceeds = value
				case "发行期限(年)":
					v.Term = value
				case "上市日期":
					v.ListingDate = value
				case "停止交易日":
					v.HaltDate = value
				case "转股开始日":
					v.ConversionStart = value
				case "转股终止日":
					v.ConversionEnd = value
				case "初始转股价格(元)":
					v.InitialPrice = value
				case "债券到期日":
					v.Maturity = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Convertibles = append(p.Convertibles, v)
		}

	default:
		return false, nil
	}
	return true, err
}

type F10Management struct {
	Changes      []F10ManagerChange // 高管持股变动
	Managers     []F10Manager       // 高管列表
	Appointments []F10Appointment   // 高管兼职
	Bios         []F10Bio           // 高管简介
}

func (p *F10Management) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "高管持股变动":
		for _, g := range s.fixed("变动人", 6, 0, 13, 26, 33, 46, 59, 74) {
			r := g.cells
			p.Changes = append(p.Changes, F10ManagerChange{
				Name: r[0], Change: r[1], Price: r[2],
				Remaining: r[3], Method: r[4], Position: r[5],
				Date: r[6],
			})
		}

	case "高管列表":
		for _, g := range s.fixed("姓名", 1, 0, 9, 16, 35, 52, 67) {
			r := g.cells
			p.Managers = append(p.Managers, F10Manager{
				Name: r[0], Gender: r[1], Position: r[2],
				Education: r[3], Pay: r[4], Shares: r[5],
			})
		}

	case "高管兼职":
		for _, g := range s.fixed("姓名", 4, 0, 9, 42, 57, 69) {
			r := g.cells
			p.Appointments = append(p.Appointments, F10Appointment{
				Name: r[0], Employer: r[1], Position: r[2],
				Start: r[3], Paid: r[4], Date: f10Date.FindString(g.note),
			})
		}

	case "高管简介":
		for _, b := range s.boxes() {
			var v F10Bio
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "姓名":
					v.Name = value
				case "职务":
					v.Position = value
				case "性别":
					v.Gender = value
				case "学历":
					v.Education = value
				case "任职日期":
					v.Start = value
				case "持股数(万)":
					v.Shares = value
				case "简历":
					v.Resume = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Bios = append(p.Bios, v)
		}

	default:
		return false, nil
	}
	return true, err
}

type F10Funding struct {
	IssueShares    string     // 首发股数(万股)
	IPO            string     // 首发募资总额(万)
	RightsCount    string     // 已实施配股次数
	Rights         string     // 配股募资总额(万)
	PlacementCount string     // 已实施增发次数
	Placement      string     // 增发募资总额(万)
	IncentiveCount string     // 已实施股权激励和授予次数
	Incentives     string     // 激励和授予募资总额(万)
	DividendCount  string     // 派现次数
	Dividends      string     // 派现总额(万)
	Ratio          string     // 募资与派现总额比
	Other          []F10Field // 扩展字段
}

type F10Dividend struct {
	Period      string // 分红年度
	Plan        string // 分红方案
	Status      string // 方案进度
	RecordDate  string // 股权登记日
	ExDate      string // 除权派息日
	EPS         string // 每股收益(元)
	WeightedROE string // 加权ROE(%)
}

type F10RightsPlan struct {
	Date   string // 公告日期
	Status string // 方案进度
	Shares string // 预计配股数量(万股)
	Ratio  string // 每10股配售
	Upper  string // 价格上限
	Lower  string // 价格下限
}

type F10Rights struct {
	Date       string // 公告日期
	Ratio      string // 每10股配售
	Price      string // 配股价格(元)
	Shares     string // 实际配股数量(万股)
	RecordDate string // 股权登记日
	ExDate     string // 除权基准日
}

type F10PlacementPlan struct {
	Date     string     // 公告日期
	Status   string     // 方案进度
	Shares   string     // 发行规模(万股)
	Proceeds string     // 预计募资金额(万)
	Targets  string     // 发行对象
	Pricing  string     // 定价方式
	Other    []F10Field // 扩展字段
}

type F10Placement struct {
	Date        string // 增发日期
	Method      string // 发行方式
	Price       string // 发行价
	Shares      string // 发行总量(万股)
	ListingDate string // 增发上市日
}

type F10Incentive struct {
	Date          string     // 最新公告日期
	Method        string     // 激励方式
	Status        string     // 方案进度
	MeetingDate   string     // 股东大会公告日
	StartDate     string     // 首次实施公告日
	ListingDate   string     // 增发股上市日
	Amount        string     // 激励总数(万股/万份)
	Ratio         string     // 占当时总股本比例(%)
	ExercisePrice string     // 期权初始行权价格
	Pricing       string     // 价格说明
	Targets       string     // 激励对象
	Other         []F10Field // 扩展字段
}

type F10Convertible struct {
	Start           string     // 债券发行起始日
	End             string     // 债券发行终止日
	Code            string     // 债券代码
	Name            string     // 债券简称
	Planned         string     // 计划发行总量(亿)
	Issued          string     // 实际发行总量(亿)
	Proceeds        string     // 实际募资金额(亿)
	Term            string     // 发行期限(年)
	ListingDate     string     // 上市日期
	HaltDate        string     // 停止交易日
	ConversionStart string     // 转股开始日
	ConversionEnd   string     // 转股终止日
	InitialPrice    string     // 初始转股价格(元)
	Maturity        string     // 债券到期日
	Other           []F10Field // 扩展字段
}

type F10ManagerChange struct {
	Name      string // 变动人
	Change    string // 变动股数(万)
	Price     string // 均价
	Remaining string // 剩余股数(万)
	Method    string // 变动途径
	Position  string // 职位
	Date      string // 变动日期
}

type F10Manager struct {
	Name      string // 姓名
	Gender    string // 性别
	Position  string // 公司职务
	Education string // 学历
	Pay       string // 薪酬(万元)
	Shares    string // 持股数(万股)
}

type F10Appointment struct {
	Name     string // 姓名
	Employer string // 任职单位
	Position string // 兼职职务
	Start    string // 任期起始
	Paid     string // 是否领取报酬
	Date     string // 截止日期
}

type F10Bio struct {
	Name      string     // 姓名
	Position  string     // 职务
	Gender    string     // 性别
	Education string     // 学历
	Start     string     // 任职日期
	Shares    string     // 持股数(万)
	Resume    string     // 简历
	Other     []F10Field // 扩展字段
}
