package protocol

import (
	"fmt"
	"strconv"
	"strings"
)

// F10Profile 是 F10 公司概况中的基本资料及发行和交易信息。
// 日期沿用原文，金额和价格以元计，每股指标以元/股计。未披露的数值为 nil。
type F10Profile struct {
	// 基本资料
	CompanyName         string // 公司名称
	EnglishName         string // 英文全称
	Name                string // 证券简称
	Code                string // 证券代码
	FormerName          string // 曾用简称
	RelatedListings     string // 关联上市
	TDXIndustry         string // 通达信研究行业
	CSRCIndustry        string // 证监会行业
	SecurityType        string // 证券类别
	ListingDate         string // 上市日期
	LegalRepresentative string // 法人代表
	GeneralManager      string // 总经理
	BoardSecretary      string // 公司董秘
	Chairman            string // 董事长
	AccountingFirm      string // 会计事务所
	Phone               string // 联系电话
	Fax                 string // 传真
	Website             string // 公司网址
	Email               string // 电子邮箱
	RegisteredAddress   string // 注册地址
	OfficeAddress       string // 办公地址
	BusinessScope       string // 经营范围
	MainBusiness        string // 主营业务
	Introduction        string // 公司简介

	// 发行和交易
	StockType        string   // 股票类别
	IssueSystem      string   // 发行制度
	OnlineIssueDate  string   // 网上发行日期
	IssueMethod      string   // 发行方式
	ParValue         string   // 每股面值，含币种
	LeadUnderwriter  string   // 主承销商
	Sponsor          string   // 保荐人
	VotingRights     string   // 投票权
	ProfitStatus     string   // 盈利状态
	MarketMakers     string   // 做市商名单
	MarketMakerCount *int     // 做市商家数
	IssueShares      *float64 // 发行量（股）
	IssuePrice       *float64 // 发行价格（元）
	IssueExpenses    *float64 // 发行费用（元）
	IssueMarketCap   *float64 // 发行总市值（元）
	NetProceeds      *float64 // 募集资金净额（元）
	FirstDayOpen     *float64 // 上市首日开盘价
	FirstDayClose    *float64 // 上市首日收盘价
	DilutedPE        *float64 // 摊薄发行市盈率
	WeightedPE       *float64 // 加权发行市盈率
	PreIssueBPS      *float64 // 发行前每股净资产
	PostIssueBPS     *float64 // 发行后每股净资产
	OnlineWinRate    *float64 // 网上定价中签率（%）
	OfflineWinRate   *float64 // 网下配售中签率（%）

	EmployeeDate   string               // 员工统计日期
	EmployeeCount  *float64             // 在职员工人数
	EmployeeChange string               // 较上期变动，含百分号
	Employees      []F10EmployeeBenefit // 各年度员工效益
	Research       []F10ResearchExpense // 研发投入
	SubsidiaryDate string               // 参控股统计日期
	Subsidiaries   []F10Subsidiary      // 参股控股
	Other          []F10Field           // 新增的基本资料或发行字段
}

type F10EmployeeBenefit struct {
	Year               string
	ProfitPerEmployee  string // 人均扣非净利润（元）
	RevenuePerEmployee string // 人均营业总收入（元）
	PayPerEmployee     string // 人均薪酬（元）
}

type F10ResearchExpense struct {
	Date             string
	Employees        string // 研发人数
	Change           string // 人数变动
	EmployeeRatio    string // 研发人员占比（%）
	Total            string // 研发投入（元）
	RevenueRatio     string // 占营业收入比（%）
	Capitalized      string // 资本化金额（元）
	CapitalizedRatio string // 资本化占比（%）
	Expensed         string // 费用化金额（元）
	ExpensedRatio    string // 费用化占比（%）
}

type F10Subsidiary struct {
	Name         string // 关联方名称
	Relation     string // 参控关系
	HoldingRatio string // 持股比例（%）
	Investment   string // 投资金额（元）
	MainBusiness string // 主营业务
}

func (p *F10Profile) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "基本资料", "公司资料", "发行和交易", "发行上市":
		found := false
		err = f10Pairs(s.lines, func(key, value string) error {
			found = true
			return p.set(key, value)
		})
		if err == nil && !found && !strings.Contains(s.note, "暂无数据") {
			return true, fmt.Errorf("未找到有效字段")
		}
	case "员工效益", "研发投入":
		if s.name == "员工效益" {
			p.EmployeeDate = f10Date.FindString(s.note)
			for _, item := range strings.Split(s.note, "，") {
				key, v, _ := strings.Cut(item, ":")
				switch key {
				case "本期在职员工总数":
					if v != "" && v != "---" {
						if err := f10Number(&p.EmployeeCount, v); err != nil {
							return true, err
						}
					}
				case "较上期变动":
					p.EmployeeChange = f10Value(v)
				}
			}
		}
		for _, box := range s.boxes() {
			g, e := box.grid(0)
			if e != nil {
				return true, e
			}
			if len(g.header) < 2 {
				continue
			}
			for col, date := range g.header[1:] {
				var emp F10EmployeeBenefit
				var rd F10ResearchExpense
				group := ""
				for _, row := range g.rows {
					k, v := row[0], f10Value(row[col+1])
					switch k {
					case "人均扣非净利润(元)":
						emp.ProfitPerEmployee = v
					case "人均营业总收入(元)":
						emp.RevenuePerEmployee = v
					case "人均薪酬(元)":
						emp.PayPerEmployee = v
					case "研发人数(人)":
						rd.Employees = v
					case "较上期变动(人)":
						rd.Change = v
					case "研发人员占比(%)":
						rd.EmployeeRatio = v
					case "研发投入:", "资本化研发投入:", "费用化研发投入:":
						group = k
					case "金额(元)":
						switch group {
						case "研发投入:":
							rd.Total = v
						case "资本化研发投入:":
							rd.Capitalized = v
						case "费用化研发投入:":
							rd.Expensed = v
						}
					case "占营收比(%)":
						rd.RevenueRatio = v
					case "占研发投入比(%)":
						if group == "资本化研发投入:" {
							rd.CapitalizedRatio = v
						} else if group == "费用化研发投入:" {
							rd.ExpensedRatio = v
						}
					default:
						p.Other = append(p.Other, F10Field{date + " " + k, v})
					}
				}
				if s.name == "员工效益" {
					emp.Year = date
					p.Employees = append(p.Employees, emp)
				} else {
					rd.Date = date
					p.Research = append(p.Research, rd)
				}
			}
		}
	case "参股控股":
		p.SubsidiaryDate = f10Date.FindString(s.note)
		p.Subsidiaries, err = f10Rows(s, 2, 5, func(r []string, _ f10Grid) F10Subsidiary { return F10Subsidiary{r[0], r[1], r[2], r[3], r[4]} })
	default:
		return false, nil
	}
	return true, err
}

// 每个有效值直接赋给对应字段。上市日期在两节中可能各出现一次。
func (p *F10Profile) set(key, value string) error {
	var dst *string
	switch key {
	case "公司名称":
		dst = &p.CompanyName
	case "英文全称":
		dst = &p.EnglishName
	case "证券简称":
		dst = &p.Name
	case "证券代码":
		dst = &p.Code
	case "曾用简称":
		dst = &p.FormerName
	case "关联上市":
		dst = &p.RelatedListings
	case "通达信研究行业":
		dst = &p.TDXIndustry
	case "证监会行业":
		dst = &p.CSRCIndustry
	case "证券类别":
		dst = &p.SecurityType
	case "法人代表":
		dst = &p.LegalRepresentative
	case "总经理":
		dst = &p.GeneralManager
	case "公司董秘":
		dst = &p.BoardSecretary
	case "董事长":
		dst = &p.Chairman
	case "会计事务所":
		dst = &p.AccountingFirm
	case "联系电话":
		dst = &p.Phone
	case "传真":
		dst = &p.Fax
	case "公司网址":
		dst = &p.Website
	case "电子邮箱":
		dst = &p.Email
	case "注册地址":
		dst = &p.RegisteredAddress
	case "办公地址":
		dst = &p.OfficeAddress
	case "经营范围":
		dst = &p.BusinessScope
	case "主营业务":
		dst = &p.MainBusiness
	case "公司简介":
		dst = &p.Introduction
	case "股票类别":
		dst = &p.StockType
	case "发行制度":
		dst = &p.IssueSystem
	case "网上发行日期":
		dst = &p.OnlineIssueDate
	case "发行方式":
		dst = &p.IssueMethod
	case "每股面值":
		dst = &p.ParValue
	case "主承销商":
		dst = &p.LeadUnderwriter
	case "保荐人":
		dst = &p.Sponsor
	case "投票权":
		dst = &p.VotingRights
	case "盈利状态":
		dst = &p.ProfitStatus
	case "上市日期":
		if p.ListingDate == value {
			return nil
		}
		dst = &p.ListingDate
	case "发行量(股)":
		return f10Number(&p.IssueShares, value)
	case "发行量(万股)":
		return f10Number(&p.IssueShares, value+"e4")
	case "发行价格(元)":
		return f10Number(&p.IssuePrice, value)
	case "发行费用(万)":
		return f10Number(&p.IssueExpenses, value+"e4")
	case "发行总市值(万)":
		return f10Number(&p.IssueMarketCap, value+"e4")
	case "募集资金净额(万)":
		return f10Number(&p.NetProceeds, value+"e4")
	case "上市首日开盘价":
		return f10Number(&p.FirstDayOpen, value)
	case "上市首日收盘价":
		return f10Number(&p.FirstDayClose, value)
	case "摊薄发行市盈率":
		return f10Number(&p.DilutedPE, value)
	case "加权发行市盈率":
		return f10Number(&p.WeightedPE, value)
	case "发行前每股净资产":
		return f10Number(&p.PreIssueBPS, value)
	case "发行后每股净资产":
		return f10Number(&p.PostIssueBPS, value)
	case "网上定价中签率%":
		return f10Number(&p.OnlineWinRate, value)
	case "网下配售中签率%":
		return f10Number(&p.OfflineWinRate, value)
	default:
		if count, ok := strings.CutPrefix(key, "做市商("); ok && strings.HasSuffix(count, "家)") {
			n, err := strconv.Atoi(strings.TrimSuffix(count, "家)"))
			if err != nil || n < 0 || p.MarketMakerCount != nil {
				return fmt.Errorf("做市商字段异常: %q", key)
			}
			p.MarketMakerCount, p.MarketMakers = &n, value
		} else {
			p.Other = append(p.Other, F10Field{key, value})
		}
		return nil
	}
	if *dst != "" {
		return fmt.Errorf("字段 %q 重复或冲突", key)
	}
	*dst = value
	return nil
}

// 万股、万元在十进制文本中追加 e4 再转浮点，避免换算的二次舍入。
func f10Number(dst **float64, value string) error {
	if *dst != nil {
		return fmt.Errorf("数值字段重复")
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !isFinite(n) {
		return fmt.Errorf("数值异常: %q", value)
	}
	*dst = &n
	return nil
}
