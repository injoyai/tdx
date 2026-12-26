package protocol

type F10LatestMetrics struct {
	F10Period
	EPS              string // 每股收益(元)
	BPS              string // 每股净资产(元)
	WeightedROE      string // 加权净资产收益率(%)
	Float            string // 实际流通A股(万股)
	Restricted       string // 限售流通A股(万股)
	Total            string // 总股本(万股)
	CashFlowPerShare string // 每股经营现金流(元)
	RetainedPerShare string // 每股未分配利润(元)
	ReservePerShare  string // 每股资本公积(元)
	Revenue          string // 营业收入(万元)
	Profit           string // 利润总额(万元)
	ParentProfit     string // 归属母公司净利润(万)
	ProfitGrowth     string // 净利润增长率(%)
	Reason           string // 最新指标变动原因
}

func (r *F10LatestMetrics) set(k, v string) {
	switch k {
	case "每股收益(元)":
		r.EPS = v
	case "每股净资产(元)":
		r.BPS = v
	case "加权净资产收益率(%)":
		r.WeightedROE = v
	case "实际流通A股(万股)":
		r.Float = v
	case "限售流通A股(万股)":
		r.Restricted = v
	case "总股本(万股)":
		r.Total = v
	case "每股经营现金流(元)":
		r.CashFlowPerShare = v
	case "每股未分配利润(元)":
		r.RetainedPerShare = v
	case "每股资本公积(元)":
		r.ReservePerShare = v
	case "营业收入(万元)":
		r.Revenue = v
	case "利润总额(万元)":
		r.Profit = v
	case "归属母公司净利润(万)":
		r.ParentProfit = v
	case "净利润增长率(%)":
		r.ProfitGrowth = v
	case "最新指标变动原因":
		r.Reason = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Metrics struct {
	F10Period
	Audit                string // 审计意见
	ParentProfit         string // 归母净利(未调整:万)
	RestatedParentProfit string // 归母净利(调整后:万)
	ProfitGrowth         string // 净利润增长率(%)
	AdjustedProfit       string // 扣非净利润(万)
	TotalRevenue         string // 营业总收(未调整:万)
	RestatedTotalRevenue string // 营业总收(调整后:万)
	RevenueGrowth        string // 总营收同比增长率(%)
	WeightedROE          string // 加权净资产收益率(%)
	DebtRatio            string // 资产负债比率(%)
	ProfitCashRatio      string // 净利润现金含量(%)
	EPS                  string // 基本每股收益(元)
	AdjustedEPS          string // 每股收益-扣除(元)
	DilutedEPS           string // 每股收益-摊薄(元)
	ReservePerShare      string // 每股资本公积金(元)
	RetainedPerShare     string // 每股未分配利润(元)
	BPS                  string // 每股净资产(元)
	CashFlowPerShare     string // 每股经营现金流量(元)
}

func (r *F10Metrics) set(k, v string) {
	switch k {
	case "审计意见":
		r.Audit = v
	case "归母净利(未调整:万)":
		r.ParentProfit = v
	case "归母净利(调整后:万)":
		r.RestatedParentProfit = v
	case "净利润增长率(%)":
		r.ProfitGrowth = v
	case "扣非净利润(万)":
		r.AdjustedProfit = v
	case "营业总收(未调整:万)":
		r.TotalRevenue = v
	case "营业总收(调整后:万)":
		r.RestatedTotalRevenue = v
	case "总营收同比增长率(%)":
		r.RevenueGrowth = v
	case "加权净资产收益率(%)":
		r.WeightedROE = v
	case "资产负债比率(%)":
		r.DebtRatio = v
	case "净利润现金含量(%)":
		r.ProfitCashRatio = v
	case "基本每股收益(元)":
		r.EPS = v
	case "每股收益-扣除(元)":
		r.AdjustedEPS = v
	case "每股收益-摊薄(元)":
		r.DilutedEPS = v
	case "每股资本公积金(元)":
		r.ReservePerShare = v
	case "每股未分配利润(元)":
		r.RetainedPerShare = v
	case "每股净资产(元)":
		r.BPS = v
	case "每股经营现金流量(元)":
		r.CashFlowPerShare = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Solvency struct {
	F10Period
	CurrentRatio    string // 流动比率
	QuickRatio      string // 速动比率
	DebtRatio       string // 资产负债比率(%)
	DebtEquityRatio string // 产权比率
	CashFlowRatio   string // 现金流比率(短期债务)%
}

func (r *F10Solvency) set(k, v string) {
	switch k {
	case "流动比率":
		r.CurrentRatio = v
	case "速动比率":
		r.QuickRatio = v
	case "资产负债比率(%)":
		r.DebtRatio = v
	case "产权比率":
		r.DebtEquityRatio = v
	case "现金流比率(短期债务)%":
		r.CashFlowRatio = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Efficiency struct {
	F10Period
	ReceivableTurnover   string // 应收账款周转率
	InventoryTurnover    string // 存货周转率
	CurrentAssetTurnover string // 流动资产周转率
	FixedAssetTurnover   string // 固定资产周转率
	AssetTurnover        string // 总资产周转率
}

func (r *F10Efficiency) set(k, v string) {
	switch k {
	case "应收账款周转率":
		r.ReceivableTurnover = v
	case "存货周转率":
		r.InventoryTurnover = v
	case "流动资产周转率":
		r.CurrentAssetTurnover = v
	case "固定资产周转率":
		r.FixedAssetTurnover = v
	case "总资产周转率":
		r.AssetTurnover = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Profitability struct {
	F10Period
	ROE             string // 净资产收益率（%）
	GrossMargin     string // 销售毛利率（%）
	OperatingMargin string // 营业利润率（%）
	NetMargin       string // 销售净利率（%）
	ROA             string // 总资产净利率（%）
}

func (r *F10Profitability) set(k, v string) {
	switch k {
	case "净资产收益率":
		r.ROE = v
	case "销售毛利率":
		r.GrossMargin = v
	case "营业利润率":
		r.OperatingMargin = v
	case "销售净利率":
		r.NetMargin = v
	case "总资产净利率":
		r.ROA = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Growth struct {
	F10Period
	Revenue         string // 营业收入增长率（%）
	OperatingProfit string // 营业利润增长率（%）
	NetProfit       string // 净利润增长率（%）
	Equity          string // 净资产增长率（%）
	Assets          string // 总资产增长率（%）
}

func (r *F10Growth) set(k, v string) {
	switch k {
	case "营业收入增长率":
		r.Revenue = v
	case "营业利润增长率":
		r.OperatingProfit = v
	case "净利润增长率":
		r.NetProfit = v
	case "净资产增长率":
		r.Equity = v
	case "总资产增长率":
		r.Assets = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Bank struct {
	F10Period
	NetCapital              string // 资本净额(元)
	CoreTierOne             string // 核心一级资本净额(元)
	RiskWeightedAssets      string // 风险加权资产(元)
	Deposits                string // 存款总额(元)
	Loans                   string // 贷款总额(元)
	NonPerformingLoans      string // 不良贷款(元)
	LoanDepositRatio        string // 存贷比例%
	CapitalAdequacy         string // 资本充足率%
	CoreTierOneRatio        string // 核心一级资本充足率%
	NPLRatio                string // 不良贷款率%
	ProvisionCoverage       string // 不良贷款拨备覆盖率%
	NetInterestSpread       string // 净利差%
	NetInterestMargin       string // 净息差%
	CostIncomeRatio         string // 成本收入比%
	NonInterestRatio        string // 非利息收入占营业收入比%
	AssetYield              string // 生息资产平均收益率%
	LiabilityCost           string // 计息负债平均成本率%
	LargestLoanRatio        string // 单一最大客户贷款比例%
	TopTenLoanRatio         string // 最大十家客户贷款比例%
	LiquidityRatio          string // 短期资产流动性比例(人民币)%
	InterbankBorrowingRatio string // 拆入资金比例%
	InterbankLendingRatio   string // 拆出资金比例%
}

func (r *F10Bank) set(k, v string) {
	switch k {
	case "资本净额(元)":
		r.NetCapital = v
	case "核心一级资本净额(元)":
		r.CoreTierOne = v
	case "风险加权资产(元)":
		r.RiskWeightedAssets = v
	case "存款总额(元)":
		r.Deposits = v
	case "贷款总额(元)":
		r.Loans = v
	case "不良贷款(元)":
		r.NonPerformingLoans = v
	case "存贷比例%":
		r.LoanDepositRatio = v
	case "资本充足率%":
		r.CapitalAdequacy = v
	case "核心一级资本充足率%":
		r.CoreTierOneRatio = v
	case "不良贷款率%":
		r.NPLRatio = v
	case "不良贷款拨备覆盖率%":
		r.ProvisionCoverage = v
	case "净利差%":
		r.NetInterestSpread = v
	case "净息差%":
		r.NetInterestMargin = v
	case "成本收入比%":
		r.CostIncomeRatio = v
	case "非利息收入占营业收入比%":
		r.NonInterestRatio = v
	case "生息资产平均收益率%":
		r.AssetYield = v
	case "计息负债平均成本率%":
		r.LiabilityCost = v
	case "单一最大客户贷款比例%":
		r.LargestLoanRatio = v
	case "最大十家客户贷款比例%":
		r.TopTenLoanRatio = v
	case "短期资产流动性比例(人民币)%":
		r.LiquidityRatio = v
	case "拆入资金比例%":
		r.InterbankBorrowingRatio = v
	case "拆出资金比例%":
		r.InterbankLendingRatio = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Loans struct {
	F10Period
	Normal               string // 正常类(元)
	Watch                string // 关注类(元)
	Substandard          string // 次级类(元)
	Doubtful             string // 可疑类(元)
	Loss                 string // 损失类(元)
	Total                string // 贷款合计(元)
	NormalMigration      string // 正常类贷款迁徙率%
	WatchMigration       string // 关注类贷款迁徙率%
	SubstandardMigration string // 次级类贷款迁徙率%
	DoubtfulMigration    string // 可疑类贷款迁徙率%
}

func (r *F10Loans) set(k, v string) {
	switch k {
	case "正常类(元)":
		r.Normal = v
	case "关注类(元)":
		r.Watch = v
	case "次级类(元)":
		r.Substandard = v
	case "可疑类(元)":
		r.Doubtful = v
	case "损失类(元)":
		r.Loss = v
	case "贷款合计(元)":
		r.Total = v
	case "正常类贷款迁徙率%":
		r.NormalMigration = v
	case "关注类贷款迁徙率%":
		r.WatchMigration = v
	case "次级类贷款迁徙率%":
		r.SubstandardMigration = v
	case "可疑类贷款迁徙率%":
		r.DoubtfulMigration = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10BalanceSheet struct {
	F10Period
	CentralBankDeposits       string // 现金及存放中央银行款项（万元）
	InterbankDeposits         string // 存放同业款项（万元）
	Loans                     string // 发放贷款及垫款（万元）
	InterbankLending          string // 拆出资金（万元）
	PreciousMetals            string // 贵金属（万元）
	HeldToMaturity            string // 持有至到期投资（万元）
	DebtInvestments           string // 债权投资（万元）
	OtherDebtInvestments      string // 其他债权投资（万元）
	OtherEquityInvestments    string // 其他权益工具投资（万元）
	LongTermEquityInvestments string // 长期股权投资（万元）
	FixedAssets               string // 固定资产（万元）
	Goodwill                  string // 商誉（万元）
	Assets                    string // 资产总计（万元）
	CentralBankBorrowing      string // 向中央银行借款（万元）
	DepositsFromBanks         string // 同业及其他金融机构存放款项（万元）
	InterbankBorrowing        string // 拆入资金（万元）
	CustomerDeposits          string // 吸收存款（万元）
	RepurchaseLiabilities     string // 卖出回购金融资产款（万元）
	Liabilities               string // 负债合计（万元）
	PaidInOrShareCapital      string // 实收资本(或股本)（万元）
	CapitalSurplus            string // 资本公积（万元）
	SurplusReserve            string // 盈余公积（万元）
	RetainedEarnings          string // 未分配利润（万元）
	ParentEquityTotal         string // 归属于母公司所有者权益合计（万元）
	MinorityInterests         string // 少数股东权益（万元）
	Equity                    string // 股东权益合计（万元）
	Cash                      string // 货币资金（万元）
	Inventory                 string // 存货（万元）
	NotesAndReceivables       string // 应收票据及应收账款（万元）
	ContractAssets            string // 合同资产（万元）
	Prepayments               string // 预付款项（万元）
	OtherReceivables          string // 其他应收款（万元）
	CurrentAssets             string // 流动资产合计（万元）
	AvailableForSale          string // 可出售金融资产（万元）
	NetFixedAssets            string // 固定资产净额（万元）
	Construction              string // 在建工程（万元）
	Intangibles               string // 无形资产（万元）
	NonCurrentAssets          string // 非流动资产合计（万元）
	NotesAndPayables          string // 应付票据及应付账款（万元）
	Advances                  string // 预收款项（万元）
	ContractLiabilities       string // 合同负债（万元）
	CurrentLiabilities        string // 流动负债（万元）
	LongTermBorrowing         string // 长期借款（万元）
	LongTermPayables          string // 长期应付款（万元）
	NonCurrentLiabilities     string // 非流动负债（万元）
	PaidInCapital             string // 实收资本（万元）
	CapitalReserve            string // 资本公积金（万元）
	ParentEquity              string // 归属母公司权益（万元）
	SettlementReserves        string // 结算备付金（万元）
	MarginLoans               string // 融出资金（万元）
	FairValueAssets           string // 公允计量的金融资产（万元）
	DerivativeAssets          string // 衍生金融资产（万元）
	SeatFees                  string // 交易席位费（万元）
	ShortTermBorrowing        string // 短期借款（万元）
	ShortTermFinancing        string // 应付短期融资款（万元）
	FairValueLiabilities      string // 公允计量的金融负债（万元）
	BrokeragePayables         string // 代理买卖证券款（万元）
	UnderwritingPayables      string // 代理承销证券款（万元）
	DerivativeLiabilities     string // 衍生金融负债（万元）
	PremiumsReceivable        string // 应收保费（万元）
	TimeDeposits              string // 定期存款（万元）
	AdvancePremiums           string // 预收保费（万元）
	ReinsurancePayables       string // 应付分保账款（万元）
	ClaimsPayable             string // 应付赔付款（万元）
	PolicyDividendsPayable    string // 应付保单红利（万元）
}

func (r *F10BalanceSheet) set(k, v string) {
	switch k {
	case "现金及存放中央银行款项":
		r.CentralBankDeposits = v
	case "存放同业款项":
		r.InterbankDeposits = v
	case "发放贷款及垫款":
		r.Loans = v
	case "拆出资金":
		r.InterbankLending = v
	case "贵金属":
		r.PreciousMetals = v
	case "持有至到期投资":
		r.HeldToMaturity = v
	case "债权投资":
		r.DebtInvestments = v
	case "其他债权投资":
		r.OtherDebtInvestments = v
	case "其他权益工具投资":
		r.OtherEquityInvestments = v
	case "长期股权投资":
		r.LongTermEquityInvestments = v
	case "固定资产":
		r.FixedAssets = v
	case "商誉":
		r.Goodwill = v
	case "资产总计":
		r.Assets = v
	case "向中央银行借款":
		r.CentralBankBorrowing = v
	case "同业及其他金融机构存放款项":
		r.DepositsFromBanks = v
	case "拆入资金":
		r.InterbankBorrowing = v
	case "吸收存款":
		r.CustomerDeposits = v
	case "卖出回购金融资产款":
		r.RepurchaseLiabilities = v
	case "负债合计":
		r.Liabilities = v
	case "实收资本(或股本)":
		r.PaidInOrShareCapital = v
	case "资本公积":
		r.CapitalSurplus = v
	case "盈余公积":
		r.SurplusReserve = v
	case "未分配利润":
		r.RetainedEarnings = v
	case "归属于母公司所有者权益合计":
		r.ParentEquityTotal = v
	case "少数股东权益":
		r.MinorityInterests = v
	case "股东权益合计":
		r.Equity = v
	case "货币资金":
		r.Cash = v
	case "存货":
		r.Inventory = v
	case "应收票据及应收账款":
		r.NotesAndReceivables = v
	case "合同资产":
		r.ContractAssets = v
	case "预付款项":
		r.Prepayments = v
	case "其他应收款":
		r.OtherReceivables = v
	case "流动资产合计":
		r.CurrentAssets = v
	case "可出售金融资产":
		r.AvailableForSale = v
	case "固定资产净额":
		r.NetFixedAssets = v
	case "在建工程":
		r.Construction = v
	case "无形资产":
		r.Intangibles = v
	case "非流动资产合计":
		r.NonCurrentAssets = v
	case "应付票据及应付账款":
		r.NotesAndPayables = v
	case "预收款项":
		r.Advances = v
	case "合同负债":
		r.ContractLiabilities = v
	case "流动负债":
		r.CurrentLiabilities = v
	case "长期借款":
		r.LongTermBorrowing = v
	case "长期应付款":
		r.LongTermPayables = v
	case "非流动负债":
		r.NonCurrentLiabilities = v
	case "实收资本":
		r.PaidInCapital = v
	case "资本公积金":
		r.CapitalReserve = v
	case "归属母公司权益":
		r.ParentEquity = v
	case "结算备付金":
		r.SettlementReserves = v
	case "融出资金":
		r.MarginLoans = v
	case "公允计量的金融资产":
		r.FairValueAssets = v
	case "衍生金融资产":
		r.DerivativeAssets = v
	case "交易席位费":
		r.SeatFees = v
	case "短期借款":
		r.ShortTermBorrowing = v
	case "应付短期融资款":
		r.ShortTermFinancing = v
	case "公允计量的金融负债":
		r.FairValueLiabilities = v
	case "代理买卖证券款":
		r.BrokeragePayables = v
	case "代理承销证券款":
		r.UnderwritingPayables = v
	case "衍生金融负债":
		r.DerivativeLiabilities = v
	case "应收保费":
		r.PremiumsReceivable = v
	case "定期存款":
		r.TimeDeposits = v
	case "预收保费":
		r.AdvancePremiums = v
	case "应付分保账款":
		r.ReinsurancePayables = v
	case "应付赔付款":
		r.ClaimsPayable = v
	case "应付保单红利":
		r.PolicyDividendsPayable = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Income struct {
	F10Period
	TotalRevenue          string // 营业总收入（万元）
	NetInterest           string // 利息净收入（万元）
	NetFees               string // 手续费及佣金净收入（万元）
	InvestmentIncome      string // 投资收益（万元）
	FairValueGain         string // 公允价值变动收益（万元）
	ExchangeGain          string // 汇兑收益（万元）
	OperatingExpenses     string // 营业支出（万元）
	TaxesAndSurcharges    string // 营业税金及附加（万元）
	BusinessExpenses      string // 业务及管理费（万元）
	Impairment            string // 资产减值损失（万元）
	OperatingProfit       string // 营业利润（万元）
	NonOperatingIncome    string // 营业外收入（万元）
	NonOperatingExpenses  string // 营业外支出（万元）
	TotalProfit           string // 利润总额（万元）
	Tax                   string // 所得税（万元）
	NetProfit             string // 净利润（万元）
	ParentProfit          string // 归属母公司净利润（万元）
	OperatingCosts        string // 营业总成本（万元）
	SellingExpenses       string // 销售费用（万元）
	FinancingExpenses     string // 财务费用（万元）
	ManagementExpenses    string // 管理费用（万元）
	NetFairValueGain      string // 公允价值变动净收益（万元）
	UnderwritingIncome    string // 证券承销业务净收入（万元）
	AssetManagementIncome string // 受托客户资产管理业务净收入（万元）
	EarnedPremiums        string // 已赚保费（万元）
	InsuranceRevenue      string // 保险业务收入（万元）
	Surrenders            string // 退保金（万元）
	Claims                string // 赔付支出（万元）
	PolicyDividends       string // 保单红利支出（万元）
}

func (r *F10Income) set(k, v string) {
	switch k {
	case "营业总收入":
		r.TotalRevenue = v
	case "利息净收入":
		r.NetInterest = v
	case "手续费及佣金净收入":
		r.NetFees = v
	case "投资收益":
		r.InvestmentIncome = v
	case "公允价值变动收益":
		r.FairValueGain = v
	case "汇兑收益":
		r.ExchangeGain = v
	case "营业支出":
		r.OperatingExpenses = v
	case "营业税金及附加":
		r.TaxesAndSurcharges = v
	case "业务及管理费":
		r.BusinessExpenses = v
	case "资产减值损失":
		r.Impairment = v
	case "营业利润":
		r.OperatingProfit = v
	case "营业外收入":
		r.NonOperatingIncome = v
	case "营业外支出":
		r.NonOperatingExpenses = v
	case "利润总额":
		r.TotalProfit = v
	case "所得税":
		r.Tax = v
	case "净利润":
		r.NetProfit = v
	case "归属母公司净利润":
		r.ParentProfit = v
	case "营业总成本":
		r.OperatingCosts = v
	case "销售费用":
		r.SellingExpenses = v
	case "财务费用":
		r.FinancingExpenses = v
	case "管理费用":
		r.ManagementExpenses = v
	case "公允价值变动净收益":
		r.NetFairValueGain = v
	case "证券承销业务净收入":
		r.UnderwritingIncome = v
	case "受托客户资产管理业务净收入":
		r.AssetManagementIncome = v
	case "已赚保费":
		r.EarnedPremiums = v
	case "保险业务收入":
		r.InsuranceRevenue = v
	case "退保金":
		r.Surrenders = v
	case "赔付支出":
		r.Claims = v
	case "保单红利支出":
		r.PolicyDividends = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10CashFlow struct {
	F10Period
	OperatingIn  string // 经营活动现金流入（万元）
	OperatingOut string // 经营活动现金流出（万元）
	OperatingNet string // 经营活动现金流量净额（万元）
	InvestingIn  string // 投资活动现金流入（万元）
	InvestingOut string // 投资活动现金流出（万元）
	InvestingNet string // 投资活动现金流量净额（万元）
	FinancingIn  string // 筹资活动现金流入（万元）
	FinancingOut string // 筹资活动现金流出（万元）
	FinancingNet string // 筹资活动现金流量净额（万元）
	FXEffect     string // 汇率变动对现金的影响（万元）
	NetIncrease  string // 现金及等价物净增加额（万元）
}

func (r *F10CashFlow) set(k, v string) {
	switch k {
	case "经营活动现金流入":
		r.OperatingIn = v
	case "经营活动现金流出":
		r.OperatingOut = v
	case "经营活动现金流量净额":
		r.OperatingNet = v
	case "投资活动现金流入":
		r.InvestingIn = v
	case "投资活动现金流出":
		r.InvestingOut = v
	case "投资活动现金流量净额":
		r.InvestingNet = v
	case "筹资活动现金流入":
		r.FinancingIn = v
	case "筹资活动现金流出":
		r.FinancingOut = v
	case "筹资活动现金流量净额":
		r.FinancingNet = v
	case "汇率变动对现金的影响":
		r.FXEffect = v
	case "现金及等价物净增加额":
		r.NetIncrease = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10InstitutionSummary struct {
	F10Period
	Count                string // 机构数量(家)
	CountChange          string // 机构数变化量(家)
	Shares               string // 持仓量(万股)
	Change               string // 持仓变化量(万股)
	MarketValue          string // 持仓市值(亿元)
	Ratio                string // 持仓占已流通A股比例(%)
	ChangeRatio          string // 持仓变化量占已流通A股比例(%)
	FundCount            string // 基金家数(家)
	FundShares           string // 基金持股(万股)
	FundRatio            string // 基金占流通A比(%)
	QFIICount            string // QFII家数(家)
	QFIIShares           string // QFII持股(万股)
	InsuranceCount       string // 保险家数(家)
	InsuranceShares      string // 保险持股(万股)
	BrokerCount          string // 券商家数(家)
	BrokerShares         string // 券商持股(万股)
	SocialSecurityCount  string // 社保家数(家)
	SocialSecurityShares string // 社保持股(万股)
	QFIIRatio            string // QFII占流通A比(%)
	InsuranceRatio       string // 保险占流通A比(%)
	BrokerRatio          string // 券商占流通A比(%)
	SocialSecurityRatio  string // 社保占流通A比(%)
}

func (r *F10InstitutionSummary) set(k, v string) {
	switch k {
	case "机构数量(家)":
		r.Count = v
	case "机构数变化量(家)":
		r.CountChange = v
	case "持仓量(万股)":
		r.Shares = v
	case "持仓变化量(万股)":
		r.Change = v
	case "持仓市值(亿元)":
		r.MarketValue = v
	case "持仓占已流通A股比例(%)":
		r.Ratio = v
	case "持仓变化量占已流通A股比例(%)":
		r.ChangeRatio = v
	case "基金家数(家)":
		r.FundCount = v
	case "基金持股(万股)":
		r.FundShares = v
	case "基金占流通A比(%)":
		r.FundRatio = v
	case "QFII家数(家)":
		r.QFIICount = v
	case "QFII持股(万股)":
		r.QFIIShares = v
	case "保险家数(家)":
		r.InsuranceCount = v
	case "保险持股(万股)":
		r.InsuranceShares = v
	case "券商家数(家)":
		r.BrokerCount = v
	case "券商持股(万股)":
		r.BrokerShares = v
	case "社保家数(家)":
		r.SocialSecurityCount = v
	case "社保持股(万股)":
		r.SocialSecurityShares = v
	case "QFII占流通A比(%)":
		r.QFIIRatio = v
	case "保险占流通A比(%)":
		r.InsuranceRatio = v
	case "券商占流通A比(%)":
		r.BrokerRatio = v
	case "社保占流通A比(%)":
		r.SocialSecurityRatio = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Northbound struct {
	F10Period
	Ratio       string // 持股比例%
	Shares      string // 持股数量(股)
	Change      string // 变动股数(股)
	ChangeRatio string // 较上期变化%
	Close       string // 收盘价(元)
}

func (r *F10Northbound) set(k, v string) {
	switch k {
	case "持股比例%":
		r.Ratio = v
	case "持股数量(股)":
		r.Shares = v
	case "变动股数(股)":
		r.Change = v
	case "较上期变化%":
		r.ChangeRatio = v
	case "收盘价(元)":
		r.Close = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Forecast struct {
	F10Period
	EPS             string // 每股收益(元)
	BPS             string // 每股净资产(元)
	ROE             string // 净资产收益率%
	ParentProfit    string // 归母净利润(百万元)
	Revenue         string // 营业收入(百万元)
	OperatingProfit string // 营业利润(百万元)
}

func (r *F10Forecast) set(k, v string) {
	switch k {
	case "每股收益(元)":
		r.EPS = v
	case "每股净资产(元)":
		r.BPS = v
	case "净资产收益率%":
		r.ROE = v
	case "归母净利润(百万元)":
		r.ParentProfit = v
	case "营业收入(百万元)":
		r.Revenue = v
	case "营业利润(百万元)":
		r.OperatingProfit = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Buyback struct {
	F10Period
	Status        string // 回购进度
	PlannedShares string // 回购预案:拟回购数量(股)
	PlannedRatio  string // 回购预案:占总股本比(%)
	MaxPrice      string // 回购预案:拟回购价格上限(元)
	MaxAmount     string // 回购预案:拟回购资金上限(元)
	Start         string // 回购预案:回购计划开始日
	End           string // 回购预案:回购计划期满日
	Shares        string // 回购实施:已回购数量(股)
	Completion    string // 回购实施:占拟回购数量比(%)
	Ratio         string // 回购实施:占总股本比(%)
	Amount        string // 回购实施:已回购金额(元)
	AmountRatio   string // 回购实施:占拟回购资金比(%)
	High          string // 回购实施:已回购成交最高价(元)
	Low           string // 回购实施:已回购成交最低价(元)
	Average       string // 回购实施:回购均价(元)
	PriceChange   string // 回购实施:较最新收盘价涨跌幅(%)
	Purpose       string // 回购实施:回购用途
}

func (r *F10Buyback) set(k, v string) {
	switch k {
	case "回购进度":
		r.Status = v
	case "回购预案:拟回购数量(股)":
		r.PlannedShares = v
	case "回购预案:占总股本比(%)":
		r.PlannedRatio = v
	case "回购预案:拟回购价格上限(元)":
		r.MaxPrice = v
	case "回购预案:拟回购资金上限(元)":
		r.MaxAmount = v
	case "回购预案:回购计划开始日":
		r.Start = v
	case "回购预案:回购计划期满日":
		r.End = v
	case "回购实施:已回购数量(股)":
		r.Shares = v
	case "回购实施:占拟回购数量比(%)":
		r.Completion = v
	case "回购实施:占总股本比(%)":
		r.Ratio = v
	case "回购实施:已回购金额(元)":
		r.Amount = v
	case "回购实施:占拟回购资金比(%)":
		r.AmountRatio = v
	case "回购实施:已回购成交最高价(元)":
		r.High = v
	case "回购实施:已回购成交最低价(元)":
		r.Low = v
	case "回购实施:回购均价(元)":
		r.Average = v
	case "回购实施:较最新收盘价涨跌幅(%)":
		r.PriceChange = v
	case "回购实施:回购用途":
		r.Purpose = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Broker struct {
	F10Period
	NetCapital          string // 净资本(亿元)
	Equity              string // 净资产(亿元)
	RiskReserves        string // 各项风险资本准备之和(亿元)
	CapitalToRisk       string // 净资本/各项风险资本准备%
	CapitalToEquity     string // 净资本/净资产%
	CapitalToDebt       string // 净资本/负债%
	EquityExposure      string // 自营权益类证券及衍生品/净资本%
	FixedIncomeExposure string // 自营固定收益类证券/净资本%
}

func (r *F10Broker) set(k, v string) {
	switch k {
	case "净资本(亿元)":
		r.NetCapital = v
	case "净资产(亿元)":
		r.Equity = v
	case "各项风险资本准备之和(亿元)":
		r.RiskReserves = v
	case "净资本/各项风险资本准备%":
		r.CapitalToRisk = v
	case "净资本/净资产%":
		r.CapitalToEquity = v
	case "净资本/负债%":
		r.CapitalToDebt = v
	case "自营权益类证券及衍生品/净资本%":
		r.EquityExposure = v
	case "自营固定收益类证券/净资本%":
		r.FixedIncomeExposure = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}

type F10Insurance struct {
	F10Period
	EmbeddedValue         string // 内含价值(元)
	AdjustedEquity        string // 经调整后净资产价值(元)
	InForceBeforeCost     string // 有效业务价值_扣除成本前(元)
	InForceAfterCost      string // 有效业务价值_扣除成本后(元)
	NewBusinessBeforeCost string // 一年新业务价值_扣除成本前(元)
	NewBusinessAfterCost  string // 一年新业务价值_扣除成本后(元)
	CoreCapital           string // 核心资本(元)
	ActualCapital         string // 实际资本(元)
	RequiredCapital       string // 最低资本(元)
	CoreSolvency          string // 核心偿付能力充足率%
	Solvency              string // 综合偿付能力充足率%
	LifeMarketShare       string // 寿险市场占有率%
	LifeRevenue           string // 寿险收入(元)
	SurrenderRate         string // 寿险退保率%
	PropertyMarketShare   string // 产险市场占有率%
	PropertyRevenue       string // 产险收入(元)
	CombinedRatio         string // 产险综合成本率%
	ClaimsRatio           string // 产险综合赔付率%
	NetYield              string // 产险业务净投资收益率%
	TotalYield            string // 产险业务总投资收益率%
}

func (r *F10Insurance) set(k, v string) {
	switch k {
	case "内含价值(元)":
		r.EmbeddedValue = v
	case "经调整后净资产价值(元)":
		r.AdjustedEquity = v
	case "有效业务价值_扣除成本前(元)":
		r.InForceBeforeCost = v
	case "有效业务价值_扣除成本后(元)":
		r.InForceAfterCost = v
	case "一年新业务价值_扣除成本前(元)":
		r.NewBusinessBeforeCost = v
	case "一年新业务价值_扣除成本后(元)":
		r.NewBusinessAfterCost = v
	case "核心资本(元)":
		r.CoreCapital = v
	case "实际资本(元)":
		r.ActualCapital = v
	case "最低资本(元)":
		r.RequiredCapital = v
	case "核心偿付能力充足率%":
		r.CoreSolvency = v
	case "综合偿付能力充足率%":
		r.Solvency = v
	case "寿险市场占有率%":
		r.LifeMarketShare = v
	case "寿险收入(元)":
		r.LifeRevenue = v
	case "寿险退保率%":
		r.SurrenderRate = v
	case "产险市场占有率%":
		r.PropertyMarketShare = v
	case "产险收入(元)":
		r.PropertyRevenue = v
	case "产险综合成本率%":
		r.CombinedRatio = v
	case "产险综合赔付率%":
		r.ClaimsRatio = v
	case "产险业务净投资收益率%":
		r.NetYield = v
	case "产险业务总投资收益率%":
		r.TotalYield = v
	default:
		r.Other = append(r.Other, F10Field{k, v})
	}
}
