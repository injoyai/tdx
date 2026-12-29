# 📈 通达信行情 Go SDK

[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org) [![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE) [![Go Reference](https://pkg.go.dev/badge/github.com/injoyai/tdx/v2.svg)](https://pkg.go.dev/github.com/injoyai/tdx/v2)

**当前 v2 是 AI 重构版。** 用一个 Go 客户端就能批量查询沪深北、港股、美股和期货行情，读取历史 K 线和分笔成交，计算前后复权价格，或离线分析通达信本地文件。

🚀 [快速开始](#快速开始) · 🛠 [功能一览](#功能一览) · 🌏 [证券代码](#证券代码) · [市场码对照表](#市场码对照表) · [添加市场](#添加市场) · [本地计算](#本地计算) · 📚 [可运行示例](examples/README.md)

## 快速开始

需要 **Go 1.25+**。在 Go 项目中安装依赖。新建项目时，先在空目录运行 `go mod init example.com/quotes`。

```sh
go get github.com/injoyai/tdx/v2@latest
```

将以下代码保存为 `main.go`，运行 `go run main.go`，即可查看平安银行、浦发银行的最新价和买卖一档，以及上证指数最近 5 根日线。

```go
package main

import (
	"fmt"

	"github.com/injoyai/tdx/v2"
)

func main() {
	c := tdx.NewClient(tdx.WithRedial(false))
	defer c.Close()

	quotes, err := c.GetQuote("sz.000001", "sh.600000")
	if err != nil {
		panic(err)
	}
	for _, q := range quotes {
		fmt.Printf("%s 最新价 %.2f  买一 %.2f  卖一 %.2f  成交量 %d 股\n",
			q.Instrument, q.Price, q.Bid[0], q.Ask[0], q.Volume)
	}

	bars, err := c.GetKlineDay("sh.000001", 0, 5)
	if err != nil {
		panic(err)
	}
	for _, k := range bars.List {
		fmt.Printf("%s 开 %.2f  高 %.2f  低 %.2f  收 %.2f\n",
			k.Time, k.Open, k.High, k.Low, k.Close)
	}
}
```

`NewClient` 在首次查询时联网，后续查询复用连接。示例关闭了自动重连，长期运行的程序可用 `tdx.NewClient()` 保留默认重连行为。

**已克隆本仓库？** 在项目根目录可以直接运行以下示例。

```sh
go run ./examples/GetQuote sz.000001 hk.00700 us.AAPL
go run ./examples/GetKline -code sh.000001 -count 5
go run ./examples/GetCodeAll -exchange 2 -all
```

## 功能一览

✅ 表示 SDK 已支持。行情覆盖范围以平安银行（`sz.000001`）截至 2026 年 12 月 25 日的记录为例。财务数据的历史覆盖范围按多只股票中各项记录的最早和最晚日期列示，**范围内存在缺期**。

### 行情数据

| 功能 | 状态 | 历史覆盖范围（A 股） | 常用方法 |
|---|:---:|---|---|
| [实时报价](#跨市场报价与证券列表) | ✅ | 当日快照 | `GetQuote` |
| 五档盘口 | ✅ | 当日快照 | `GetQuote` |
| [集合竞价](docs/unified-client.md#竞价拆分) | ✅ | 当日快照 | `GetCallAuction` |
| [当日分时](#分时与分笔成交) | ✅ | 当日 | `GetMinute` |
| 历史分时 | ✅ | 2000 年 6 月至今 | `GetHistoryMinute` |
| 当日分笔 | ✅ | 当日 | `GetTrade`、`GetTradeAll` |
| 历史分笔成交 | ✅ | 2000 年 6 月至今 | `GetHistoryTrade`、`GetHistoryTradeDay` |
| [1 分钟线](#历史-k-线) | ✅ | 近 100 个交易日 | `GetKlineMinuteAll`、`GetKlineRange` |
| 5 分钟线 | ✅ | 近 500 个交易日 | `GetKline5MinuteAll` |
| 15 分钟线 | ✅ | 近 500 个交易日 | `GetKline15MinuteAll` |
| 30 分钟线 | ✅ | 近 500 个交易日 | `GetKline30MinuteAll` |
| 60 分钟线 | ✅ | 近 500 个交易日 | `GetKline60MinuteAll` |
| 日线 | ✅ | 上市至今 | `GetKlineDayAll` |
| 周线 | ✅ | 上市至今 | `GetKlineWeekAll` |
| 月线 | ✅ | 上市至今 | `GetKlineMonthAll` |
| 季线 | ✅ | 上市至今 | `GetKlineQuarterAll` |
| 年线 | ✅ | 上市至今 | `GetKlineYearAll` |

- **[行情单位](docs/unified-client.md#数据契约)**　价格和成交额按原币种（元、港元、美元等）返回，指数以点计，期货按合约报价，成交量和盘口数量统一为股（股票）、份（基金）或张（可转债、期货）。
- 分钟线按交易日滚动。样本中 1 分钟线覆盖 96 个交易日，5、15、30、60 分钟线各覆盖 496 个交易日。
- 历史分时和分笔均按指定交易日查询，部分交易日可能缺少记录。
- 休市或开盘前，集合竞价可能返回上一交易日的快照。需要从首分钟拆出开盘竞价时，使用 `tdx.SplitAuction`。
- 动态选择 K 线周期时，使用 `GetKline` 查一页、`GetKlineAll` 查全部可用记录、`GetKlineUntil` 查到指定条件为止。

### 财务报表

| 功能 | 状态 | 历史覆盖范围 | 常用方法 |
|---|:---:|---|---|
| [财务主要指标](docs/queries.md#历史财报与股本结构)（报告期累计） | ✅ | 1989–2026 年 | `f10.GetMetrics` |
| 财务主要指标（单季度） | ✅ | 2001–2026 年 | `f10.GetMetrics` |
| 资产负债表 | ✅ | 1990–2026 年 | `f10.GetBalanceSheet` |
| 利润表 | ✅ | 1989–2026 年 | `f10.GetIncome` |
| 现金流量表 | ✅ | 1998–2026 年 | `f10.GetCashFlow` |
| 股本结构 | ✅ | 2018–2026 年 | `f10.GetShares` |

### 股票财务指标

用 [`GetStocks`](docs/finance.md#在线按需读取) 读取股票数据包，再对每条记录调用下列方法。最后一个返回值 `ok` 表示该记录是否匹配所查指标。

| 功能 | 状态 | 历史覆盖范围 | 数据单位 | 常用方法 |
|---|:---:|---|---|---|
| 股东户数 | ✅ | 1997–2026 年 | 户 | `Shareholders` |
| 总市值 | ✅ | 2018–2026 年 | 元 | `MarketCap` |
| 股息率 | ✅ | 2018–2026 年 | % | `DividendYield` |
| 融资余额 | ✅ | 2014–2026 年 | 元 | `MarginBalance` |
| 融券余量 | ✅ | 2014–2026 年 | 股 | `MarginBalance` |
| 融资买入额、偿还额 | ✅ | 2014–2026 年 | 元 | `MarginTrading` |
| 融券卖出量、偿还量 | ✅ | 2014–2026 年 | 股 | `ShortSelling` |
| 融资净买入 | ✅ | 2014–2026 年 | 元 | `MarginNet` |
| 融券净卖出 | ✅ | 2014–2026 年 | 股 | `MarginNet` |

股息率返回 `3.5` 表示 3.5%。`MarginBalance` 依次返回融资余额、融券余量和 `ok`，`MarginNet` 依次返回融资净买入、融券净卖出和 `ok`。

### 官方历史数据包

无需创建行情客户端。用 `finance.Open` 或 `history.Open` 在线查询，用对应包的 `Download` 下载整包，用 `OpenFile` 读取本地 ZIP。

| 功能 | 状态 | 数据内容 | 常用方法 |
|---|:---:|---|---|
| [历史财务包](docs/finance.md) | ✅ | 历史财报、财务指标（1991 年年报至 2026 年三季报） | `finance.Open`、`GetReports` |
| [股票数据包](docs/finance.md) | ✅ | 市值、股息率、融资融券、股东户数等 | `finance.Open`、`GetStocks` |
| [沪深北日线包](docs/history.md) | ✅ | 股票、指数、基金、债券日线 | `history.Open`、`GetDays` |
| [市场统计包](docs/history.md) | ✅ | 按日期读取市场统计表各列 | `history.Open`、`GetStats` |

### 基础资料与盘后数据

| 功能 | 状态 | 数据内容 | 常用方法 |
|---|:---:|---|---|
| [证券名录](#跨市场报价与证券列表) | ✅ | 市场、证券数量、代码和名称 | `GetMarkets`、`GetCount`、`GetCode`、`GetCodeAll` |
| 行业分类 | ✅ | 通达信和申万行业归属 | `GetTdxHy` |
| [板块成分](#板块与指数成分) | ✅ | 概念、地域、风格板块成分及板块指数代码 | `GetBlockData`、`GetBlockDataWithIndex` |
| 指数成分 | ✅ | 沪深 300、中证 500 等指数成分股 | `GetBlockData`、`GetSpBlock` |
| [财务信息](#财务与-f10-公司资料) | ✅ | 股本、股东户数、净利润等 | `GetFinanceInfo` |
| [公司资料](#财务与-f10-公司资料) | ✅ | F10 目录和 16 类结构化资料 | `GetF10`、`GetF10Category` |
| [股本变迁](docs/queries.md#股本变迁与复权) | ✅ | 股本变动、除权除息记录 | `GetGbbq` |
| [个股统计](#个股统计与盘后报表) | ✅ | 个股综合统计指标 | `GetTdxStat` |
| 资金流向 | ✅ | 资金流向、板块归属 | `GetTdxStat2` |
| 新股申购 | ✅ | 新股发行及申购信息 | `GetXgsg` |
| 盘后报表 | ✅ | 通达信报表文件 | `GetZHBFiles` |
| [本地行情](#本地行情文件) | ✅ | 读写通达信日线、1 分钟线和 5 分钟线 | `local.ReadDay`、`local.ReadMinute1`、`local.ReadMinute5` |

## 证券代码

推荐使用 `市场.代码`。市场前缀不区分大小写，沪深北还可省略点，如 `SH600000`。A 股支持六位数字简写，B 股须带市场前缀。

> **注意**　`000001` 和 `sz.000001` 都表示平安银行。查询上证指数请用 `sh.000001`。

同一市场的不同品种可以共用市场码。例如上海的 A 股 `sh.600000`、B 股 `sh.900901`、板块 `sh.880741` 和可转债 `sh.110075` 都用市场码 `1`。也可以指定品种，如 `sh/stock.600000`。更多示例见[代码与市场](docs/unified-client.md#代码与市场)。

## 市场码对照表

查询行情时用市场前缀，如 `c.GetQuote("sh.600000")`。查询证券名录时用对应的市场码，如 `c.GetCodeAll(protocol.ExchangeSH)`。数字市场码不能用作证券代码前缀。

下表包含沪深北、2026-12-28 从一台扩展行情服务器查到的全部市场，以及仅在[通达信市场类型枚举](https://help.tdx.com.cn/quant/docs/markdown/Dict.html)中查到的债券类（90）。不同服务器的市场列表可能不同，可用 `tdx.NewClient()` 创建的客户端调用 `c.GetMarkets()` 查看当前列表。

✅ 表示 SDK 默认已接入行情查询，❌ 表示未接入。服务器简称取自扩展行情的 `Extended.ShortName`。查询行情时使用已接入市场的 SDK 简称。

| 市场 | 市场码 | 协议 | 状态 | SDK 简称 | 服务器简称 | `protocol` 常量 | 代码示例 |
|---|---:|---|:---:|---|---|---|---|
| 深圳证券交易所 | 0 | 标准 | ✅ | `sz` | — | `ExchangeSZ` | `sz.000001`、`sz.399001`<br>`sz.200012`、`sz.159915` |
| 上海证券交易所 | 1 | 标准 | ✅ | `sh` | — | `ExchangeSH` | `sh.600000`、`sh.000001` |
| 北京证券交易所 | 2 | 标准 | ✅ | `bj` | — | `ExchangeBJ` | `bj.920001`、`bj.899050` |
| 临时股 | 1 | 扩展 | ❌ | — | `TP` | — | — |
| 郑州期货期权 | 4 | 扩展 | ❌ | `czco` | `OZ` | `ExchangeCZCO` | — |
| 大连期货期权 | 5 | 扩展 | ❌ | `dceo` | `OD` | `ExchangeDCEO` | — |
| 上海期货期权 | 6 | 扩展 | ✅ | `shfo` | `OS` | `ExchangeSHFO` | `shfo.BR920TBL` |
| 中金所期权 | 7 | 扩展 | ✅ | `cffo` | `OJ` | `ExchangeCFFO` | `cffo.IO910669` |
| 上海个股期权 | 8 | 扩展 | ✅ | `sho` | `QQ` | `ExchangeSHO` | `sho.10013027` |
| 深圳个股期权 | 9 | 扩展 | ✅ | `szo` | `SQ` | `ExchangeSZO` | `szo.90008243` |
| 基本汇率 | 10 | 扩展 | ✅ | `fe` | `FE` | `ExchangeFE` | `fe.EURUSD` |
| 交叉汇率 | 11 | 扩展 | ✅ | `fx` | `FX` | `ExchangeFX` | `fx.EURCHF` |
| 国际指数 | 12 | 扩展 | ✅ | `wi` | `WI` | `ExchangeWI` | `wi.A_IXIC` |
| 纽约COMEX | 16 | 扩展 | ✅ | `co` | `CO` | `ExchangeCO` | `co.GC27G` |
| 纽约NYMEX | 17 | 扩展 | ✅ | `ny` | `NY` | `ExchangeNY` | `ny.CL27G` |
| 芝加哥CBOT | 18 | 扩展 | ✅ | `cb` | `CB` | `ExchangeCB` | `cb.ZS27H` |
| 香港金融期货 | 23 | 扩展 | ✅ | `pr` | `PR` | `ExchangePR` | `pr.HSI2612` |
| 香港金融期权 | 24 | 扩展 | ❌ | `pj` | `PJ` | `ExchangePJ` | — |
| 香港股票期货 | 25 | 扩展 | ✅ | `ph` | `PH` | `ExchangePH` | `ph.TCH2612` |
| 香港股票期权 | 26 | 扩展 | ❌ | `pq` | `PQ` | `ExchangePQ` | — |
| 港股指数 | 27 | 扩展 | ✅ | `hk` | `FH` | `ExchangeHI` | `hk.HSI`、`hk/index.HSI` |
| 郑州商品交易所 | 28 | 扩展 | ✅ | `czc` | `QZ` | `ExchangeCZC` | `czc.SR2609` |
| 大连商品交易所 | 29 | 扩展 | ✅ | `dce` | `QD` | `ExchangeDCE` | `dce.A2609` |
| 上海期货交易所<br>上海国际能源交易中心 | 30 | 扩展 | ✅ | `shf` | `QS` | `ExchangeSHF`<br>`ExchangeINE` | `shf.cu2609` |
| 香港主板 | 31 | 扩展 | ✅ | `hk` | `KH` | `ExchangeHK` | `hk/stock.00700` |
| 开放式基金净值 | 33 | 扩展 | ✅ | `of` | `FU` | `ExchangeOF` | `of.000001` |
| 货币型基金 | 34 | 扩展 | ✅ | `fb` | `FB` | `ExchangeFB` | `fb.005097` |
| 国内宏观指标 | 38 | 扩展 | ✅ | `hg` | `HG` | `ExchangeHG` | `hg.2_CPI` |
| 期货类指数 | 42 | 扩展 | ✅ | `qhz` | `TI` | `ExchangeQHZ` | `qhz.IMCI` |
| B股转H股 | 43 | 扩展 | ✅ | `hb` | `HB` | `ExchangeHB` | `hb.299883` |
| 新三板 | 44 | 扩展 | ✅ | `nq` | `SB` | `ExchangeNQ` | `nq.830899`、`nq/bshare.420008` |
| 上海黄金 | 46 | 扩展 | ✅ | `sge` | `SG` | `ExchangeSGE` | `sge.Au99.99` |
| 中国金融期货交易所 | 47 | 扩展 | ✅ | `cff` | `CZ` | `ExchangeCFF` | `cff.IF2609` |
| 香港创业板 | 48 | 扩展 | ✅ | `kg` | `KG` | `ExchangeKG` | `kg.08017` |
| 香港基金 | 49 | 扩展 | ✅ | `hk` | `KT` | `ExchangeHKFund` | `hk/fund.02800` |
| 国债预发行 | 54 | 扩展 | ❌ | `gy` | `GY` | `ExchangeGY` | — |
| 阳光私募基金 | 56 | 扩展 | ✅ | `ta` | `TA` | `ExchangeTA` | `ta.S20717` |
| 券商集合理财 | 57 | 扩展 | ✅ | `tb` | `TB` | `ExchangeTB` | `tb.880007` |
| 券商货币理财 | 58 | 扩展 | ✅ | `tc` | `TC` | `ExchangeTC` | `tc.940018` |
| 主力期货合约 | 60 | 扩展 | ❌ | `ma` | `MA` | `ExchangeMA` | — |
| 中证指数 | 62 | 扩展 | ✅ | `csi` | `ZZ` | `ExchangeCSI` | `csi.000300` |
| 广州套利期货 | 65 | 扩展 | ❌ | `eg` | `EG` | `ExchangeEG` | — |
| 广州期货交易所 | 66 | 扩展 | ✅ | `gfe` | `QG` | `ExchangeGFE` | `gfe.SI2609` |
| 广州期货期权 | 67 | 扩展 | ✅ | `gfeo` | `OG` | `ExchangeGFEO` | `gfeo.LC924ABL` |
| 风控指数（ETF 期权成交比） | 68 | 扩展 | ✅ | `tz` | `TZ` | `ExchangeTZ` | `tz.UV050` |
| 华证指数 | 69 | 扩展 | ✅ | `bz` | `BZ` | `ExchangeBZ` | `bz.999001` |
| 扩展板块指数 | 70 | 扩展 | ❌ | `uz` | `UZ` | `ExchangeUZ` | — |
| 德国股票 | 73 | 扩展 | ✅ | `de` | `DE` | `ExchangeDE` | `de.ADS` |
| 美股 | 74 | 扩展 | ✅ | `us` | `US` | `ExchangeUS` | `us.AAPL`、`us.BRK.B` |
| 新加坡股票 | 78 | 扩展 | ✅ | `se` | `SE` | `ExchangeSE` | `se.D05` |
| 债券类 | 90 | — | ❌ | `ib` | — | `ExchangeIB` | — |
| 资金市场 | 91 | 扩展 | ❌ | `fd` | `FD` | `ExchangeFD` | — |
| 港股暗盘 | 98 | 扩展 | ✅ | `ap` | `AP` | `ExchangeAP` | `ap.03917F`、`ap.03917H` |
| 代码镜像 | 100 | 扩展 | ❌ | `cm` | `CM` | `ExchangeCM` | — |
| 国证指数 | 102 | 扩展 | ✅ | `cni` | `GZ` | `ExchangeCNI` | `cni.980015` |
| 更多其它指数 | 105 | 扩展 | ✅ | `mz` | `MZ` | `ExchangeMZ` | `mz.000001` |

读取 `GetMarkets()` 时请同时使用 `Protocol` 和 `Market` 区分市场。标准行情的 `1` 是上海证券交易所（`sh`），扩展行情的 `1` 是临时股（`TP`）。`protocol.ExchangeSH` 只对应上海证券交易所。

通达信量化枚举把华证指数（`SSI`）列为 68。SDK 按扩展行情服务器的市场表查询，68 为风控指数（`tz`），69 为华证指数（`bz`），不接受 `ssi` 别名。

广期所商品期权可用 `c.GetCodeAll(protocol.ExchangeGFEO)` 查询名录。按 `Name` 查找合约，例如 `LC2702-C-100000`，再用该条目的 `Instrument.QueryCode()` 查询 K 线，例如 `c.GetKlineDay("gfeo.LC924ABL", 0, 5)`。成交量按手返回，周线及以上只精确到百手。

上期所商品期权可用 `c.GetCodeAll(protocol.ExchangeSHFO)` 查询名录。按 `Name` 查找合约，例如 `BR2702-C-19000`，再用该条目的 `Instrument.QueryCode()` 查询 K 线，例如 `c.GetKlineDay("shfo.BR920TBL", 0, 5)`。同一交易日内夜盘排在日盘之前，详见[行情单位](docs/unified-client.md#数据契约)。

中金所股指期权可用 `c.GetCodeAll(protocol.ExchangeCFFO)` 查询名录。按 `Name` 查找合约，例如 `IO2701-C-4000`，再用该条目的 `Instrument.QueryCode()` 查询 K 线，例如 `c.GetKlineDay("cffo.IO910669", 0, 5)`。日量可能包含盘后记录，详见[行情单位](docs/unified-client.md#数据契约)。

沪深期权分别用 `c.GetCodeAll(protocol.ExchangeSHO)` 和 `c.GetCodeAll(protocol.ExchangeSZO)` 查询名录。用名录中的八位合约编码查询 K 线，例如 `c.GetKlineDay("sho.10013027", 0, 5)`、`c.GetKlineDay("szo.90008243", 0, 5)`。成交量按张返回，周线及以上只精确到百张，见[行情单位](docs/unified-client.md#数据契约)。

开放式基金可用 `c.GetCodeAll(protocol.ExchangeOF)` 查询名录，用 `c.GetKlineDay("of.000001", 0, 5)` 查询单位净值。支持日、周、月、季、年线。

货币型基金可用 `c.GetCodeAll(protocol.ExchangeFB)` 查询名录，用 `c.GetKlineDay("fb.005097", 0, 5)` 查询七日年化收益率。返回值 `1.275` 表示 `1.275%`。支持日、周、月、季、年线，可能包含周末数据。

国内宏观指标可用 `c.GetCodeAll(protocol.ExchangeHG)` 查询名录。用 `c.GetKlineDay("hg.2_CPI", 0, 12)` 查询最近 12 期全国居民消费价格指数，`100.6` 表示同比上涨 0.6%。支持日、周、年线。月度指标的日线日期标记统计期末，不能据此判断发布日期。

上海黄金可用 `c.GetCodeAll(protocol.ExchangeSGE)` 查询名录，用 `c.GetKlineDay("sge.Au99.99", 0, 5)` 查询日线。合约代码区分大小写。成交量按千克返回，日线精度为 1 千克，周、月、季、年线精度为 100 千克。

阳光私募基金可用 `c.GetCodeAll(protocol.ExchangeTA)` 查询完整名录，用 `c.GetKlineDay("ta.S20717", 0, 5)` 查询最近 5 条单位净值。支持以 `S` 开头、由 1 至 4 位大写字母和其后数字组成的六位代码，例如 `S20717`、`SADR35`。提供日、周、月、季、年线，日线按实际净值日期返回。

券商集合理财可用 `c.GetCodeAll(protocol.ExchangeTB)` 查询名录，用 `c.GetKlineDay("tb.880007", 0, 5)` 查询单位净值。目前支持六位数字代码的日、周、月、季、年线。

券商货币理财可用 `c.GetCodeAll(protocol.ExchangeTC)` 查询名录，用 `c.GetKlineDay("tc.940018", 0, 5)` 查询七日年化收益率。`0.705` 表示 `0.705%`。支持六位数字代码的日、周、月、季、年线。日线可能包含周末，部分日期有[历史数据差异](docs/market-data-audit.md#2026-12-29-券商货币理财)。

风控指数可用 `c.GetCodeAll(protocol.ExchangeTZ)` 查询完整名录，目前仅支持 ETF 期权成交比的 K 线。例如 `c.GetKlineDay("tz.UV050", 0, 5)` 的收盘值为上证 50 ETF 期权当日认购成交量除以认沽成交量。成交量精度有限，请直接查日线获取日量，详见[校对记录](docs/market-data-audit.md#2026-12-29-风控指数)。

华证指数可用 `c.GetCodeAll(protocol.ExchangeBZ)` 查询名录，用 `c.GetKlineDay("bz.999001", 0, 5)` 查询日线。部分指数缺少交易日或只在尾盘更新量额，详见[校对记录](docs/market-data-audit.md#2026-12-29-华证指数)。

国证指数支持证券名录和 K 线，例如 `c.GetKlineDay("cni.980015", 0, 5)`。请使用市场 102 的名录代码。成交量精度随周期变化，见[行情单位](docs/unified-client.md#数据契约)。

更多其它指数（105）目前支持名录中的六位数字中证商品指数。用 `c.GetKlineDay("mz.000001", 0, 5)` 查询中证商品价格指数，收盘值为指数点位。支持日、周、月、季、年线，数据可能延迟，请检查返回日期。

香港金融期货和股票期货分别用 `c.GetCodeAll(protocol.ExchangePR)`、`c.GetCodeAll(protocol.ExchangePH)` 获取合约。支持 1/5/15/30/60 分钟线和日周月季年线，例如 `c.GetKlineMinute("pr.HSI2612", 0, 10)`。其中股票期货还支持一分钟区间查询。成交量按张返回，周线及以上只精确到百张。暂不支持报价、分时和分笔。香港金融期权和股票期权仅预留编号。

基本汇率和交叉汇率分别用 `c.GetCodeAll(protocol.ExchangeFE)`、`c.GetCodeAll(protocol.ExchangeFX)` 获取名录。可用 `c.GetQuote("fe.EURUSD", "fx.EURCHF")` 查询报价，或用 `c.GetKlineMinute("fe.USDCNH", 0, 10)` 查询一分钟线。请按名录名称确认报价方向和单位，例如 `fx.JPYHKD` 是每 100 日元对应的港元数。

COMEX、NYMEX、CBOT 分别使用 `ExchangeCO`、`ExchangeNY`、`ExchangeCB`。从名录选定合约后，按原大小写查询，例如 `c.GetKlineMinute("co.GC27G", 0, 10)`。支持 1/5/15/30/60 分钟、日周月季年线和一分钟区间查询。成交量按张返回，周线及以上精确到百张。行情可能延迟，跨午夜请保留返回顺序，详见[行情单位](docs/unified-client.md#数据契约)。

新三板、德国股票和新加坡股票支持 1/5/15/30/60 分钟线、日周月季年线和一分钟区间查询，例如 `c.GetKlineMinute("nq.830899", 0, 10)`、`c.GetKlineDay("de.ADS", 0, 5)`、`c.GetKlineWeek("se.D05", 0, 5)`。暂不支持报价、分时和分笔。德股分钟线按柏林时间返回，末根可能包含盘后交易。德股和新加坡分钟线不返回成交额，详见[行情单位](docs/unified-client.md#数据契约)。

香港创业板使用独立前缀 `kg`。用 `c.GetCodeAll(protocol.ExchangeKG)` 获取名录，用 `c.GetKlineMinute("kg.08017", 0, 10)` 查询最近 10 根一分钟线。代码保留前导零。

B股转H股使用 `c.GetCodeAll(protocol.ExchangeHB)` 名录中的六位代码，例如 `hb.299883`。查询时保留 `hb` 前缀。

港股暗盘用 `c.GetCodeAll(protocol.ExchangeAP)` 查询当期名录。保留五位数字和券商后缀，例如 `ap.03917F`（富途）和 `ap.03917H`（辉立）。两家分别成交，价格和数量可能不同。分钟线使用分页查询。

香港主板、香港基金和港股指数共用前缀 `hk`。用 `hk.00700`、`hk.02800` 等五位数字简写查询行情时，客户端根据证券归属选择市场码 `31` 或 `49`。期货示例请换成所需合约。

未接入的市场如有 SDK 简称，可用 `protocol.ParseExchange` 将其转为市场码。接入新市场的步骤见[添加市场](#添加市场)。

---

以下在线示例可分别放在快速开始的 `defer c.Close()` 之后，替换余下的查询代码。使用 `protocol` 的示例还需导入 `github.com/injoyai/tdx/v2/protocol`。

## 跨市场报价与证券列表

在一次调用中传入多个市场的代码，返回的报价与输入顺序一致。价格沿用各品种的原币种或报价单位，股票成交量以股计，可转债和期货以张计。

```go
quotes, err := c.GetQuote("sh.600000", "hk.00700", "us.AAPL")
if err != nil {
	panic(err)
}
for _, q := range quotes {
	fmt.Println(q.Instrument, "最新价", q.Price, "昨收", q.PreClose, "成交量", q.Volume)
}
```

按市场分页查询报价可用 `GetQuoteList`。港股股票、香港基金和中金所合约的 `ZongLiang` 分别以股、份、张计，`Amount` 为原币种成交额，无需再乘倍率。中金所同一页还可能包含 `cff.IF300` 等现货指数，成交量以股计，盘口为零。期货类指数（市场 42）的金额字段保留报文值。

查询指定市场的证券名称时，`GetCode` 从偏移量 0 开始分页。下面打印上海市场的前 20 条记录。

```go
page, err := c.GetCode(protocol.ExchangeSH, 0, 20)
if err != nil {
	panic(err)
}
for _, item := range page.List {
	fmt.Println(item.Instrument, item.Name)
}
```

只需要股票、指数或基金代码时，分别用 `GetStockCodeAll()`、`GetIndexCodeAll()` 或 `GetETFCodeAll()`。查询多个扩展市场的名录时，建议一次获取[完整品种表](docs/unified-client.md#扩展品种发现)后自行筛选。

## 历史 K 线

`GetKlineDay(code, start, count)` 从最新端偏移 `start` 根，单页可请求 1 到 800 根。换成分钟线或周线时，只需更换方法名。

| 查询目标 | 调用示例 |
|---|---|
| 最近 20 根一分钟线 | `c.GetKlineMinute("sz.000001", 0, 20)` |
| 最近 100 根五分钟线 | `c.GetKline5Minute("hk.00700", 0, 100)` |
| 跳过最近 5 根，取之前的 10 根日线 | `c.GetKlineDay("sh.000001", 5, 10)` |
| 全部可用周线 | `c.GetKlineWeekAll("us.AAPL")` |
| 指定日期区间的一分钟线，包含首尾两日 | `c.GetKlineRange("sz.000001", "20261008", "20261009")` |

**按日期读取日线**。例如，从最近一天向前读到 2026 年 10 月 1 日。停止条件命中的那根也会返回，下面的循环只打印起始日及之后的记录。

```go
const since = "2026-10-01"
days, err := c.GetKlineDayUntil("sz.000001", func(k tdx.Kline) bool {
	return k.Time <= since
})
if err != nil {
	panic(err)
}
for _, k := range days.List {
	if k.Time >= since {
		fmt.Println(k.Time, k.Close, k.Volume)
	}
}
```

日线及更长周期的时间格式为 `YYYY-MM-DD`，日内 K 线为 `YYYY-MM-DD HH:MM`。美股日内 K 线使用纽约当地时间，自动处理夏令时。`Amount` 为 `nil` 表示该周期的成交额不可用。详见[周期、分页与返回字段](docs/unified-client.md#查询接口)。

## 分时与分笔成交

画分时图用 `GetMinute(code)`，查看最新成交用 `GetTrade(code, 0, 30)`。查询历史数据时，交易日写成 `YYYYMMDD`。

```go
const date, code = "20261009", "sz.000001"
minutes, err := c.GetHistoryMinute(date, code)
if err != nil {
	panic(err)
}
fmt.Println("分时记录数", minutes.Count)

ticks, err := c.GetHistoryTradeDay(date, code)
if err != nil {
	panic(err)
}
for _, t := range ticks.List {
	if t.Price != nil {
		fmt.Println(t.Time, *t.Price, t.Volume)
	}
}
```

只取一页历史分笔可用 `c.GetHistoryTrade(date, code, 0, 30)`。服务器没有保留该交易日的日线时，历史分笔返回空列表。

**开盘集合竞价**　`GetCallAuction` 查询竞价快照。一分钟 K 线默认保留原生首分钟。如需单列 09:30 竞价，可将 09:31 首分钟和同日分笔传给 [`tdx.SplitAuction`](docs/unified-client.md#竞价拆分)。

## 板块与指数成分

`GetBlockDataWithIndex` 同时返回板块名称、成分和可匹配的板块指数代码。只取成分时用 `GetBlockData`，可省去额外的报表下载。

```go
blocks, err := c.GetBlockDataWithIndex(protocol.BlockFileGN)
if err != nil {
	panic(err)
}
for _, b := range blocks {
	fmt.Printf("%s  指数代码 %s  成分数 %d\n", b.Name, b.Index, len(b.Codes))
}
```

- **概念、地域与风格**　概念板块用 `protocol.BlockFileGN`，地域与风格用 `protocol.BlockFileFG`。
- **沪深 300**　用 `c.GetBlockData(protocol.BlockFileZS)` 获取指数板块列表。
- **中证 500、1000、2000 等大型指数**　普通板块文件每个板块最多容纳 400 个成分，这些指数用 `GetSpBlock` 查询。

```go
indexes, err := c.GetSpBlock()
if err != nil {
	panic(err)
}
if b := protocol.SpBlockByName(indexes, "中证2000"); b != nil {
	fmt.Println(b.Name, len(b.Codes), b.Codes)
}
```

成分代码共七位，首位表示市场（0 深圳、1 上海、2 北京），后六位是证券代码。详见[板块与指数示例](docs/queries.md#板块与指数成分)。

## 本地计算

通达信提供原始行情和股本变迁记录。取得数据后，SDK 在本地计算复权价格和技术指标。

- **日线复权**　使用 `protocol.ApplyQFQ` 计算前复权价格，使用 `protocol.ApplyHFQ` 计算后复权价格。
- **技术指标**　`protocol.Klines` 提供 `MA`、`EMA`、`MACD`、`RSI`、`BOLL` 和 `VWAP` 方法。

下面用同一只股票的日线和除权除息记录计算前复权、后复权价格，再用前复权收盘价计算 5 日和 20 日均线。

```go
const code = "sh.600519"
days, err := c.GetKlineDayAll(code)
if err != nil {
	panic(err)
}
ks, err := days.Klines()
if err != nil {
	panic(err)
}
gb, err := c.GetGbbq(code)
if err != nil {
	panic(err)
}

var events protocol.XRXDs
for _, row := range gb.List {
	if row.IsXRXD() {
		events = append(events, row.XRXD())
	}
}
factors := events.Pre(ks).Factors()
qfq := protocol.ApplyQFQ(ks, factors)
hfq := protocol.ApplyHFQ(ks, factors)
for i, k := range ks {
	fmt.Printf("%s 原价 %.2f  前复权 %.2f  后复权 %.2f\n",
		k.Time.Format("2006-01-02"), k.Close, qfq[i].Close, hfq[i].Close)
}
if len(qfq) >= 20 {
	fmt.Printf("MA5 %.2f  MA20 %.2f\n", qfq.MA(5), qfq.MA(20))
}
```

上例的复权价格四舍五入到分。ETF 回测或指标计算需要保留更多小数时，可改用 `protocol.ApplyQFQFull(ks, factors)` 和 `protocol.ApplyHFQFull(ks, factors)`，直接使用 `float64` 计算结果。

复权保留成交量和成交额。行情和协议解码结果中，股票用股、ETF 用份、可转债和期货用张。标准分笔的成交额读 `Trade.Amount`，指数分笔只提供金额，成交量为 0。计算 `VWAP()` 或写入通达信文件时直接使用返回值，无需换算为手。另见[复权算法](docs/gbbq_除权除息与复权算法.md)和[原始股本文件](docs/queries.md#原始股本文件)。

## 财务与 F10 公司资料

`GetFinanceInfo` 返回股本、股东户数、净利润等信息。用 `GetF10` 选择公司概况后，通过 `f.Profile` 读取公司资料。

```go
const code = "sh.600000"
fi, err := c.GetFinanceInfo(code)
if err != nil {
	panic(err)
}
fmt.Printf("总股本 %.0f 股  股东 %.0f 户  归母净利润 %.2f 元\n",
	fi.ZongGuBen, fi.GuDongRenShu, fi.JingLiRun)

f, err := c.GetF10(code, protocol.F10CategoryProfile)
if err != nil {
	panic(err)
}
p := f.Profile
fmt.Println(p.CompanyName, p.MainBusiness, p.ListingDate)
if p.IssuePrice != nil {
	fmt.Printf("发行价 %.2f 元\n", *p.IssuePrice)
}
```

公司概况中的发行量以股计，金额以元计，未披露的数值为 `nil`。使用 `protocol.F10Category` 开头的常量可选择一个或多个[分类](docs/queries.md#结构化-f10)。`GetF10` 将它们放在同一个 `*protocol.F10` 中，未读取的分类字段为 `nil`。不传分类时，`c.GetF10(code)` 按目录逐项请求全部正文。

```go
f, err = c.GetF10(code, protocol.F10CategoryShareholders, protocol.F10CategoryFinancing)
if err != nil {
	panic(err)
}
for _, row := range f.Shareholders.Counts {
	fmt.Println(row.Date, row.Count, row.Change)
}
for _, row := range f.Financing.Dividends {
	fmt.Println(row.Period, row.Plan, row.ExDate)
}
```

查询全市场行业归属用 `c.GetTdxHy()`，其中 `TdxHy` 是通达信行业代码，`SwHy` 是申万行业代码。

查询[历史财报与股本结构](docs/queries.md#历史财报与股本结构)时，导入 `github.com/injoyai/tdx/v2/lib/f10`，直接调用 `f10.GetIncome("sh.600519")` 等函数。它们通过 HTTP 查询，无需创建行情客户端。

需要批量读取历史财报、总市值、股息率或融资融券数据时，使用 [lib/finance](docs/finance.md)。支持 HTTPS 按需读取、完整下载和独立解析本地 ZIP、DAT 文件。

## 个股统计与盘后报表

`GetTdxStat()` 和 `GetTdxStat2()` 返回的记录可能来自不同交易日。按日汇总时，只选取 `Date` 与目标交易日（`YYYYMMDD`）相同的记录，跳过日期为空的行。

例如，从全市场统计中取出沪市浦发银行的市盈率、股息率和近 5 日涨跌幅。

```go
stats, err := c.GetTdxStat()
if err != nil {
	panic(err)
}
for _, s := range stats {
	if s.Market == uint8(protocol.ExchangeSH) && s.Code == "600000" {
		fmt.Printf("%s  滚动市盈率 %.2f  股息率 %.2f%%  5日涨跌幅 %.2f%%\n",
			s.Date, s.PETTM, s.DivYield, s.Chg5)
	}
}
```

| 需要的数据 | 调用方式 |
|---|---|
| 资金流向与板块归属 | `c.GetTdxStat2()` 的 `Amount` 为该行数据日成交额，`AmountPrev` 为前一交易日成交额，单位均为元。用 `protocol.StockBlockIndex` 按股票代码索引板块 |
| 新股名称、申购日期与发行价 | `c.GetXgsg()` |
| 板块名称与指数代码、概念简称与全称 | `c.GetTdxZs()`、`c.GetTdxBk()` |
| 原始报表压缩包 | `c.GetReportFile("zhb.zip")` |
| 解压后的报表文件 | `c.GetZHBFiles()`，按文件名读取内容 |

完整示例见[盘后报表与个股统计](docs/queries.md#盘后报表与个股统计)。

## 本地行情文件

从官网下载的日线 ZIP 或其中的单个 `.day` 文件，请使用 [lib/history](docs/history.md) 按品种转换单位。官网包中的 ETF 和可转债价格精度与 `local.ReadDay` 使用的整数分格式不同。

已用通达信客户端下载历史数据时，可以离线读取 `vipdoc` 下的文件。导入 `github.com/injoyai/tdx/v2/extend/local`，将示例路径替换为包含 `vipdoc` 的安装目录。

```go
ks, err := local.ReadDay("C:/通达信", "sz000001")
if err != nil {
	panic(err)
}
if len(ks) >= 20 {
	fmt.Println("最近 20 根日线收盘均价", ks.MA(20))
}
```

| 文件 | 读取 | 编码 |
|---|---|---|
| 日线 `.day` | `local.ReadDay` | `local.WriteDay` |
| 一分钟线 `.lc1` | `local.ReadMinute1` | `local.WriteMinute1` |
| 五分钟线 `.lc5` | `local.ReadMinute5` | `local.WriteMinute5` |

写入方法只返回字节，由调用方决定保存位置。另见[本地文件与第三方数据源](extend/README.md)。

## 🌐 行情服务器与连接设置

| 使用场景 | 连接方式 | 默认端口 |
|---|---|---|
| 跨市场查询 | `tdx.NewClient()` 自动选择服务 | 按市场选择 |
| 只查沪深北行情 | `tdx.DialDefault()` 或 `tdx.Dial(addr)` | 7709 |
| 只查港股、美股、期货等扩展行情 | `tdx.DialExDefault()` 或 `tdx.DialEx(addr)` | 7727 |

遇到连接超时，可查看[服务器列表与指定地址示例](docs/servers.md)。需要限制整次查询的耗时可用 [`tdx.WithContext`](docs/unified-client.md#使用)，诊断连接问题可开启[调试日志](docs/unified-client.md#日志)。

## 添加市场

如果扩展行情服务器（7727）提供了 SDK 尚未内置的市场，且日线和一分钟线沿用现有报文格式，可以在应用启动时注册，无需修改 SDK。

1. **确认市场编号和代码。** 用 `c.GetMarkets()` 查看服务器返回的市场编号，用 [`c.GetInstruments()`](docs/unified-client.md#扩展品种发现) 核对该市场的证券代码。市场出现在列表中，并不保证服务器提供所需周期的数据。
2. **定义并注册市场。** `Key` 是查询前缀，`Exchange` 是协议市场编号，二者都不能与已注册市场冲突。`CodePattern` 匹配点号后的完整代码，保留大小写。每个进程只需注册一次。
3. **先验证代码解析，再查询行情。** 下面的程序可以离线运行。`demoex`、编号 `249` 和代码 `Aa12` 仅用于演示。

```go
package main

import (
	"fmt"

	"github.com/injoyai/tdx/v2/protocol"
)

func main() {
	m, err := protocol.NewMarket(protocol.MarketDef{
		Key:         "demoex",
		Exchange:    249,
		CodePattern: "[A-Z][a-z][0-9]{2}",
		Security:    protocol.SecurityStock,
	})
	if err != nil {
		panic(err)
	}
	if err := protocol.Register(m); err != nil {
		panic(err)
	}

	i, err := protocol.ParseInstrument("demoex.Aa12")
	if err != nil {
		panic(err)
	}
	fmt.Printf("市场编号 %d，证券代码 %s\n", i.Exchange, i.Code)
}
```

程序应输出 `市场编号 249，证券代码 Aa12`。接入真实市场时，替换示例中的市场定义和证券代码。注册成功后，在同一进程中用[快速开始](#快速开始)里的客户端调用 `c.GetKlineDay(code, 0, 20)` 或 `c.GetKlineMinute(code, 0, 20)`，其中 `code` 按 `市场.代码` 填写。

示例只配置了 K 线价格。确认单位后，可用 `DayVolumeScale` 和 `MinuteVolumeScale` 分别设置日线和分钟线的成交量倍率。两个周期的成交额倍率相同时可用 `AmountScale`。未设置倍率的量额字段不可用。

接入标准行情（7709）、同一市场下的多个品类，或需要支持报价和分笔时，可实现 `protocol.Market`，将同一市场的品类对象一次传给 `protocol.Register`。详见[市场注册示例与行情规则](docs/unified-client.md#注册行情市场)。

---

## ⚠️ 免责声明

1. 本项目仅供 **学习、研究和技术交流** 使用，禁止用于任何商业或非法用途。
2. 使用本项目产生的任何数据、损失或法律责任，作者 **不承担任何责任**。
3. 对第三方服务器或服务的访问，用户需自行遵守相关法律法规及服务协议。
4. 请勿将本项目用于侵犯他人权益或违反监管规定的行为。

## 📄 许可证

[MIT License](LICENSE)
