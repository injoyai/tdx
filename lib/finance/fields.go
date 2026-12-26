package finance

import "math"

// Financials 由报告中的 FN 字段直接读取。金额为元，每股指标为元/股，
// 百分比以百分点表示。原文件可能以零表示空值，列是否存在请用 Report.FN 判断。
type Financials struct {
	EPS                         float64 // FN1 基本每股收益
	AdjustedEPS                 float64 // FN2 扣非每股收益
	RetainedEarningsPerShare    float64 // FN3 每股未分配利润
	BPS                         float64 // FN4 每股净资产
	CapitalReservePerShare      float64 // FN5 每股资本公积
	ROE                         float64 // FN6 净资产收益率（%）
	CashFlowPerShare            float64 // FN7 每股经营现金流量
	MonetaryFunds               float64 // FN8 货币资金
	AccountsReceivable          float64 // FN11 应收账款
	Prepayments                 float64 // FN12 预付款项
	Inventory                   float64 // FN17 存货
	NonCurrentAssetsDue         float64 // FN19 一年内到期的非流动资产
	OtherCurrentAssets          float64 // FN20 其他流动资产
	CurrentAssets               float64 // FN21 流动资产合计
	LongTermEquityInvestments   float64 // FN25 长期股权投资
	InvestmentProperty          float64 // FN26 投资性房地产
	FixedAssets                 float64 // FN27 固定资产
	ConstructionInProgress      float64 // FN28 在建工程
	IntangibleAssets            float64 // FN33 无形资产
	DevelopmentCosts            float64 // FN34 开发支出
	Goodwill                    float64 // FN35 商誉
	LongTermPrepaidExpenses     float64 // FN36 长期待摊费用
	DeferredTaxAssets           float64 // FN37 递延所得税资产
	OtherNonCurrentAssets       float64 // FN38 其他非流动资产
	NonCurrentAssets            float64 // FN39 非流动资产合计
	TotalAssets                 float64 // FN40 总资产
	AccountsPayable             float64 // FN44 应付账款
	PayrollPayable              float64 // FN46 应付职工薪酬
	TaxesPayable                float64 // FN47 应交税费
	NonCurrentLiabilitiesDue    float64 // FN52 一年内到期的非流动负债
	OtherCurrentLiabilities     float64 // FN53 其他流动负债
	CurrentLiabilities          float64 // FN54 流动负债合计
	DeferredTaxLiabilities      float64 // FN60 递延所得税负债
	NonCurrentLiabilities       float64 // FN62 非流动负债合计
	TotalLiabilities            float64 // FN63 总负债
	PaidInCapital               float64 // FN64 实收资本或股本（元）
	CapitalReserve              float64 // FN65 资本公积
	SurplusReserve              float64 // FN66 盈余公积
	RetainedEarnings            float64 // FN68 未分配利润
	MinorityEquity              float64 // FN69 少数股东权益
	TotalEquity                 float64 // FN72 所有者权益合计
	LiabilitiesAndEquity        float64 // FN73 负债及所有者权益合计
	Revenue                     float64 // FN74 营业收入
	OperatingCost               float64 // FN75 营业成本
	TaxesAndSurcharges          float64 // FN76 税金及附加
	SellingExpenses             float64 // FN77 销售费用
	AdministrativeExpenses      float64 // FN78 管理费用
	FinanceExpenses             float64 // FN80 财务费用
	FairValueGain               float64 // FN82 公允价值变动收益
	InvestmentIncome            float64 // FN83 投资收益
	AssociateIncome             float64 // FN84 对联营及合营企业的投资收益
	OperatingProfit             float64 // FN86 营业利润
	NonOperatingIncome          float64 // FN88 营业外收入
	NonOperatingExpenses        float64 // FN89 营业外支出
	TotalProfit                 float64 // FN92 利润总额
	IncomeTax                   float64 // FN93 所得税费用
	NetProfit                   float64 // FN95 合并净利润
	ParentNetProfit             float64 // FN96 归母净利润
	MinorityProfit              float64 // FN97 少数股东损益
	SalesReceipts               float64 // FN98 销售商品及提供劳务收到的现金
	OtherOperatingReceipts      float64 // FN100 其他经营活动现金流入
	OperatingInflows            float64 // FN101 经营活动现金流入
	Purchases                   float64 // FN102 购买商品及接受劳务支付的现金
	StaffPayments               float64 // FN103 支付给职工及为职工支付的现金
	TaxPayments                 float64 // FN104 支付的各项税费
	OtherOperatingPayments      float64 // FN105 其他经营活动现金流出
	OperatingOutflows           float64 // FN106 经营活动现金流出
	OperatingCashFlow           float64 // FN107 经营活动现金流量净额
	InvestmentRecoveries        float64 // FN108 收回投资收到的现金
	InvestmentIncomeReceipts    float64 // FN109 取得投资收益收到的现金
	AssetDisposalReceipts       float64 // FN110 处置长期资产收回的现金净额
	OtherInvestingReceipts      float64 // FN112 其他投资活动现金流入
	InvestingInflows            float64 // FN113 投资活动现金流入
	CapitalExpenditures         float64 // FN114 购建长期资产支付的现金
	InvestmentPayments          float64 // FN115 投资支付的现金
	OtherInvestingPayments      float64 // FN117 其他投资活动现金流出
	InvestingOutflows           float64 // FN118 投资活动现金流出
	InvestingCashFlow           float64 // FN119 投资活动现金流量净额
	DividendAndInterestPayments float64 // FN125 分配股利、利润或偿付利息支付的现金
	OtherFinancingPayments      float64 // FN126 其他筹资活动现金流出
	FinancingOutflows           float64 // FN127 筹资活动现金流出
	FinancingCashFlow           float64 // FN128 筹资活动现金流量净额
	ExchangeRateEffect          float64 // FN129 汇率变动对现金的影响
	NetCashChange               float64 // FN131 现金及现金等价物净增加额
	BeginningCash               float64 // FN132 期初现金及现金等价物
	EndingCash                  float64 // FN133 期末现金及现金等价物
	CurrentRatio                float64 // FN159 流动比率（倍）
	QuickRatio                  float64 // FN160 速动比率（倍）
	TotalRevenueGrowth          float64 // FN183 营业总收入增长率（%）
	ParentNetProfitGrowth       float64 // FN184 归母净利润增长率（%）
	AdjustedProfitGrowth        float64 // FN191 扣非净利润同比（%）
	NetMargin                   float64 // FN199 销售净利率（%）
	ROA                         float64 // FN200 总资产净利率（%）
	GrossMargin                 float64 // FN202 销售毛利率（%）
	AdjustedProfit              float64 // FN206 扣非净利润
	DebtRatio                   float64 // FN210 资产负债率（%）
	OperatingCashFlowPerShare   float64 // FN219 每股经营性现金流
	TotalShares                 float64 // FN238 总股本（股）
	Shareholders                float64 // FN242 股东户数（户）
	ParentEquity                float64 // FN271 归母净资产
	WeightedROE                 float64 // FN281 加权净资产收益率（%）
	ResearchExpenses            float64 // FN304 研发费用
	InterestExpenses            float64 // FN305 财务费用中的利息费用
	InterestIncome              float64 // FN306 财务费用中的利息收入
	ParentProfitTTM             float64 // FN308 近一年归母净利润（元）
}

// 通达信 FN 表中以万为单位的列。FN284 为万股，其余为万元。
// 补充报表的 FN501 是每股收益，不能随之后的金额列一起放大。
func reportValue(n int, v float64) float64 {
	switch n {
	case 284:
		return math.Round(v * 1e4)
	case 283, 308, 309, 310, 312, 316, 317, 318, 319, 323, 324, 328,
		338, 339, 340, 341, 352, 353, 356, 357, 358, 359:
		return v * 1e4
	}
	if (401 <= n && n <= 458) || (502 <= n && n <= 526) || (561 <= n && n <= 584) {
		return v * 1e4
	}
	return v
}

func financials(values []float64) Financials {
	// 列数取自每个文件的记录宽度，短表只填实际存在的列。
	fn := func(n int) float64 {
		if n > len(values) {
			return 0
		}
		return values[n-1]
	}
	return Financials{
		EPS:                         fn(1),
		AdjustedEPS:                 fn(2),
		RetainedEarningsPerShare:    fn(3),
		BPS:                         fn(4),
		CapitalReservePerShare:      fn(5),
		ROE:                         fn(6),
		CashFlowPerShare:            fn(7),
		MonetaryFunds:               fn(8),
		AccountsReceivable:          fn(11),
		Prepayments:                 fn(12),
		Inventory:                   fn(17),
		NonCurrentAssetsDue:         fn(19),
		OtherCurrentAssets:          fn(20),
		CurrentAssets:               fn(21),
		LongTermEquityInvestments:   fn(25),
		InvestmentProperty:          fn(26),
		FixedAssets:                 fn(27),
		ConstructionInProgress:      fn(28),
		IntangibleAssets:            fn(33),
		DevelopmentCosts:            fn(34),
		Goodwill:                    fn(35),
		LongTermPrepaidExpenses:     fn(36),
		DeferredTaxAssets:           fn(37),
		OtherNonCurrentAssets:       fn(38),
		NonCurrentAssets:            fn(39),
		TotalAssets:                 fn(40),
		AccountsPayable:             fn(44),
		PayrollPayable:              fn(46),
		TaxesPayable:                fn(47),
		NonCurrentLiabilitiesDue:    fn(52),
		OtherCurrentLiabilities:     fn(53),
		CurrentLiabilities:          fn(54),
		DeferredTaxLiabilities:      fn(60),
		NonCurrentLiabilities:       fn(62),
		TotalLiabilities:            fn(63),
		PaidInCapital:               fn(64),
		CapitalReserve:              fn(65),
		SurplusReserve:              fn(66),
		RetainedEarnings:            fn(68),
		MinorityEquity:              fn(69),
		TotalEquity:                 fn(72),
		LiabilitiesAndEquity:        fn(73),
		Revenue:                     fn(74),
		OperatingCost:               fn(75),
		TaxesAndSurcharges:          fn(76),
		SellingExpenses:             fn(77),
		AdministrativeExpenses:      fn(78),
		FinanceExpenses:             fn(80),
		FairValueGain:               fn(82),
		InvestmentIncome:            fn(83),
		AssociateIncome:             fn(84),
		OperatingProfit:             fn(86),
		NonOperatingIncome:          fn(88),
		NonOperatingExpenses:        fn(89),
		TotalProfit:                 fn(92),
		IncomeTax:                   fn(93),
		NetProfit:                   fn(95),
		ParentNetProfit:             fn(96),
		MinorityProfit:              fn(97),
		SalesReceipts:               fn(98),
		OtherOperatingReceipts:      fn(100),
		OperatingInflows:            fn(101),
		Purchases:                   fn(102),
		StaffPayments:               fn(103),
		TaxPayments:                 fn(104),
		OtherOperatingPayments:      fn(105),
		OperatingOutflows:           fn(106),
		OperatingCashFlow:           fn(107),
		InvestmentRecoveries:        fn(108),
		InvestmentIncomeReceipts:    fn(109),
		AssetDisposalReceipts:       fn(110),
		OtherInvestingReceipts:      fn(112),
		InvestingInflows:            fn(113),
		CapitalExpenditures:         fn(114),
		InvestmentPayments:          fn(115),
		OtherInvestingPayments:      fn(117),
		InvestingOutflows:           fn(118),
		InvestingCashFlow:           fn(119),
		DividendAndInterestPayments: fn(125),
		OtherFinancingPayments:      fn(126),
		FinancingOutflows:           fn(127),
		FinancingCashFlow:           fn(128),
		ExchangeRateEffect:          fn(129),
		NetCashChange:               fn(131),
		BeginningCash:               fn(132),
		EndingCash:                  fn(133),
		CurrentRatio:                fn(159),
		QuickRatio:                  fn(160),
		TotalRevenueGrowth:          fn(183),
		ParentNetProfitGrowth:       fn(184),
		AdjustedProfitGrowth:        fn(191),
		NetMargin:                   fn(199),
		ROA:                         fn(200),
		GrossMargin:                 fn(202),
		AdjustedProfit:              fn(206),
		DebtRatio:                   fn(210),
		OperatingCashFlowPerShare:   fn(219),
		TotalShares:                 fn(238),
		Shareholders:                fn(242),
		ParentEquity:                fn(271),
		WeightedROE:                 fn(281),
		ResearchExpenses:            fn(304),
		InterestExpenses:            fn(305),
		InterestIncome:              fn(306),
		ParentProfitTTM:             fn(308),
	}
}

// 编号来自通达信 get_gpjy_value 的 GP 字段表，不能与 BK、SC 共用。
var gpNames = [...]string{
	1:  "股东户数",
	2:  "龙虎榜买卖合计",
	3:  "融资余额与融券余量",
	4:  "大宗交易",
	5:  "增减持成交",
	6:  "陆股通持股",
	7:  "陆股通净买入",
	8:  "卖方机构",
	9:  "买方机构",
	10: "机构调研",
	11: "融资买入与偿还",
	12: "融券卖出与偿还",
	13: "融资净买入与融券净卖出",
	14: "涨停成交与开板次数",
	15: "涨跌停状态与封单",
	16: "总市值",
	17: "龙虎榜营业部买卖",
	18: "龙虎榜沪深股通买卖",
	19: "股权质押股数",
	20: "股权质押比例",
	21: "股息率",
	22: "封成比与封流比",
	23: "拟增减持数量",
	24: "首次涨停时间与最大封单额",
	25: "开盘与盘后成交量",
	26: "拟增减持金额",
	27: "人气排名",
	28: "股票回购",
	29: "复牌与更名",
	30: "分红送转",
	31: "转融券期初与期末余量",
	32: "转融券融出数量及市值",
	33: "跌停成交与开板次数",
	34: "首次跌停时间与最大封单额",
	35: "增减持数量",
	36: "竞价涨停买入",
	37: "龙虎榜连续交易天数",
	38: "近一年涨停与溢价次数",
	39: "首板封板率与次日红盘率",
	40: "连板率与最后涨停时间",
	41: "配股登记",
	42: "专业机构买卖净额",
	43: "配股实施",
	44: "股票评分",
	45: "评级系数",
	46: "拟询价转让",
	47: "ETF申购净流入",
	48: "资金得分",
	49: "分红登记与除权除息",
	50: "开盘与盘后成交额",
	51: "ETF净值",
	52: "基金份额与规模",
}
