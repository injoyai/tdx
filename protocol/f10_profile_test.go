package protocol

import (
	"strings"
	"testing"
)

func decodeProfile(text string) (*F10Profile, error) {
	f, err := decodeTestF10(F10CategoryProfile, text)
	if err != nil {
		return nil, err
	}
	return f.Profile, nil
}

func TestCompanyProfile(t *testing.T) {
	text := `★本栏包括【1.基本资料】【2.发行和交易】
【1.基本资料】
┌───────┬────────────────────┐
│公司名称      │示例股份有限公司        │
├───────┼────────┬─────┬─────┤
│证券简称      │示例股份│证券代码  │000001    │
│曾用简称      │  ---   │上市日期  │2001-01-02│
│主营业务      │技术    │经营范围  │技术      │
│              │服务    │          │转让      │
│公司简介      │公司从事                │
│              │技术服务。              │
└───────┴────────────────────┘
【2.发行和交易】
│上市日期│2001-01-02│发行价格(元)│10.50│
│发行量(万股)│120.00│发行费用(万)│0.00│
【3.员工效益】 截止日期:2025-12-31
│指标/日期│2025年│2024年│
`
	got, err := decodeProfile(strings.ReplaceAll(text, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.CompanyName != "示例股份有限公司" || got.Name != "示例股份" || got.Code != "000001" ||
		got.ListingDate != "2001-01-02" || got.FormerName != "" || got.MainBusiness != "技术服务" ||
		got.BusinessScope != "技术转让" || got.Introduction != "公司从事技术服务。" ||
		got.IssuePrice == nil || *got.IssuePrice != 10.5 || got.IssueShares == nil || *got.IssueShares != 1200000 ||
		got.IssueExpenses == nil || *got.IssueExpenses != 0 || got.NetProceeds != nil {
		t.Fatalf("%+v", got)
	}
	if len(got.Other) != 0 {
		t.Fatalf("unmapped fields: %+v", got.Other)
	}
}

func TestCompanyProfileListingOnly(t *testing.T) {
	got, err := decodeProfile("【2.发行上市】\n｜发行量(股)｜120｜\n|主承销商|示例证券|\n|保荐人|  |")
	if err != nil || got.CompanyName != "" || len(got.Other) != 0 {
		t.Fatal(got, err)
	}
	if got.IssueShares == nil || *got.IssueShares != 120 || got.LeadUnderwriter != "示例证券" || got.Sponsor != "" {
		t.Fatalf("%+v", got)
	}
}

func TestCompanyProfileUnits(t *testing.T) {
	got, err := decodeProfile(`【发行和交易】
│上市日期│2020-06-01│每股面值│0.004000美元│
│募集资金净额(万)│37392.79│发行总市值(万)│39600.00│
│网上定价中签率%│3.28│网下配售中签率%│---│
│做市商(2家)│甲证券、│
│           │乙证券│
│其他资料│保留原文│`)
	if err != nil {
		t.Fatal(err)
	}
	if got.ListingDate != "2020-06-01" || got.ParValue != "0.004000美元" ||
		got.NetProceeds == nil || *got.NetProceeds != 373927900 || got.IssueMarketCap == nil || *got.IssueMarketCap != 396000000 ||
		got.OnlineWinRate == nil || *got.OnlineWinRate != 3.28 || got.OfflineWinRate != nil ||
		got.MarketMakerCount == nil || *got.MarketMakerCount != 2 || got.MarketMakers != "甲证券、乙证券" ||
		len(got.Other) != 1 || got.Other[0] != (F10Field{"其他资料", "保留原文"}) {
		t.Fatalf("%+v", got)
	}
}

func TestCompanyProfileInvalid(t *testing.T) {
	for _, text := range []string{
		"", "【1.财务分析】\n│指标│金额│", "【1.基本资料】【2.发行和交易】\n│代码│000001│",
		"【1.基本资料】\n│证券代码│0000",
		"【1.基本资料】\n┌──┬──┐\n│公司简介│部分│",
		"【1.基本资料】\n│公司名称│甲│\n│公司名称│乙│",
		"【基本资料】\n│上市日期│2020-01-02│\n【发行和交易】\n│上市日期│2021-01-02│",
		"【发行和交易】\n│发行价格(元)│NaN│",
		"【发行和交易】\n│发行费用(万)│未知│",
		"【发行和交易】\n│发行量(股)│120│发行量(万股)│120│",
	} {
		if got, err := decodeProfile(text); err == nil || got != nil {
			t.Errorf("decodeProfile(%q) = %v, %v", text, got, err)
		}
	}
}
