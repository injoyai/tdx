# 行情与盘后数据查询示例

以下函数复用[快速开始](../README.md#快速开始)中的客户端 `c`。按需导入 `fmt`、`github.com/injoyai/tdx/v2` 和 `github.com/injoyai/tdx/v2/protocol`。例如，在 `main` 中用 `if err := printCompany(c, "sh.600000"); err != nil { panic(err) }` 查询公司资料。

## 扩展行情

查询港股、美股和期货时，可以继续使用 `tdx.NewClient()`。只使用扩展行情时，也可以用 `tdx.DialExDefault()` 建连，检查错误后用 `defer ex.Close()` 释放连接。以下函数两种客户端都能使用。

```go
func printHongKong(c tdx.CommonClient) error {
	const code = "hk.00700"
	quotes, err := c.GetQuote(code)
	if err != nil {
		return err
	}
	for _, q := range quotes {
		fmt.Println(q.Instrument, q.Price, q.Bid, q.Ask)
	}
	bars, err := c.GetKline(protocol.TypeKlineDay, code, 0, 20)
	if err != nil {
		return err
	}
	for _, k := range bars.List {
		fmt.Println(k.Time, k.Close)
	}
	return nil
}
```

| 需求 | 调用 |
|---|---|
| 市场列表 | `c.GetMarkets()` |
| 港股主板品种数量、代码分页 | `c.GetCount(protocol.ExchangeHK)`、`c.GetCode(protocol.ExchangeHK, 0, 100)` |
| 最近 30 笔成交 | `c.GetTrade("hk.00700", 0, 30)` |
| 指定日期范围的一分钟线，含首尾两日 | `c.GetKlineRange("hk.00700", "20261008", "20261009")` |

扩展市场的数量和代码查询每次都要扫描完整品种表。需要多个市场的代码时，可以调用一次 [GetInstruments](unified-client.md#扩展品种发现)，在应用中筛选和复用结果。

## 板块与指数成分

| 需求 | 调用 |
|---|---|
| 概念板块成分 | `c.GetBlockData(protocol.BlockFileGN)` |
| 地域和风格板块成分 | `c.GetBlockData(protocol.BlockFileFG)` |
| 沪深 300 等指数成分 | `c.GetBlockData(protocol.BlockFileZS)` |
| 中证 2000、中证 1000、中证 500、中证 A500、国证 2000 等大型指数成分 | `c.GetSpBlock()` |

普通板块文件 `block_*.dat` 每个板块最多存放 400 个成分，较大的指数另存于 `spblock.dat`。两种结果的 `Codes` 都是七位字符串，首位标识市场（0 深、1 沪、2 京），后六位是证券代码。

```go
func printBlocks(c tdx.StClient) error {
	blocks, err := c.GetBlockDataWithIndex(protocol.BlockFileGN)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		fmt.Println(b.Name, b.Index, b.Type, len(b.Codes))
	}

	sp, err := c.GetSpBlock()
	if err != nil {
		return err
	}
	if b := protocol.SpBlockByName(sp, "中证2000"); b != nil {
		fmt.Println(b.Name, len(b.Codes))
	}
	return nil
}
```

成分文件不含板块指数代码。`GetBlockDataWithIndex` 额外下载 `zhb.zip`，按名称匹配 `tdxzs.cfg`，必要时通过 `tdxbk.cfg` 把简称转换为全称。匹配不到时 `Index` 为空。只需成分时用 `GetBlockData`。

## 股本变迁与复权

用同一只证券的除权除息事件和未复权日线计算因子。下例的前后复权价格四舍五入到分。需要保留浮点计算结果时，可改用 `protocol.ApplyQFQFull(ks, fs)` 和 `protocol.ApplyHFQFull(ks, fs)`。两种方式都生成新切片，成交量和成交额保持不变。计算公式和样本对照见[复权算法](gbbq_除权除息与复权算法.md)。

```go
func adjustedDays(c tdx.StClient, code string) (protocol.Klines, protocol.Klines, error) {
	gb, err := c.GetGbbq(code)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.GetKlineDayAll(code)
	if err != nil {
		return nil, nil, err
	}
	ks, err := resp.Klines()
	if err != nil {
		return nil, nil, err
	}

	var events protocol.XRXDs
	for _, row := range gb.List {
		if row.IsXRXD() {
			events = append(events, row.XRXD())
		}
	}
	fs := events.Pre(ks).Factors()
	return protocol.ApplyQFQ(ks, fs), protocol.ApplyHFQ(ks, fs), nil
}
```

`resp.Klines()` 保留标准行情 `List` 中的股数、份数或张数，包括不足 100 的余量。详见[数量换算](unified-client.md#指标与本地文件的量单位适配)。

### 原始股本文件

处理原始股本文件时，导入 `github.com/injoyai/tdx/v2/lib/gbbq`，调用 `gbbq.DownloadAndDecode(dir)` 下载、解压并解密。已有解压后的文件时，将文件内容传给 `gbbq.Decode`。查询证券股本事件请用 `Client.GetGbbq`。

`gbbq.Download(dir)` 和 `gbbq.DownloadAndDecode(dir)` 在替换缓存前检查 ZIP 根目录的 `gbbq` 文件和所有目标路径。解压、解码失败或目标路径冲突时保留原缓存。替换已有普通文件时沿用其权限。替换中途失败时会尝试恢复已改动的文件，若恢复也失败则保留备份并返回错误。

## 财务与公司资料

`GetFinanceInfo` 可查流通股本、总股本、股东户数和净利润等字段。`GetF10` 选择 `protocol.F10CategoryProfile` 后会自动续读公司概况，结果中的 `Profile` 类型为 `*protocol.F10Profile`。

```go
func printCompany(c tdx.StClient, code string) error {
	fi, err := c.GetFinanceInfo(code)
	if err != nil {
		return err
	}
	fmt.Println(fi.LiuTongGuBen, fi.ZongGuBen, fi.GuDongRenShu, fi.JingLiRun)

	f, err := c.GetF10(code, protocol.F10CategoryProfile)
	if err != nil {
		return err
	}
	p := f.Profile
	fmt.Println(p.Code, p.Name, p.CompanyName, p.MainBusiness, p.Introduction)
	fmt.Println(p.ListingDate, p.IssueMethod, p.LeadUnderwriter)
	if p.IssueShares != nil {
		fmt.Printf("发行量 %.0f 股\n", *p.IssueShares)
	}
	if p.IssuePrice != nil {
		fmt.Printf("发行价 %.2f 元\n", *p.IssuePrice)
	}
	return nil
}
```

| 内容 | 结构体字段示例 | 说明 |
|---|---|---|
| 基本资料 | `CompanyName`、`TDXIndustry`、`CSRCIndustry`、`Chairman`、`BusinessScope` | 多行内容按列拼接 |
| 日期 | `ListingDate`、`OnlineIssueDate` | 保留原文日期，如 2001-08-27 |
| 发行量及金额 | `IssueShares`、`IssueExpenses`、`IssueMarketCap`、`NetProceeds` | 万股换算为股，万元换算为元，精度受原文限制 |
| 价格及面值 | `IssuePrice`、`FirstDayOpen`、`FirstDayClose`、`ParValue` | 价格以元计，每股面值保留币种和原文 |
| 中签率 | `OnlineWinRate`、`OfflineWinRate` | 以百分数表示，3.28 表示 3.28% |
| 做市商 | `MarketMakerCount`、`MarketMakers` | 分别取自字段名中的家数和正文中的名单 |

公司概况中未披露的指针字段为 `nil`，明确披露的零值保留为指向 0 的指针。基本资料和发行交易信息直接读取具名字段，例如 `p.CompanyName`、`p.IssuePrice`。员工效益、研发投入、参股控股分别见 `p.Employees`、`p.Research`、`p.Subsidiaries`。

### 结构化 F10

`GetF10(code string, categories ...protocol.F10CategoryName) (*protocol.F10, error)` 支持标准证券代码。先获取目录，再按目录顺序读取所选分类的正文，重复分类只读取一次。省略分类时读取目录中的全部正文。长正文会分多次请求，按需选择分类能减少请求。

查询成功时始终返回一个 `*protocol.F10`，其中有 16 个分类指针。只查询下面三个分类时，`f.Profile`、`f.Finance` 和 `f.Shareholders` 有值，其余分类指针为 `nil`。

```go
func printF10(c tdx.StClient, code string) error {
	f, err := c.GetF10(code,
		protocol.F10CategoryProfile,
		protocol.F10CategoryFinance,
		protocol.F10CategoryShareholders,
	)
	if err != nil {
		return err
	}
	fmt.Println(f.Profile.CompanyName, f.Profile.MainBusiness)
	for _, m := range f.Finance.Metrics {
		fmt.Println(m.Period, m.EPS, m.ParentProfit)
	}
	for _, row := range f.Shareholders.Counts {
		fmt.Println(row.Date, row.Count, row.ChangeRate)
	}
	return nil
}
```

| 分类名 | `protocol` 包常量 | 返回字段 | 常用子字段 |
|---|---|---|---|
| 最新提示 | `F10CategoryLatest` | `f.Latest` | `Metrics`、`Questions`、`Announcements`、`News`、`Leaders`、`Blocks`、`Margins`、`Risks` |
| 公司概况 | `F10CategoryProfile` | `f.Profile` | `CompanyName`、`MainBusiness`、`IssuePrice`、`Employees`、`Research`、`Subsidiaries` |
| 财务分析 | `F10CategoryFinance` | `f.Finance` | `Metrics`、`Solvency`、`Bank`、`Insurance`、`Broker`、`BalanceSheet`、`Income`、`CashFlow` |
| 股本结构 | `F10CategoryCapital` | `f.Capital` | `Shares`、`Changes`、`Unlocks`、`Buybacks` |
| 股东研究 | `F10CategoryShareholders` | `f.Shareholders` | `Control`、`Plans`、`Changes`、`Top`、`Exited`、`Counts`、`Related`、`Funds` |
| 机构持股 | `F10CategoryInstitutions` | `f.Institutions` | `Summary`、`Holdings`、`Northbound` |
| 分红融资 | `F10CategoryFinancing` | `f.Financing` | `Summary`、`Dividends`、`Rights`、`Placements`、`Incentives`、`Convertibles` |
| 高管治理 | `F10CategoryManagement` | `f.Management` | `Changes`、`Managers`、`Appointments`、`Bios` |
| 资金动向 | `F10CategoryTrading` | `f.Trading` | `Leaders`、`Blocks`、`Margins`、`Flows`、`Lending` |
| 资本运作 | `F10CategoryOperations` | `f.Operations` | `Funding`、`Projects`、`Transfers`、`Mergers`、`Related`、`Pledges`、`Guarantees`、`Events` |
| 热点题材 | `F10CategoryTopics` | `f.Topics` | `Concepts`、`Styles`、`Indexes`、`Themes`、`Events`、`Information` |
| 公司公告 | `F10CategoryAnnouncements` | `f.Announcements` | `Index`、`Items`、`Reports` |
| 公司报道 | `F10CategoryNews` | `f.News` | `Items` |
| 经营分析 | `F10CategoryBusiness` | `f.Business` | `MainBusiness`、`Segments`、`Customers`、`Suppliers`、`Review` |
| 行业分析 | `F10CategoryIndustry` | `f.Industry` | `Name`、`Performance`、`Size`、`Valuation`、`Financials` |
| 研报评级 | `F10CategoryResearch` | `f.Research` | `Ratings`、`Forecasts`、`Estimates`、`Reports`、`Visits` |

- `f.Categories` 记录本次实际读取的分类、更新日期和小节名称。全量查询时，目录未提供的分类也为 `nil`。有分类但小节暂无数据时，相应列表为空。目录为空、指定分类不存在、正文读不全或解码报错时，返回 `nil, err`。
- 表格中的字符串保留原文精度和万、亿等后缀，原文空值和占位符 `---` 对应空字符串。单位见字段注释。例如 `Finance.Metrics[].ParentProfit` 为未调整归母净利（万元），`Capital.Shares[].Total` 为万股，`Shareholders.Counts[].Count` 为户数。金额、股数在不同表中的展示单位可能不同。
- `Finance.Income[].TotalRevenue` 为营业总收入（万元）。HTTP 接口 `lib/f10.GetIncome` 的 `TotalRevenue` 以元计，`Revenue` 表示营业收入。
- `Shareholders.Plans[].Date` 为增减持计划的最新公告日期。计划的起止日期如有披露，可在 `Details` 中查看。
- 多张报告期表按原文顺序保留，同一日期可能在年报和季度对照表中重复出现。公告首页索引与含正文的公告记录分开。研报、报道和重大事项中的正文以来源提供的摘要为限。
- `Other` 保留未识别的分类、小节或扩展指标。可调用 `GetF10Category` 查看该证券的可用分类。目录项的 `Name` 是字符串，可用 `protocol.F10CategoryName(cat.Name)` 传给 `GetF10`。

查询全市场行业归属用 `c.GetTdxHy()`。返回记录的 `TdxHy` 和 `SwHy` 分别表示通达信行业和申万行业。

### 历史财报与股本结构

使用[官方历史财务包与股票数据包](finance.md)时，导入 `lib/finance`。按报告期查询财报用 `GetReports`，按证券和日期范围查询股票包用 `GetStocks`。

`github.com/injoyai/tdx/v2/lib/f10` 使用通达信 TQLEX 服务。每次调用向 `static.tdx.com.cn:7615` 发送一次明文 HTTP POST，超时 30 秒，无需行情连接。支持沪深北 A 股，证券代码沿用 SDK 写法，例如 `sh.600519`、`sz000001`、`bj.920001`。六位裸码按股票解析。

| 函数 | 返回值（另有 error） | 口径 |
|---|---|---|
| `GetMetrics(code)` | `*Metrics` | `Reports` 为报告期指标，`Quarters` 为单季度指标。归母、扣非归母净利润分别为 `ParentProfit`、`AdjustedProfit` |
| `GetBalanceSheet(code)` | `[]BalanceSheet` | 报告期末的总资产、总负债、股东权益合计、未分配利润 |
| `GetIncome(code)` | `[]Income` | 年初至报告期末的营业总收入、营业收入、营业利润、利润总额和净利润 |
| `GetCashFlow(code)` | `[]CashFlow` | 年初至报告期末的经营、投资、筹资现金流量净额，现金及现金等价物净增加额和期末余额 |
| `GetShares(code)` | `[]Shares` | 股本结构，`Total` 为总股本，日期可在季度中间 |

```go
package main

import (
	"fmt"

	"github.com/injoyai/tdx/v2/lib/f10"
)

func main() {
	rows, err := f10.GetIncome("sh.600519")
	if err != nil {
		panic(err)
	}
	for _, row := range rows {
		if row.Revenue != nil {
			fmt.Printf("%s 营业收入 %.2f 元\n", row.Date, *row.Revenue)
		}
	}
}
```

各表按服务返回的顺序排列，覆盖期数可能不同。比较时按 `Date`（`YYYY-MM-DD`）对齐。财报日期表示报告期末，不能当作公告日用于判断当时是否已经披露。金额字段用元，`EPS` 用元/股，股本用股。缺失或未映射的数值为 `nil`，与零值区分。

三张报表按 `IndustryType`（上游 `nhytype`）解释字段。当前映射覆盖已核对的一般企业和银行格式。一般企业的 `TotalRevenue`（营业总收入）可能包含营业收入以外的项目，银行格式只映射 `Revenue`（营业收入）。其他格式保留原始字段，具名金额留空。

每行的 `Fields` 按原顺序保留日期以外的列，含重复列名、文本和 `null`。可通过 `Field.Code` 和 `Field.Value`（`json.RawMessage`）读取。列号的含义随表和行业变化，同一行也可能有多个同名列。报告期指标的扣非净利润按日期从单独的结果集合并到该行。

## 官网历史数据包

使用 [lib/history](history.md) 读取沪深北日线和市场历史统计，无需创建行情客户端。按证券和日期查询日线用 `GetDays`，逐证券处理用 `WalkDays`。市场统计按日期使用 `GetStats` 或 `WalkStats`，按 CSV 原列名取值。

## 盘后报表与个股统计

| 需求 | 调用 |
|---|---|
| 下载原始报表包 | `c.GetReportFile("zhb.zip")` |
| 下载并解压，按文件名读取原始字节 | `c.GetZHBFiles()` |
| 板块名称与指数代码、概念简称与全称 | `c.GetTdxZs()`、`c.GetTdxBk()` |
| 个股统计、资金流向与板块归属 | `c.GetTdxStat()`、`c.GetTdxStat2()` |
| 新股申购 | `c.GetXgsg()` |

报表包通过报表文件协议（`0x06B9`）分块下载，文件数量随数据源更新。个股统计的 `Fields` 保留原始列。部分字段仅在 10 只大市值股票上做过对照，具体范围和偏差见[字段说明](../protocol/model_stat.go)。

`GetTdxStat()` 和 `GetTdxStat2()` 保留每行的 `Date`（`YYYYMMDD`）。同一份报表中可能有较早的记录或空日期。按日汇总时，先筛选目标交易日，跳过空日期，不能用下载日期补齐。合并两张表时还要匹配市场和证券代码。

`GetTdxStat2()` 的 `Amount` 为该行 `Date` 对应的成交额，`AmountPrev` 为前一交易日成交额，均以元计。报表没有单独给出前一交易日的日期，不能直接用 `Date` 减一个自然日。`Fields[3]` 和 `Fields[5]` 保留报表中的万元原文。报表与日线的精度不同，换算后金额可能略有差异。

例如，`printStats(c, "20261210")` 只打印两份报表中数据日期均为 2026 年 12 月 10 日的同一证券。日期参数仅用于筛选当前报表，无法按日期下载历史报表。

```go
func printStats(c tdx.StClient, day string) error {
	stats, err := c.GetTdxStat()
	if err != nil {
		return err
	}
	flows, err := c.GetTdxStat2()
	if err != nil {
		return err
	}
	byInstrument := make(map[protocol.Instrument]*protocol.TdxStat2)
	for _, f := range flows {
		if f.Date != "" && f.Date == day {
			i := protocol.Instrument{Exchange: protocol.Exchange(f.Market), Code: f.Code}
			byInstrument[i] = f
		}
	}
	for _, s := range stats {
		i := protocol.Instrument{Exchange: protocol.Exchange(s.Market), Code: s.Code}
		f := byInstrument[i]
		if s.Date != day || f == nil {
			continue
		}
		fmt.Println(s.Date, i, f.BlockIndex, f.Amount, s.PETTM, s.PEStatic, s.DivYield,
			s.TrendDays, s.Chg5, s.Chg20, s.ChgYTD)
	}
	return nil
}

func printIssues(c tdx.StClient) error {
	issues, err := c.GetXgsg()
	if err != nil {
		return err
	}
	for _, x := range issues {
		fmt.Println(x.Code, x.Name, x.Date, x.IssuePrice)
	}
	return nil
}
```
