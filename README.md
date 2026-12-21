# 通达信行情 Go SDK

[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org) [![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

用一个 Go 客户端查询沪深北、港股、美股和期货的报价、K 线、分时与分笔成交。还可以查询板块成分、财务资料和除权除息记录，计算复权日线，读写通达信本地行情文件。

## 快速开始

需要 Go 1.25 或更高版本。在线查询需要能连接通达信行情服务器。

在已有 Go Modules 项目中安装 SDK。新项目请先运行 `go mod init example.com/quotes`。

```sh
go get github.com/injoyai/tdx/v2@latest
```

将下面的代码保存为 `main.go`，运行 `go run main.go`。程序会打印两只股票的证券代码、最新价和成交量，以及上证指数最近 5 根日线的日期和收盘价。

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
		fmt.Println(q.Instrument, q.Price, q.Volume)
	}

	bars, err := c.GetKlineDay("sh.000001", 0, 5)
	if err != nil {
		panic(err)
	}
	for _, k := range bars.List {
		fmt.Println(k.Time, k.Close)
	}
}
```

`NewClient` 在首次查询时连接服务器，按证券代码自动选择行情服务。示例关闭了自动重连。查询港股时，可在同一个客户端上调用 `c.GetKlineDay("hk.00700", 0, 5)`。

## 证券代码怎么写

推荐使用 `市场.代码`。**`000001` 表示深圳股票，查询上证指数请写 `sh.000001`。**

| 市场或品种 | 示例 |
|---|---|
| 沪深北 A 股 | `sh.600000`、`sz.000001`、`bj.920001` |
| 指数、基金、可转债 | `sh.000001`、`bj.899050`、`sz.159915`、`sh.110075` |
| 港股、港股指数 | `hk.00700`、`hk.HSI` |
| 美股 | `us.AAPL`、`us.BRK.B` |
| 期货 | `cff.IF2609`、`shf.cu2609`，查询时请换成所需合约 |

市场前缀不区分大小写。沪深北可以省略点，如 `SH600000`。A 股还可只写六位数字，B 股须带市场前缀，如 `sh.900901`。更多写法见[代码与市场](docs/unified-client.md#代码与市场)。

## 常用查询

| 想查什么 | 调用示例 |
|---|---|
| 最新价和五档买卖盘 | `c.GetQuote("sh.600000", "hk.00700")` |
| 最近 20 根一分钟 K 线 | `c.GetKlineMinute("sz.000001", 0, 20)` |
| 全部可用日线 | `c.GetKlineDayAll("sh.600000")` |
| 当日分时和最近 30 笔成交 | `c.GetMinute("sz.000001")`、`c.GetTrade("sz.000001", 0, 30)` |
| 指定日期的分时和全天分笔 | `c.GetHistoryMinute("20261009", "sz.000001")`、`c.GetHistoryTradeDay("20261009", "sz.000001")` |
| 沪深北股票代码 | `c.GetStockCodeAll()` |
| 集合竞价 | `c.GetCallAuction("sh.600000")` |

- **分页**　`GetKlineDay(code, 0, 5)` 从最新一根开始，最多取 5 根。单页可请求 1 到 800 根，实际数量取决于服务器保留的数据。按日期停止可用 `GetKlineDayUntil`。
- **价格和数量**　价格沿用品种的原币种或报价单位。股票成交量和五档数量以股计，可转债和期货以张计。K 线的 `Amount` 为 `nil` 时表示成交额不可用。
- **时间**　日线及更长周期返回日期，日内 K 线返回日期和时分。美股日内 K 线使用纽约当地时间，自动处理夏令时。

## 更多用法

- [可运行示例](examples/README.md) · [查询接口与分页](docs/unified-client.md#查询接口) · [跨市场查询](docs/queries.md#扩展行情)
- [板块与指数成分](docs/queries.md#板块与指数成分) · [股本变迁与复权](docs/queries.md#股本变迁与复权) · [财务与公司资料](docs/queries.md#财务与公司资料) · [盘后报表与个股统计](docs/queries.md#盘后报表与个股统计)
- [本地行情文件和第三方数据源](extend/README.md) · [连接设置](docs/servers.md) · [超时与取消](docs/unified-client.md#使用) · [日志配置](docs/unified-client.md#日志)
- 从 v1 升级时，根包和子包的导入路径都要加上 `/v2`，详见 [v2 迁移指南](docs/v2-migration.md)。

## 免责声明

1. 本项目仅供 **学习、研究和技术交流** 使用，禁止用于任何商业或非法用途。
2. 使用本项目产生的任何数据、损失或法律责任，作者 **不承担任何责任**。
3. 对第三方服务器或服务的访问，用户需自行遵守相关法律法规及服务协议。
4. 请勿将本项目用于侵犯他人权益或违反监管规定的行为。

## 许可证

[MIT License](LICENSE)
