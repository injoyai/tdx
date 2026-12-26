package protocol

import "testing"

// 从通达信 F10 正文中节选表格，保留原有表头、单位、折行和同名指标。
func TestF10FinancialRatios(t *testing.T) {
	f := testF10(t, F10CategoryFinance, `【2.偿债能力指标】
┌─┬─┐
│偿债能力指标│2026-09-30│
├─┼─┤
│流动比率│7.19│
│速动比率│5.55│
│资产负债比率(%)│11.90│
└─┴─┘
【3.营运能力指标】
┌─┬─┐
│营运能力指标│2026-09-30│
├─┼─┤
│流动资产周转率│0.51│
│固定资产周转率│6.02│
│总资产周转率│0.43│
└─┴─┘
【4.盈利能力指标】
┌─┬─┐
│盈利能力指标(%)│2026-09-30│
├─┼─┤
│净资产收益率│23.77│
│销售毛利率│89.58│
│销售净利率│50.94│
└─┴─┘
【5.成长能力指标】
┌─┬─┐
│成长能力指标(%)│2026-09-30│
├─┼─┤
│营业收入增长率│1.82│
│营业利润增长率│-0.57│
│净利润增长率│-0.25│
└─┴─┘`).Finance
	if r := f.Solvency; len(r) != 1 || r[0].CurrentRatio != "7.19" || r[0].QuickRatio != "5.55" || r[0].DebtRatio != "11.90" {
		t.Errorf("偿债能力 %+v", r)
	}
	if r := f.Efficiency; len(r) != 1 || r[0].CurrentAssetTurnover != "0.51" || r[0].FixedAssetTurnover != "6.02" || r[0].AssetTurnover != "0.43" {
		t.Errorf("营运能力 %+v", r)
	}
	if r := f.Profitability; len(r) != 1 || r[0].Group != "盈利能力指标(%)" || r[0].ROE != "23.77" || r[0].GrossMargin != "89.58" || r[0].NetMargin != "50.94" {
		t.Errorf("盈利能力 %+v", r)
	}
	if r := f.Growth; len(r) != 1 || r[0].Revenue != "1.82" || r[0].OperatingProfit != "-0.57" || r[0].NetProfit != "-0.25" {
		t.Errorf("成长能力 %+v", r)
	}
}

func TestF10FinancialStatements(t *testing.T) {
	f := testF10(t, F10CategoryFinance, `【7.资产负债表摘要】
┌─┬─┬─┐
│资产负债指标(万元)│2026-09-30│2025-12-31│
├─┼─┼─┤
│资产总计│31830489.19│30383484.40│
│负债合计│3788327.49│4987559.01│
│股东权益合计│28042161.70│25395925.39│
└─┴─┴─┘
【8.利润表摘要】
┌─┬─┐
│利润表指标(万元)│2026-09-30│
├─┼─┤
│营业总收入│13328365.25│
│净利润│6671714.32│
│归属母公司净利润│6446742.60│
└─┴─┘
【9.现金流量表摘要】
┌─┬─┐
│现金流量指标(万元)│2026-09-30│
├─┼─┤
│经营活动现金流量净额│8405897.98│
│投资活动现金流量净额│2582515.68│
│筹资活动现金流入│---│
│筹资活动现金流量净额│-4031615.95│
│汇率变动对现金的影响│-248.26│
│现金及等价物净增加额│6956549.46│
└─┴─┘`).Finance
	if r := f.BalanceSheet; len(r) != 2 || r[0].Group != "资产负债指标(万元)" ||
		r[0].Period != "2026-09-30" || r[0].Assets != "31830489.19" || r[0].Liabilities != "3788327.49" || r[0].Equity != "28042161.70" ||
		r[1].Period != "2025-12-31" || r[1].Assets != "30383484.40" || r[1].Liabilities != "4987559.01" || r[1].Equity != "25395925.39" {
		t.Errorf("资产负债表 %+v", r)
	}
	if r := f.Income; len(r) != 1 || r[0].TotalRevenue != "13328365.25" || r[0].NetProfit != "6671714.32" || r[0].ParentProfit != "6446742.60" {
		t.Errorf("利润表 %+v", r)
	}
	if r := f.CashFlow; len(r) != 1 || r[0].Group != "现金流量指标(万元)" || r[0].OperatingNet != "8405897.98" ||
		r[0].InvestingNet != "2582515.68" || r[0].FinancingIn != "" || r[0].FinancingNet != "-4031615.95" ||
		r[0].FXEffect != "-248.26" || r[0].NetIncrease != "6956549.46" || len(r[0].Other) != 0 {
		t.Errorf("现金流量表 %+v", r)
	}
}

func TestF10FinancialIndustries(t *testing.T) {
	f := testF10(t, F10CategoryFinance, `【6.银行专项指标】
┌─┬─┐
│财务指标│2026-09-30│
├─┼─┤
│不良贷款(元)│359.52亿│
│不良贷款率%│1.05│
│非利息收入占营业收入│35.25│
│比%││
└─┴─┘
【7.贷款五级分类】
┌─┬─┐
│财务指标│2026-09-30│
├─┼─┤
│正常类(元)│33246.18亿│
│关注类(元)│709.10亿│
│次级类(元)│152.22亿│
│可疑类(元)│142.58亿│
│损失类(元)│64.72亿│
│贷款合计(元)│34314.80亿│
└─┴─┘`).Finance
	if r := f.Bank; len(r) != 1 || r[0].NonPerformingLoans != "359.52亿" || r[0].NPLRatio != "1.05" || r[0].NonInterestRatio != "35.25" {
		t.Errorf("银行专项指标 %+v", r)
	}
	if r := f.Loans; len(r) != 1 || r[0].Normal != "33246.18亿" || r[0].Watch != "709.10亿" || r[0].Substandard != "152.22亿" ||
		r[0].Doubtful != "142.58亿" || r[0].Loss != "64.72亿" || r[0].Total != "34314.80亿" {
		t.Errorf("贷款五级分类 %+v", r)
	}

	broker := testF10(t, F10CategoryFinance, `【6.券商专项指标】
┌─┬─┐
│财务指标│2026-06-30│
├─┼─┤
│净资本(亿元)│1810.39│
│各项风险资本准备之和│803.50│
│(亿元)││
│净资本/各项风险资本│225.31│
│准备%││
└─┴─┘`).Finance.Broker
	if len(broker) != 1 || broker[0].NetCapital != "1810.39" || broker[0].RiskReserves != "803.50" || broker[0].CapitalToRisk != "225.31" {
		t.Errorf("券商专项指标 %+v", broker)
	}

	insurance := testF10(t, F10CategoryFinance, `【6.保险专项指标】
┌─┬─┐
│财务指标│2026-06-30│
├─┼─┤
│有效业务价值_扣除成│5604.29亿│
│本前(元)││
│有效业务价值_扣除成│4004.99亿│
│本后(元)││
│核心偿付能力充足率%│165.60│
│综合偿付能力充足率%│198.10│
└─┴─┘`).Finance.Insurance
	if len(insurance) != 1 || insurance[0].InForceBeforeCost != "5604.29亿" || insurance[0].InForceAfterCost != "4004.99亿" ||
		insurance[0].CoreSolvency != "165.60" || insurance[0].Solvency != "198.10" {
		t.Errorf("保险专项指标 %+v", insurance)
	}
}

func TestF10LatestAndForecasts(t *testing.T) {
	latest := testF10(t, F10CategoryLatest, `【1.最新提示】
【最新财报】
┌─┬─┐
│最新主要指标│2026-09-30│
├─┼─┤
│营业收入(万元)│13097074.36│
│利润总额(万元)│8901766.20│
│归属母公司净利润(│6446742.60│
│万)││
└─┴─┘`).Latest.Metrics
	if len(latest) != 1 || latest[0].Period != "2026-09-30" || latest[0].Revenue != "13097074.36" ||
		latest[0].Profit != "8901766.20" || latest[0].ParentProfit != "6446742.60" {
		t.Errorf("最新财报 %+v", latest)
	}

	rows := testF10(t, F10CategoryResearch, `【2.盈利预测统计】(近6个月)
┌─┬─┬─┐
│财务指标│2025年│2026年预测│
├─┼─┼─┤
│每股收益(元)│65.74│67.17│
│归母净利润(百万元)│82320.07│83981.93│
│营业收入(百万元)│168838.10│176795.96│
└─┴─┴─┘`).Research.Forecasts
	if len(rows) != 2 || rows[0].Period != "2025年" || rows[0].EPS != "65.74" || rows[0].ParentProfit != "82320.07" || rows[0].Revenue != "168838.10" ||
		rows[1].Period != "2026年预测" || rows[1].EPS != "67.17" || rows[1].ParentProfit != "83981.93" || rows[1].Revenue != "176795.96" {
		t.Errorf("盈利预测 %+v", rows)
	}
}

func TestF10InstitutionPeriods(t *testing.T) {
	f := testF10(t, F10CategoryInstitutions, `【1.机构持股汇总】
【按全部机构汇总】
┌─┬─┐
│指标/日期│2026-09-30│
├─┼─┤
│机构数量(家)│1154│
│机构数变化量(家)│-552│
└─┴─┘
【按机构类型汇总】
┌─┬─┐
│指标/日期│2026-09-30│
├─┼─┤
│基金持股(万股)│4408.60│
│占流通A比(%)│3.53│
├─┼─┤
│保险持股(万股)│512.87│
│占流通A比(%)│0.41│
└─┴─┘
【3.北向资金】
┌─┬─┐
│指标/日期│2026-09-30│
├─┼─┤
│持股比例%│4.42│
│持股数量(股)│5526.37万│
│变动股数(股)│155.20万│
│较上期变化%│2.89│
│收盘价(元)│1258.620│
└─┴─┘`).Institutions
	if r := f.Summary; len(r) != 2 || r[0].Period != r[1].Period ||
		r[0].Group != "按全部机构汇总" || r[0].Count != "1154" || r[0].CountChange != "-552" ||
		r[1].Group != "按机构类型汇总" || r[1].FundShares != "4408.60" || r[1].FundRatio != "3.53" ||
		r[1].InsuranceShares != "512.87" || r[1].InsuranceRatio != "0.41" {
		t.Errorf("机构持股汇总 %+v", r)
	}
	if r := f.Northbound; len(r) != 1 || r[0].Ratio != "4.42" || r[0].Shares != "5526.37万" ||
		r[0].Change != "155.20万" || r[0].ChangeRatio != "2.89" || r[0].Close != "1258.620" {
		t.Errorf("北向资金 %+v", r)
	}
}

func TestF10BuybackPeriods(t *testing.T) {
	rows := testF10(t, F10CategoryCapital, `【4.股票回购】
┌─┬─┐
│最新公告日│2026-05-28│
├─┼─┤
│回购进度│回购完成│
│回购预案:││
│拟回购数量(股)│160.97万│
│占总股本比(%)│0.13│
│回购实施:││
│已回购数量(股)│218.86万│
│占总股本比(%)│0.17│
│回购用途│减少公司注册│
││资本│
└─┴─┘`).Capital.Buybacks
	if len(rows) != 1 || rows[0].Period != "2026-05-28" || rows[0].Status != "回购完成" ||
		rows[0].PlannedShares != "160.97万" || rows[0].PlannedRatio != "0.13" ||
		rows[0].Shares != "218.86万" || rows[0].Ratio != "0.17" || rows[0].Purpose != "减少公司注册资本" {
		t.Fatalf("股票回购 %+v", rows)
	}
}
