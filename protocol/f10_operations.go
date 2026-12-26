package protocol

type F10Operations struct {
	Funding      []F10Proceeds    // 募集资金来源
	Equity       []F10Equity      // 股权投资
	Projects     []F10Project     // 项目投资
	Transfers    []F10Transfer    // 股权转让
	Mergers      []F10Merger      // 收购兼并
	Related      []F10RelatedDeal // 关联交易
	Pledges      []F10Pledge      // 股权质押
	Guarantees   []F10Guarantee   // 担保明细
	Events       []F10Article     // 重大事项
	PledgeTotals []F10PledgeTotal // 累计质押
}

func (p *F10Operations) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "募集资金来源":
		p.Funding, err = f10Rows(s, 1, 4, func(r []string, g f10Grid) F10Proceeds {
			return F10Proceeds{Type: r[0], Start: r[1], Price: r[2], Net: r[3]}
		})

	case "股权投资":
		p.Equity, err = f10Rows(s, 6, 7, func(r []string, g f10Grid) F10Equity {
			return F10Equity{
				Target: r[0], Initial: r[1], Shares: r[2],
				Ratio: r[3], BookValue: r[4], Profit: r[5],
				Currency: r[6], Date: f10Date.FindString(g.note),
			}
		})

	case "项目投资":
		p.Projects, err = f10Rows(s, 4, 7, func(r []string, g f10Grid) F10Project {
			return F10Project{
				Name: r[0], Committed: r[1], Investment: r[2],
				Total: r[3], Progress: r[4], Benefit: r[5],
				Due: r[6], Date: f10Date.FindString(g.note),
			}
		})

	case "股权转让":
		for _, b := range s.boxes() {
			var v F10Transfer
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "公告日期":
					v.Date = value
				case "转让比例(%)":
					v.Ratio = value
				case "交易金额(元)":
					v.Amount = value
				case "转让价格(元)":
					v.Price = value
				case "转让股数(股)":
					v.Shares = value
				case "转让进度":
					v.Status = value
				case "转让方":
					v.Seller = value
				case "受让方":
					v.Buyer = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Transfers = append(p.Transfers, v)
		}

	case "收购兼并":
		for _, b := range s.boxes() {
			var v F10Merger
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "公告日期":
					v.Date = value
				case "交易金额(元)":
					v.Amount = value
				case "币种":
					v.Currency = value
				case "交易进度":
					v.Status = value
				case "交易标的":
					v.Target = value
				case "标的类型":
					v.Type = value
				case "买方":
					v.Buyer = value
				case "卖方":
					v.Seller = value
				case "交易概述":
					v.Summary = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Mergers = append(p.Mergers, v)
		}

	case "关联交易":
		for _, b := range s.boxes() {
			var v F10RelatedDeal
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "公告日期":
					v.Date = value
				case "关联方":
					v.Party = value
				case "关联关系":
					v.Relationship = value
				case "支付方式":
					v.Payment = value
				case "交易方式":
					v.Method = value
				case "交易详情":
					v.Details = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Related = append(p.Related, v)
		}

	case "股权质押":
		for _, b := range s.boxes() {
			var v F10Pledge
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "公告日期":
					v.Date = value
				case "质押股数(万股)":
					v.Shares = value
				case "质押占所持股(%)":
					v.HoldingRatio = value
				case "质押占总股本(%)":
					v.Ratio = value
				case "股东名称":
					v.Holder = value
				case "质押方":
					v.Party = value
				case "质押起始日":
					v.Start = value
				case "质押截止日":
					v.End = value
				case "实际解押日":
					v.ReleaseDate = value
				case "解押股数(万股)":
					v.Released = value
				case "质押说明":
					v.Details = value
				case "解押说明":
					v.Release = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Pledges = append(p.Pledges, v)
		}
		for _, row := range s.fixed("股东名称", 1, 0, 29, 46, 65, 86) {
			r := row.cells
			p.PledgeTotals = append(p.PledgeTotals, F10PledgeTotal{r[0], r[1], r[2], r[3], r[4]})
		}
	case "担保明细":
		p.Guarantees, err = f10Rows(s, 7, 9, func(r []string, g f10Grid) F10Guarantee {
			return F10Guarantee{
				Guarantor: r[0], Beneficiary: r[1], Amount: r[2],
				Currency: r[3], Start: r[4], End: r[5],
				Type: r[6], Completed: r[7], Related: r[8],
				Date: f10Date.FindString(g.note),
			}
		})

	case "重大事项":
		p.Events = s.articles()

	default:
		return false, nil
	}
	return true, err
}

type F10Proceeds struct {
	Type  string // 来源类别
	Start string // 发行起始日期
	Price string // 发行价
	Net   string // 实际募集资金净额(元)
}

type F10Equity struct {
	Target    string // 所持对象
	Initial   string // 初始投资(万元)
	Shares    string // 持有数量(万股)
	Ratio     string // 占公司股权(%)
	BookValue string // 账面价值(万元)
	Profit    string // 报告期损益(万元)
	Currency  string // 币种
	Date      string // 截止日期
}

type F10Project struct {
	Name       string // 项目名称
	Committed  string // 承诺投入(元)
	Investment string // 本期投入(元)
	Total      string // 累计投入(元)
	Progress   string // 项目进度(%)
	Benefit    string // 本期实现效益(元)
	Due        string // 预计完成日期
	Date       string // 截止日期
}

type F10Transfer struct {
	Date   string     // 公告日期
	Ratio  string     // 转让比例(%)
	Amount string     // 交易金额(元)
	Price  string     // 转让价格(元)
	Shares string     // 转让股数(股)
	Status string     // 转让进度
	Seller string     // 转让方
	Buyer  string     // 受让方
	Other  []F10Field // 扩展字段
}

type F10Merger struct {
	Date     string     // 公告日期
	Amount   string     // 交易金额(元)
	Currency string     // 币种
	Status   string     // 交易进度
	Target   string     // 交易标的
	Type     string     // 标的类型
	Buyer    string     // 买方
	Seller   string     // 卖方
	Summary  string     // 交易概述
	Other    []F10Field // 扩展字段
}

type F10RelatedDeal struct {
	Date         string     // 公告日期
	Party        string     // 关联方
	Relationship string     // 关联关系
	Payment      string     // 支付方式
	Method       string     // 交易方式
	Details      string     // 交易详情
	Other        []F10Field // 扩展字段
}

type F10Pledge struct {
	Date         string     // 公告日期
	Shares       string     // 质押股数(万股)
	HoldingRatio string     // 质押占所持股(%)
	Ratio        string     // 质押占总股本(%)
	Holder       string     // 股东名称
	Party        string     // 质押方
	Start        string     // 质押起始日
	End          string     // 质押截止日
	ReleaseDate  string     // 实际解押日
	Released     string     // 解押股数(万股)
	Details      string     // 质押说明
	Release      string     // 解押说明
	Other        []F10Field // 扩展字段
}

type F10Guarantee struct {
	Guarantor   string // 担保方
	Beneficiary string // 被担保方
	Amount      string // 担保金额(元)
	Currency    string // 币种
	Start       string // 担保起始日
	End         string // 担保截止日
	Type        string // 担保类型
	Completed   string // 是否履行完毕
	Related     string // 是否关联交易
	Date        string // 截止日期
}

type F10PledgeTotal struct {
	Name         string // 股东名称
	Shares       string // 累计质押股数（股）
	Ratio        string // 占总股本比例（%）
	HoldingRatio string // 占持股比例（%）
	Date         string // 公告日期
}
