package protocol

import (
	"fmt"
	"strings"
)

type F10Trading struct {
	Leaders     []F10Leader     // 交易龙虎榜
	Blocks      []F10BlockTrade // 大宗交易
	Margins     []F10Margin     // 融资融券
	Flows       []F10Flow       // 资金流向
	Lending     []F10Lending    // 战略配售可出借
	MarginNotes []string        // 折算率和当日两融信息
}

func (p *F10Trading) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "交易龙虎榜":
		p.Leaders = s.leaders()

	case "大宗交易":
		for _, g := range s.fixed("交易日期", 0, 0, 13, 30, 47, 64, 81) {
			r := g.cells
			p.Blocks = append(p.Blocks, F10BlockTrade{Date: r[0], Price: r[1], Volume: r[2], Amount: r[3], Buyer: r[4], Seller: r[5]})
		}

	case "融资融券":
		for _, g := range s.fixed("交易日期", 0, 0, 13, 30, 47, 64, 81) {
			r := g.cells
			p.Margins = append(p.Margins, F10Margin{
				Date: r[0], Balance: r[1], Purchases: r[2],
				ShortBalance: r[3], ShortSales: r[4], Total: r[5],
			})
		}
		for _, l := range s.lines {
			if strings.HasPrefix(l, "交易日期") {
				break
			}
			p.MarginNotes = append(p.MarginNotes, strings.TrimSpace(l))
		}
	case "资金流向":
		for _, l := range s.lines {
			if !f10Date.MatchString(l) || !strings.Contains(l, "│") {
				continue
			}
			r := f10Cells(l)
			if len(r) != 9 {
				return true, fmt.Errorf("资金流向列数异常")
			}
			for i, v := range r {
				r[i] = f10Value(v)
			}
			p.Flows = append(p.Flows, F10Flow{r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7], r[8]})
		}

	case "战略配售可出借":
		for _, g := range s.fixed("交易日期", 0, 0, 11, 22, 33, 44, 55, 66, 82) {
			r := g.cells
			p.Lending = append(p.Lending, F10Lending{
				Date: r[0], Restricted: r[1], Unrestricted: r[2],
				Available: r[3], Lent: r[4], Limit: r[5],
				AvailableRatio: r[6], LentRatio: r[7],
			})
		}

	default:
		return false, nil
	}
	return true, err
}

type F10Latest struct {
	Metrics       []F10LatestMetrics // 最新提示
	Questions     []F10Question      // 互动问答
	Announcements []F10Article       // 最新公告
	News          []F10Article       // 最新报道
	Leaders       []F10Leader        // 最新异动
	Blocks        []F10BlockTrade    // 大宗交易
	Margins       []F10Margin        // 融资融券
	Risks         []F10Risk          // 风险提示
	MainBusiness  string             // 主营业务
	Disclosure    string             // 最新财报披露提示
	Reminders     []F10Field         // 最新提醒
	EPS           []F10EPS           // 近五年每股收益
}

func (p *F10Latest) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "最新提示":
		err = p.summary(s)

	case "互动问答":
		for _, l := range s.lines {
			if !strings.HasPrefix(l, "│") {
				continue
			}
			r := f10Cells(l)
			if len(r) != 2 {
				return true, fmt.Errorf("问答列数异常")
			}
			if r[0] != "" {
				p.Questions = append(p.Questions, F10Question{Date: r[0]})
			}
			if len(p.Questions) == 0 {
				continue
			}
			q := &p.Questions[len(p.Questions)-1]
			if strings.HasPrefix(r[1], "答：") || q.Answer != "" {
				q.Answer += strings.TrimPrefix(r[1], "答：")
			} else {
				q.Question += strings.TrimPrefix(r[1], "问：")
			}
		}

	case "最新公告":
		p.Announcements = s.articles()

	case "最新报道":
		p.News = s.articles()

	case "最新异动":
		p.Leaders = s.leaders()

	case "大宗交易":
		p.Blocks, err = f10Rows(s, 0, 6, func(r []string, g f10Grid) F10BlockTrade {
			return F10BlockTrade{Date: r[0], Price: r[1], Volume: r[2], Amount: r[3], Buyer: r[4], Seller: r[5]}
		})

	case "融资融券":
		p.Margins, err = f10Rows(s, 0, 6, func(r []string, g f10Grid) F10Margin {
			return F10Margin{Date: r[0], Balance: r[1], Purchases: r[2], ShortBalance: r[3], ShortSales: r[4], Total: r[5]}
		})

	case "风险提示":
		for _, b := range s.boxes() {
			var v F10Risk
			err = f10Pairs(b.lines, func(k, value string) error {
				switch k {
				case "立案日期":
					v.InvestigationDate = value
				case "处罚披露日":
					v.DisclosureDate = value
				case "立案类型":
					v.Type = value
				case "案情进展":
					v.Status = value
				case "违法事实":
					v.Facts = value
				case "处罚决定":
					v.Penalty = value
				case "公告日期":
					v.Date = value
				case "函件类别":
					v.Letter = value
				case "标题":
					v.Title = value
				case "PDF原文地址":
					v.URL = value
				case "变更日期":
					v.ChangeDate = value
				case "变更类型":
					v.ChangeType = value
				case "变更原因":
					v.Reason = value
				default:
					v.Other = append(v.Other, F10Field{k, value})
				}
				return nil
			})
			if err != nil {
				return true, err
			}
			p.Risks = append(p.Risks, v)
		}

	default:
		return false, nil
	}
	return true, err
}

type F10BlockTrade struct {
	Date   string // 交易日期
	Price  string // 成交价格(元)
	Volume string // 成交数量(万股)
	Amount string // 成交金额(万元)
	Buyer  string // 买方营业部
	Seller string // 卖方营业部
}

type F10Margin struct {
	Date         string // 交易日期
	Balance      string // 融资余额(万元)
	Purchases    string // 融资买入额(万元)
	ShortBalance string // 融券余额(万元)
	ShortSales   string // 融券卖出量(万股)
	Total        string // 融资融券余额(万元)
}

type F10Flow struct {
	Date            string // 日期
	Main            string // 主力净额(元)
	MainRatio       string // 占比(%)
	ExtraLarge      string // 超大单净买入(元)
	ExtraLargeRatio string // 占比(%)
	Large           string // 大单净买入(元)
	LargeRatio      string // 占比(%)
	Active          string // 主买净额(元)
	ActiveRatio     string // 占比(%)
}

type F10Lending struct {
	Date           string // 交易日期
	Restricted     string // 限售股(股)
	Unrestricted   string // 非限售股(股)
	Available      string // 可出借股份(股)
	Lent           string // 出借余量(股)
	Limit          string // 可出借容量上限(股)
	AvailableRatio string // 可出借股份占非限售股比例(%)
	LentRatio      string // 出借余量占非限售股比例(%)
}

type F10Risk struct {
	InvestigationDate string     // 立案日期
	DisclosureDate    string     // 处罚披露日
	Type              string     // 立案类型
	Status            string     // 案情进展
	Facts             string     // 违法事实
	Penalty           string     // 处罚决定
	Date              string     // 公告日期
	Letter            string     // 函件类别
	Title             string     // 标题
	URL               string     // PDF原文地址
	ChangeDate        string     // 变更日期
	ChangeType        string     // 变更类型
	Reason            string     // 变更原因
	Other             []F10Field // 扩展字段
}

type F10Question struct {
	Date     string // 原文月日
	Question string
	Answer   string
}
type F10EPS struct {
	Year         string
	Annual       string
	ThirdQuarter string
	HalfYear     string
	FirstQuarter string
}
type F10Leader struct {
	Date    string
	Reason  string // 上榜原因
	Change  string // 涨跌幅（%）
	Volume  string // 成交量（万股）
	Amount  string // 成交额（万元）
	Buyers  []F10Seat
	Sellers []F10Seat
}
type F10Seat struct {
	Name string
	Buy  string // 买入金额（万元）
	Sell string // 卖出金额（万元）
}

func (s f10Part) leaders() []F10Leader {
	var out []F10Leader
	var item *F10Leader
	var seats *[]F10Seat
	for _, l := range s.lines {
		v := strings.TrimSpace(l)
		if strings.HasPrefix(v, "●交易日期") {
			out = append(out, F10Leader{Date: f10Date.FindString(v), Reason: f10Between(v, "信息类型:", "\n")})
			item = &out[len(out)-1]
			seats = nil
		}
		if item == nil {
			continue
		}
		switch {
		case strings.HasPrefix(v, "涨跌幅"):
			item.Change = f10Between(v, "涨跌幅(%):", " ")
			item.Volume = f10Between(v, "成交量(万股):", " ")
			item.Amount = f10Between(v, "成交额(万元):", " ")
		case strings.Contains(v, "买入前五营业部"):
			seats = &item.Buyers
		case strings.Contains(v, "卖出前五营业部"):
			seats = &item.Sellers
		case seats != nil && strings.HasPrefix(v, "│"):
			r := f10Cells(v)
			if len(r) == 3 && r[0] != "营业部名称" {
				if len(*seats) > 0 && r[1] == "" && r[2] == "" {
					(*seats)[len(*seats)-1].Name += r[0]
				} else {
					*seats = append(*seats, F10Seat{r[0], f10Value(r[1]), f10Value(r[2])})
				}
			}
		}
	}
	return out
}

func (p *F10Latest) summary(s f10Part) error {
	var sub f10Part
	flush := func() error {
		switch sub.name {
		case "主营业务":
			p.MainBusiness = strings.TrimSpace(strings.Join(sub.lines, ""))
		case "近五年每股收益对比":
			rows, e := f10Rows(sub, 0, 5, func(r []string, _ f10Grid) F10EPS { return F10EPS{r[0], r[1], r[2], r[3], r[4]} })
			if e != nil {
				return e
			}
			p.EPS = rows
		case "最新提醒", "最新财报":
			if sub.name == "最新财报" {
				p.Disclosure = sub.note
			}
			periods, e := f10Periods[F10LatestMetrics](sub)
			if e != nil {
				return e
			}
			p.Metrics = append(p.Metrics, periods...)
			for _, l := range sub.lines {
				if strings.Count(l, "│") != 2 {
					continue
				}
				v := strings.Trim(strings.TrimSpace(l), "│ ")
				if k, val, ok := strings.Cut(strings.TrimPrefix(v, "●"), ":"); ok && (strings.HasPrefix(v, "●") || val == "") {
					p.Reminders = append(p.Reminders, F10Field{k, val})
				} else if len(p.Reminders) > 0 {
					p.Reminders[len(p.Reminders)-1].Value += v
				}
			}
		}
		return nil
	}
	for _, l := range s.lines {
		if strings.HasPrefix(l, "【") {
			if err := flush(); err != nil {
				return err
			}
			title, note, _ := strings.Cut(l, "】")
			sub = f10Part{name: strings.TrimPrefix(title, "【"), note: strings.TrimSpace(note)}
		} else {
			sub.lines = append(sub.lines, l)
		}
	}
	return flush()
}
