package protocol

import (
	"encoding/binary"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func f10Response(data []byte) []byte {
	b := make([]byte, 12+len(data))
	copy(b[2:8], "000001")
	binary.LittleEndian.PutUint16(b[10:12], uint16(len(data)))
	copy(b[12:], data)
	return b
}

func decodeTestF10(category F10CategoryName, text string) (*F10, error) {
	data, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(text))
	if err != nil {
		return nil, err
	}
	return MF10.Decode(f10Response(data), &F10Cache{
		Instrument: Instrument{Exchange: ExchangeSZ, Code: "000001"},
		Category:   F10Entry{Name: string(category), Length: uint32(len(data))},
	})
}

func testF10(t *testing.T, category F10CategoryName, text string) *F10 {
	t.Helper()
	f, err := decodeTestF10(category, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Other) != 0 {
		t.Fatal(f.Other)
	}
	return f
}

func TestF10DecodeSegments(t *testing.T) {
	data, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("【基本资料】\n│公司名称│示例公司│"))
	if err != nil {
		t.Fatal(err)
	}
	cache := &F10Cache{
		Instrument: Instrument{Exchange: ExchangeSZ, Code: "000001"},
		Category:   F10Entry{Name: "公司概况", Filename: "info.txt", Start: 7, Length: uint32(len(data))},
	}
	// 故意在首个汉字中间断开，并复用首帧的接收缓冲区。
	first := f10Response(data[:1])
	if got, err := MF10.Decode(first, cache); err != nil || got != nil {
		t.Fatal(got, err)
	}
	clear(first)
	frame, err := cache.Frame()
	if err != nil || Uint32(frame.Data[90:94]) != 8 || Uint32(frame.Data[94:98]) != uint32(len(data)-1) {
		t.Fatal(frame, err)
	}
	got, err := MF10.Decode(f10Response(data[1:]), cache)
	if err != nil || got == nil || got.Profile == nil || got.Profile.CompanyName != "示例公司" || got.News != nil {
		t.Fatal(got, err)
	}
	news := []byte("2026-12-25 12:30")
	cache.Category = F10Entry{Name: "公司报道", Start: 200, Length: uint32(len(news))}
	frame, err = cache.Frame()
	if err != nil || Uint32(frame.Data[90:94]) != 200 {
		t.Fatal(frame, err)
	}
	all, err := MF10.Decode(f10Response(news), cache)
	if err != nil || all != got || all.Profile.CompanyName != "示例公司" || all.News == nil || len(all.Categories) != 2 {
		t.Fatal(all, err)
	}
	bad := []byte("invalid profile")
	cache.Category = F10Entry{Name: "公司概况", Length: uint32(len(bad))}
	if f, err := MF10.Decode(f10Response(bad), cache); err == nil || f != nil || all.Profile.CompanyName != "示例公司" || len(all.Categories) != 2 {
		t.Fatal(f, err, all)
	}
}

func TestF10Periods(t *testing.T) {
	f := testF10(t, "财务分析", `财务分析☆ ◇000001 示例银行 更新日期：2026-12-26◇ 通达信沪深京F10
★本栏包括【1.主要财务指标】【6.银行专项指标】
          【7.贷款五级分类】
【1.主要财务指标】
┌─┬─┬─┐
│财务指标│2026-09-30│2025-12-31│
├─┼─┼─┤
│基本每股收益(元)│0.00│---│
│归母净利(未调整:万)│-125.60│100│
│其他指标│7│8│
└─┴─┴─┘
【6.银行专项指标】
┌─┬─┐
│财务指标│2026-09-30│
├─┼─┤
│贷款总额(元)│100.00亿│
└─┴─┘`)
	if f.Code != "000001" || f.Name != "示例银行" || len(f.Categories) != 1 || f.Categories[0].UpdatedDate != "2026-12-26" || len(f.Categories[0].Sections) != 2 {
		t.Fatal(f)
	}
	r := f.Finance
	if len(r.Metrics) != 2 || r.Metrics[0].Period != "2026-09-30" || r.Metrics[0].EPS != "0.00" || r.Metrics[1].EPS != "" || r.Metrics[0].ParentProfit != "-125.60" || len(r.Metrics[0].Other) != 1 || r.Metrics[0].Other[0].Value != "7" || len(r.Bank) != 1 || r.Bank[0].Loans != "100.00亿" {
		t.Fatal(r)
	}
}

func TestF10IncomeTotalRevenue(t *testing.T) {
	rows := testF10(t, F10CategoryFinance, `【8.利润表摘要】
┌─┬─┬─┐
│利润表指标(万元)│2025-12-31│2024-12-31│
├─┼─┼─┤
│营业总收入│120.50│---│
└─┴─┴─┘`).Finance.Income
	if len(rows) != 2 || rows[0].TotalRevenue != "120.50" || rows[1].TotalRevenue != "" {
		t.Fatalf("%+v", rows)
	}
}

func TestF10SharePlanAnnouncementDate(t *testing.T) {
	plans := testF10(t, F10CategoryShareholders, `【2.股东增减持计划】
 最新公告日期：2025-12-30，变动方向：拟增持，进度：完成
┌─┬─┬─┬─┬─┬─┐
│股东名称│股东身份│拟变动数量上限│拟变动上限占总股本比│拟变动资金下限│拟变动资金上限│
├─┼─┼─┼─┼─┼─┤
│示例股东│控股股东│---│---│30.00亿│33.00亿│
├─┴─┴─┴─┴─┴─┤
│说明：首次公告披露日：2025-08-30，起始变动日期：2025-09-01，截止变动日期：2026-02-28；│
└───────────┘`).Shareholders.Plans
	if len(plans) != 1 || plans[0].Date != "2025-12-30" || !strings.Contains(plans[0].Details, "截止变动日期：2026-02-28") {
		t.Fatalf("%+v", plans)
	}
}

func TestF10Shareholders(t *testing.T) {
	s := testF10(t, "股东研究", `【4.股东变化】
●十大股东 截止日期:2026-09-30
股东名称                       股份性质     持股数(万)  占总股本比% 增减情况(万) 一致行动人关系组
──────
示例股东                       流通A股         1234.00        10.00         未变                1
有限公司
──────
一致行动人说明
──────
  较上个报告期退出前十大股东
──────
退出股东                       流通A股          100.00         1.00         退出
──────
【5.股东人数变化】
┌─┬─┬─┬─┬─┬─┬─┐
│截止日期│股东人数(户)│变动户数(户)│变动比率(%)│人均流通股(股)│较上期变化(%)│股价(元)│
├─┼─┼─┼─┼─┼─┼─┤
│2026-09-30│1200│-1│-0.08│325.60│0.10│12.30│
└─┴─┴─┴─┴─┴─┴─┘`).Shareholders
	if len(s.Top) != 1 || s.Top[0].Name != "示例股东有限公司" || s.Top[0].Shares != "1234.00" || len(s.Exited) != 1 || s.Exited[0].Name != "退出股东" || s.Summaries[0].Relationship != "一致行动人说明" || len(s.Counts) != 1 || s.Counts[0].Count != "1200" || s.Counts[0].Change != "-1" {
		t.Fatalf("%+v", s)
	}
}

func TestF10ContinuedColumns(t *testing.T) {
	i := testF10(t, "机构持股", `【2.机构持股明细】(前30)
 报告期:2026-09-30
┌─┬─┬─┬─┬─┬─┬─┐
│机构名称│机构类型│持仓数量│持仓变化量│持仓市值│持仓占已流│持仓变化量│
│        │        │(万股)│(万股)│(万元)│通A股比例│占已流通A│
├─┼─┼─┼─┼─┼─┼─┤
│示例│基金│100.00│-2.00│123.│0.11│0.00│
│证券│    │      │     │45  │    │    │
└─┴─┴─┴─┴─┴─┴─┘`).Institutions
	if len(i.Holdings) != 1 || i.Holdings[0].Name != "示例证券" || i.Holdings[0].Value != "123.45" || i.Holdings[0].Date != "2026-09-30" {
		t.Fatal(i)
	}
	d := testF10(t, "分红融资", `【2.分红】
┌─┐
│分红年度│分红方案│方案进度│股权登记日│除权派息日│每股收益(元)│加权ROE(%)│
├─┤
│2025-12-31│每10股│实施方案│---│---│0.12│1.00│
││派1元││││││
└─┘`).Financing.Dividends
	if len(d) != 1 || d[0].Plan != "每10股派1元" || d[0].ExDate != "" {
		t.Fatal(d)
	}
}

func TestF10Articles(t *testing.T) {
	a := testF10(t, "热点题材", `【1.所属板块】
概念:示例、技术
  服务
【2.主题投资】
──┬──
 2026-09-01│甲│关联度：☆☆
──┴──
 第一段
──┬──
 ---│乙│关联度：☆
    │类│
──┴──
http://example.com）披露的内容
https://example.com/news
〖免责条款〗
 免责声明`).Topics
	if strings.Join(a.Concepts, ",") != "示例,技术服务" || len(a.Themes) != 2 || a.Themes[1].Date != "" || a.Themes[1].Title != "乙类" || a.Themes[1].URL != "https://example.com/news" || a.Themes[1].Text != "http://example.com）披露的内容" {
		t.Fatal(a)
	}
	r := testF10(t, "研报评级", `【5.机构调研】
参与调研机构：2家
 2026-06-01│说明会
 回答
参与调研机构：5家
 2026-05-01│调研会
 内容`).Research.Visits
	if len(r) != 2 || r[0].Text != "回答" || r[0].Participants != "2" || r[1].Participants != "5" {
		t.Fatal(r)
	}
}

func TestF10CategoryFields(t *testing.T) {
	latest := testF10(t, "最新提示", `【2.互动问答】
┌─┬─┐
│12-01│问：主营业务│
│     │是什么？│
│     │答：软件。│
└─┴─┘`).Latest
	if len(latest.Questions) != 1 || latest.Questions[0].Question != "主营业务是什么？" || latest.Questions[0].Answer != "软件。" {
		t.Fatal(latest)
	}
	capital := testF10(t, "股本结构", `【1.股本结构】
┌─┬─┐
│日期/(万股)│2025-12-31│
├─┼─┤
│总股本│100.00│
│限售A股│---│
└─┴─┘`).Capital
	if len(capital.Shares) != 1 || capital.Shares[0].Total != "100.00" || capital.Shares[0].Restricted != "" {
		t.Fatal(capital)
	}
	m := testF10(t, "高管治理", `【4.高管简介】
┌─┬─┐
│姓名│甲│职务│董事│
│简历│曾任│
││经理│
└─┴─┘
┌─┬─┐
│姓名│乙│职务│董秘│
└─┴─┘`).Management
	if len(m.Bios) != 2 || m.Bios[0].Resume != "曾任经理" || m.Bios[1].Position != "董秘" {
		t.Fatal(m)
	}
	flow := testF10(t, "资金动向", "【4.资金流向】\n2026-01-01│-1.10万│-1│3万│3│4万│4│2亿│20").Trading
	if len(flow.Flows) != 1 || flow.Flows[0].Main != "-1.10万" || flow.Flows[0].Active != "2亿" {
		t.Fatal(flow)
	}
	op := testF10(t, "资本运作", `【4.股权转让】
┌─┬─┐
│公告日期│2025-12-16│转让比例(%)│0.11│
│受让方│示例公司│
└─┴─┘`).Operations
	if len(op.Transfers) != 1 || op.Transfers[0].Buyer != "示例公司" || op.Transfers[0].Ratio != "0.11" {
		t.Fatal(op)
	}
	a := testF10(t, "公司公告", `【1.公告列表】
┌─┬─┐
│2026-01-01 15:01│报告│
└─┴─┘
─┬─
  2026-01-01 15:01│报告
─┴─
正文
https://example.com/report.pdf`).Announcements
	if len(a.Index) != 1 || len(a.Items) != 1 || a.Items[0].URL != "https://example.com/report.pdf" {
		t.Fatal(a)
	}
	b := testF10(t, "经营分析", `【2.主营构成分析】
截止日期:2026-09-30
项目名                             营业收入(元)  收入比例(%) 营业利润(元)  利润比例(%)  毛利率(%)
────
房地产开发及相关资产经营业务(行业)     486.97亿        69.40      29.51亿        52.98       6.06`).Business
	if len(b.Segments) != 1 || b.Segments[0].Revenue != "486.97亿" || b.Segments[0].Date != "2026-09-30" {
		t.Fatal(b)
	}
	i := testF10(t, "行业分析", "【1.所属行业】\n所属研究行业:示例(共36家)").Industry
	if i.Name != "示例" || i.Companies != "36" {
		t.Fatal(i)
	}
}

func TestF10Invalid(t *testing.T) {
	for _, s := range []string{
		"股本结构☆ ◇000002 示例 更新日期：2026-12-26◇",
		"股东研究☆ ◇000001 示例 更新日期：2026-12-26◇",
		"【2.股本变化】\n┌─┐\n│变更日期│原因│\n├─┤\n│2026-01-01│变动│\n└─┘",
		"【1.股本结构】\n┌─┐\n│日期│2025年│",
	} {
		if f, err := decodeTestF10(F10CategoryCapital, s); err == nil || f != nil {
			t.Errorf("accepted %s", s)
		}
	}
}
