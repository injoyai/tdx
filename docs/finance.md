# 官方历史财务包与股票数据包

`github.com/injoyai/tdx/v2/lib/finance` 可直接读取通达信发布的 ZIP，也可以单独解析已解压的 DAT。无需创建行情客户端。使用范围及客户端安装方式见[官方说明](https://www.tdx.com.cn/article/stockfin.html)。

| 常量 | 官方文件 | 数据组织 | 查询方式 |
|---|---|---|---|
| `finance.Reports` | [tdxfin.zip](https://data.tdx.com.cn/vipdoc/tdxfin.zip) | 每个报告期一个 DAT，随定期报告更新 | `GetReports`、`WalkReports` |
| `finance.Stocks` | [tdxgp.zip](https://data.tdx.com.cn/vipdoc/tdxgp.zip) | 每只证券一个 DAT，包按交易日更新 | `GetStocks`、`WalkStocks` |

只需在线查询单只股票的三张报表及股本结构，也可以使用 [lib/f10](queries.md#历史财报与股本结构)。两种来源的字段编号、覆盖范围和精度分别定义。

## 在线按需读取

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/injoyai/tdx/v2/lib/finance"
)

func main() {
    a, err := finance.Open(context.Background(), finance.Reports)
    if err != nil {
        log.Fatal(err)
    }
    defer a.Close()
    rows, err := a.GetReports(finance.Query{
        Code:   "sh.600519",
        Period: "2024-12-31",
    })
    if err != nil {
        log.Print(err)
        return
    }
    for _, r := range rows {
        fmt.Println(r.Code, r.Period, r.Announce, r.Revenue, r.ParentNetProfit)
        if profit, ok := r.FN(308); ok {
            fmt.Println("近一年归母净利润", profit, "元")
        }
    }
}
```

`Open` 通过 HTTPS 获取 ZIP 目录与清单，此后按需读取分段并预读相邻数据。传入的 `ctx` 在后续查询期间仍需有效。使用完毕后调用 `Close`，避免在查询过程中关闭。

## 整包下载和本地读取

```go
func read(ctx context.Context, dir string) error {
    path, err := finance.Download(ctx, finance.Stocks, dir)
    if err != nil {
        return err
    }
    // 已有 ZIP 时可直接从这一步开始。
    a, err := finance.OpenFile(path)
    if err != nil {
        return err
    }
    defer a.Close()
    rows, err := a.GetStocks(finance.Query{
        Code: "sz.000001", From: "2025-01-02", To: "2025-01-03",
    })
    if err != nil {
        return err
    }
    for _, r := range rows {
        if v, ok := r.MarketCap(); ok {
            fmt.Println(r.Date, "总市值", v, "元")
        }
        if v, ok := r.DividendYield(); ok {
            fmt.Printf("%s 股息率 %.2f%%\n", r.Date, v)
        }
    }
    return nil
}
```

`Download` 将完整 ZIP 写入指定目录下的临时文件，完成校验后才替换同名 ZIP。请预留完整新文件的空间。不会解压到工作目录。

`OpenFile` 根据成员名识别数据包，也可直接打开含有 `gpcwYYYYMMDD.dat` 的单期 ZIP。本地文件允许没有官方清单。已有 DAT 字节时直接使用以下函数，两者均不访问网络。

| 调用 | 输入 | 返回 |
|---|---|---|
| `finance.DecodeReports(data)` | 单个报告期 DAT | `[]finance.Report, error` |
| `finance.DecodeStock(data)` | 单只证券 GP DAT | `[]finance.StockRecord, error` |

股票 DAT 内没有证券代码。`DecodeStock` 仅适用于 GP 数据，返回的 `Code` 为空。板块和市场统计文件请通过 ZIP 读取，由文件名和 SDK 市场规则识别。

## 筛选和批量遍历

- `Code` 支持 SDK 的证券代码写法，如 `sh.600519`、`sz000001`、`bj/stock.920001`。裸码按 A 股解析。财报按沪深北 A 股筛选，股票包可按文件中的市场和证券代码筛选，包括 ETF、板块和市场统计。
- `Period` 指定单个报告期末日，只用于财报。`From` 和 `To` 可单独使用，不能与 `Period` 同用。均为 `YYYY-MM-DD`，包含两端。财报按报告期末日、股票包按记录日期筛选。
- `StockRecord.Date` 保留原始精度。例如 `201503` 返回 `2015-03`，`20150315` 返回 `2015-03-15`，原始日期为零时返回空字符串。无效月份或日期会报错。
- `DecodeStock` 保留全部记录。`GetStocks` 和 `WalkStocks` 只在查询范围覆盖整个月时返回仅有年月的记录。例如从 `2016-02-01` 查到 `2016-02-29` 会返回 `2016-02`，只查到 `2016-02-28` 则不会。未指定的一端不设限。日期为空的记录仅在 `From` 和 `To` 均为空时返回。
- 分批同步时，如果需要保留年月记录，请按自然月划分查询范围。把同一个月拆成上半月和下半月分别查询，两次结果都会缺少该月的年月记录。
- 空条件匹配全部。查不到记录返回空结果。股票 DAT 可以为空。财报 DAT 即使没有记录，也需要完整的文件头。
- 结果保持 ZIP 目录与文件内的原始顺序，同一证券同一报告期和同一天同一编号都可能有多行。调用方按自己的业务规则排序、合并。
- 跨期查一只股票仍要读取每个匹配的报告期文件。查某天的所有证券同样需要读取各证券文件。全量查询请优先使用 `WalkReports` 或 `WalkStocks`，避免把所有记录同时放进内存。

```go
func walk(a *finance.Archive) error {
    q := finance.Query{From: "2024-01-01"}
    return a.WalkReports(q, func(period string, rows []finance.Report) error {
        fmt.Println(period, len(rows))
        return nil
    })
}
```

`WalkStocks` 回调为 `func(code string, rows []finance.StockRecord) error`。每个匹配文件校验并解析后回调一次，即使筛选后为空。回调返回错误立即停止。此前已处理的批次由调用方管理。

## 财报字段

[官方 FN 说明](https://help.tdx.com.cn/quant/docs/markdown/TdxQuant.md/mindoc-1h10m001ic888.html)从 1 开始编号。`Report.Values` 按文件列序保存解码后的 `float64` 数值。`r.FN(n)` 读取第 n 列，列存在时返回的数值等于 `r.Values[n-1]`。返回的布尔值仅表示该列存在。实际列数以文件中的记录宽度为准。

**按编号和按字段名读取时，单位相同。** 例如，FN308 在 DAT 中以万元记录，解码时已换算为元。`r.FN(308)` 的数值、`r.Values[307]` 和 `r.ParentProfitTTM` 都以元为单位，无需再乘 10,000。FN284 从万股换算为股。

`Report.Symbol` 是原始六位代码。`Code` 是 SDK 解析的带市场代码，无法唯一匹配时为空。常用字段可直接用 `r.EPS` 等方式访问，全部具名数值及其编号见 [Financials](../lib/finance/fields.go)。

| 字段 | 编号 | 业务单位或含义 |
|---|---|---|
| EPS、AdjustedEPS、BPS | 1、2、4 | 元/股 |
| ROE、WeightedROE | 6、281 | 净资产收益率、加权净资产收益率，百分点 |
| TotalAssets、TotalLiabilities、ParentEquity | 40、63、271 | 总资产、负债、归母净资产，元 |
| Revenue、OperatingProfit、TotalProfit | 74、86、92 | 营业收入、营业利润、利润总额，元 |
| NetProfit、ParentNetProfit、AdjustedProfit | 95、96、206 | 合并净利润、归母净利润、扣非净利润，元 |
| OperatingCashFlow、InvestingCashFlow、FinancingCashFlow | 107、119、128 | 经营、投资、筹资现金流净额，元 |
| CurrentRatio、QuickRatio | 159、160 | 倍 |
| TotalRevenueGrowth、ParentNetProfitGrowth | 183、184 | 营业总收入增长率、归母净利润增长率，直接读取原始百分点 |
| GrossMargin、DebtRatio | 202、210 | 百分点 |
| TotalShares、Shareholders | 238、242 | 股、户 |
| ParentProfitTTM | 308 | 近一年归母净利润，元 |
| Announce | 314 | 公告日，`FN(314)` 为 YYMMDD 数值，`Announce` 为 YYYY-MM-DD 字符串，缺列或零值时为空字符串 |

原始数据的零可能表示未披露或不适用。短表中不存在的具名数值也为零，可通过 `FN` 区分列是否存在。非零的 FN314 按六位 `YYMMDD` 补齐前导零，例如 `1214` 对应 `2000-12-14`。公告日只校验日期是否合法，早于报告期末的日期也按原值返回。历史财报可能已被更正，`Announce` 不表示本次更正首次可见时间。

## 股票、板块与市场统计

`StockRecord.Series` 区分[证券指标 GP](https://help.tdx.com.cn/quant/docs/markdown/TdxQuant.md/mindoc-1h10muc82r55k.html)（`finance.GP`）、[板块指标 BK](https://help.tdx.com.cn/quant/docs/markdown/TdxQuant.md/mindoc-1h10p0ncmp5mc.html)（`finance.BK`）和[市场统计 SC](https://help.tdx.com.cn/quant/docs/markdown/TdxQuant.md/mindoc-1h10p8op6ia9g.html)（`finance.SC`）。三类编号各自独立，`Type` 保留原编号。例如 `sh.999999` 的 SC16 不能按 GP16 读取总市值。

`Value1` 和 `Value2` 均为 `float64`。解码器按系列、编号和列分别换算单位。同一条记录的两列可能使用不同单位，例如 GP03 的 `Value1` 为融资余额（元），`Value2` 为融券余量（股）。未定义换算规则的列保留文件数值。下表中的方法直接读取解码后的值。

| 编号 | 方法 | 返回值及单位 |
|---|---|---|
| GP01 | `Shareholders()` | 股东户数，户 |
| GP03 | `MarginBalance()` | 融资余额，元。融券余量，股 |
| GP11 | `MarginTrading()` | 融资买入额、偿还额，元 |
| GP12 | `ShortSelling()` | 融券卖出量、偿还量，股 |
| GP13 | `MarginNet()` | 融资净买入，元。融券净卖出，股 |
| GP16 | `MarketCap()` | 总市值，元，与 `Value1` 相同 |
| GP21 | `DividendYield()` | 股息率，3.5 表示 3.5% |

`GPName()` 仅对已收录的 GP 编号返回名称，其余返回空字符串。上表方法的最后一个返回值 `ok` 仅在记录为 GP 且编号匹配时为真。历史记录覆盖因证券和指标而异，缺少记录时不填零、不沿用之前的值。

## 精度与校验

- 金额、单价和比例换算后不额外取整。股数、份数、户数等离散数量在按倍率换算后四舍五入到整数，仍以 `float64` 返回。
- DAT 中的 `float32` 数值可能已经舍入，转为 `float64` 无法恢复丢失的精度。大额资金、总股本和 GP49 两列中的八位日期都可能受影响。记录本身的日期字段独立存储。
- 每次在线调用 `Open` 或 `Download` 时，SDK 独立锁定强 ETag 和文件长度。逐段检查 HTTP 206、ETag、Content-Range 和实际响应长度。发现版本变化时返回错误，调用方应重新打开归档。
- 按需读取只校验目录、清单与实际读取的成员。完整下载校验所有成员的解压长度、CRC32 和清单所列 MD5。财务包 `gpcw.txt` 的 MD5 对应内嵌 ZIP，直接读取外层 DAT 时使用其 ZIP 长度和 CRC32。股票包以 `gpszsh.txt` 为清单，未列入的 DAT 仍检查长度和 CRC32。清单用于校验文件完整性，不提供独立数字签名。

可运行示例见 [examples/Finance](../examples/README.md#历史财务数据)。
