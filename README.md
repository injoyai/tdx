# 📈 通达信协议解析

[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)](https://golang.org)

[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

`github.com/injoyai/tdx/v2` 提供通达信行情查询、协议解析和行情计算。行情同步、持久化、CSV 导出和 HTTP 服务已移至独立模块 `github.com/injoyai/tdx-pull`，见[导入路径迁移](docs/v2-migration.md#独立模块-tdx-pull)。

## 📚 参考资源

- [`gotdx`](https://github.com/bensema/gotdx)
- [`mootdx`](https://github.com/mootdx/mootdx)
- [`tdx2db`](https://github.com/jing2uo/tdx2db)
- [`niexq-tdx`](https://github.com/niexqc/niexq-tdx)

---

## 🛠 功能列表 & 完成情况

| 功能             | 状态    | 主要方法                                            |
|----------------|-------|-------------------------------------------------|
| 盘口(5档报价)       | ✅ 已完成 | `GetQuote`                                      |
| 代码数量/列表        | ✅ 已完成 | `GetCount` `GetCode` `GetCodeAll`               |
| 分时图 / 历史分时图    | ✅ 已完成 | `GetMinute` `GetHistoryMinute`                  |
| 分时成交 / 历史分时成交  | ✅ 已完成 | `GetTrade` `GetHistoryTrade`                    |
| K线 / 历史K线 / 指数 | ✅ 已完成 | `GetKline*`（自动识别指数）                         |
| 股本变迁(除权除息)     | ✅ 已完成 | `GetGbbq` `GetGbbqAll`                          |
| 前/后复权(对齐通达信)   | ✅ 已完成 | `protocol.ApplyQFQ` `protocol.ApplyHFQ`     |
| 集合竞价           | ✅ 已完成 | `GetCallAuction`                               |
| 财务信息           | ✅ 已完成 | `GetFinanceInfo`                               |
| F10 公司资料       | ✅ 已完成 | `GetCompanyCategory` `GetCompanyContent`        |
| 板块成分(地域/概念/指数) | ✅ 已完成 | `GetBlockData` `GetBlockDataWithIndex`          |
| 大型指数成分(中证2000等) | ✅ 已完成 | `GetSpBlock`                                    |
| 行业归属(通达信/申万)   | ✅ 已完成 | `GetTdxHy`                                      |
| 报表/配置文件下载      | ✅ 已完成 | `GetReportFile` `GetZHBFiles`                   |
| 板块指数代码(id)映射   | ✅ 已完成 | `GetTdxZs` `GetTdxBk`                           |
| 个股统计 / 资金流向    | ✅ 已完成 | `GetTdxStat` `GetTdxStat2`                      |
| 新股申购           | ✅ 已完成 | `GetXgsg`                                       |
| 扩展行情(期货/港股/外盘) | ✅ 已完成 | `GetQuote` `GetKline` `GetTrade` 等     |

---

## 🚀 快速开始

[示例](examples/README.md)包含实时报价、代码列表和跨市场 K 线查询。

日志使用标准库 `log/slog`，支持应用统一配置或通过 `WithLogger` 为连接单独设置，见 [日志说明](docs/unified-client.md#日志)。

本地行情文件读写使用 `extend/local`，第三方数据源使用 `extend/spider`。详见[扩展功能](extend/README.md)。

处理原始股本文件时，导入 `github.com/injoyai/tdx/v2/lib/gbbq`，调用 `gbbq.DownloadAndDecode(dir)` 下载、解压并解密。已有解压后的文件时，将文件内容传给 `gbbq.Decode`。查询证券股本事件请用 `Client.GetGbbq`。

`gbbq.Download(dir)` 和 `gbbq.DownloadAndDecode(dir)` 在替换缓存前检查 ZIP 根目录的 `gbbq` 文件和所有目标路径。解压、解码失败或目标路径冲突时保留原缓存。替换已有普通文件时沿用其权限。替换中途失败时会尝试恢复已改动的文件，若恢复也失败则保留备份并返回错误。

跨市场行情可只创建一个业务对象，自动路由标准和扩展连接：

证券代码使用市场简称或完整市场键，如 `SH.600000`、`sh/stock.600000`、`hk/index.HSI`、`us.BRK.B`。市场键不区分大小写，规范输出使用小写。指定品种时会校验分类。

沪深北可省略点，如 `SH600000`、`sz000001`、`bj899050`。**A 股还可直接输入六位数字**，例如 `600000`、`000001`、`920000`。其中 `000001` 表示深圳股票，查询上证指数请用 `sh.000001`。B 股须带市场，如 `sh.900901`、`sz200012` 或 `sz/bshare.200012`。见[证券代码格式](docs/v2-migration.md#证券代码格式)。

```go
c := tdx.NewClient(tdx.WithRedial(false)) // 首次查询才联网
defer c.Close()

a, err := c.GetKlineDay("sz.000001", 0, 100)
if err != nil { panic(err) }
h, err := c.GetKlineDay("hk.00700", 0, 100)
if err != nil { panic(err) }
f, err := c.GetKlineDay("cff.IF2609", 0, 100)
if err != nil { panic(err) }
_ = a; _ = h; _ = f
```

`NewClient()` 返回统一业务接口 `Client`（默认实现为 `*MarketClient`），按市场自动选择标准或扩展连接，统一报价、K 线、分时、分笔、代码列表和市场数量，并提供标准财务、F10、除权及报表入口。返回价格使用品种原币种/报价单位，成交量及五档买卖量使用最小单位（股票为股、期货为张），不再返回 `VolumeUnit`。沪深北未匹配品种规则的代码仍会出现在证券列表中。需要换算成交量却缺少倍率时，行情查询返回错误。使用方法和支持边界见 [统一 Client](docs/unified-client.md)，可运行示例见 [GetKline](examples/GetKline/main.go)。

只用一种协议时，`DialDefault()` 返回 `*StConn`，实现 `StClient`。`DialExDefault()` 返回 `*ExConn`，实现 `ExClient`。两种连接查询报价、K 线、分时和分笔的方法相同，通用函数可接收 `CommonClient`。连接池按工厂的返回类型借出客户端，旧代码的调整见[迁移指南](docs/v2-migration.md#client-接口与单协议连接)。

当前 Go 模块为 `github.com/injoyai/tdx/v2`。从 v1 升级时，调用方需要将根包和所有子包的 import 路径同步改为 `/v2` 路径，例如 `github.com/injoyai/tdx/v2/protocol`。包名仍为 `tdx`，源码继续放在仓库根目录。参见 [Go 主版本升级规则](https://go.dev/doc/modules/major-version)。

K 线 `Time` 在日及更长周期返回日期，日内周期返回日期时分。美股日内 K 线使用纽约当地时间，自动处理夏令时。详见[时间说明](docs/v2-migration.md#源时间交易日与真实时刻)。

```go
package main

import (
	"fmt"
	"github.com/injoyai/tdx/v2"
)

func main() {
	// 连接服务器，输出连接日志，支持断线重连
	c, err := tdx.Dial("124.71.187.122:7709", tdx.WithDebug(), tdx.WithRedial())
	if err != nil {
		panic(err)
	}

	// 获取行情
	resp, err := c.GetQuote("sz.000001", "sh.600008")
	if err != nil {
		panic(err)
	}

	for _, v := range resp {
		fmt.Printf("%#v\n", v)
	}

	<-c.Done()
}
```

---

## 📦 板块与板块指数代码(id)

板块成分文件(`block_*.dat`)本身**不含板块指数代码(id)**，id 映射在 `tdxzs.cfg`(全称)，而成分文件用简称，二者经 `tdxbk.cfg`(简称↔全称) 桥接。`GetBlockDataWithIndex` 自动完成关联(命中率约 100%)。

```go
c, _ := tdx.DialDefault()
defer c.Close()

// 板块成分 + 板块指数代码(id)。file 可选: protocol.BlockFileGN(概念)/FG(地域风格)/ZS(指数)
blocks, _ := c.GetBlockDataWithIndex(protocol.BlockFileGN)
for _, b := range blocks {
	fmt.Printf("板块=%s id=%s 类型=%d 成分数=%d\n", b.Name, b.Index, b.Type, len(b.Codes))
}

// 仅成分(无 id, 不额外下载 zhb.zip)
plain, _ := c.GetBlockData(protocol.BlockFileGN)
_ = plain
```

### 大型指数成分(中证2000/1000/500/A500/国证2000)

`block_zs.dat` 单板块成分上限 400，装不下中证2000/1000/500 等大型指数，服务端把它们放在文本文件 `spblock.dat`（无上限），用 `GetSpBlock` 获取。

> **沪深300** 例外：仍在 `block_zs.dat`，用 `GetBlockData(protocol.BlockFileZS)` 取（成分 300）。

```go
// 专业板块: 中证2000/中证1000/中证500/中证A500/国证2000/深证成指 等
sp, _ := c.GetSpBlock()
for _, b := range sp {
	fmt.Printf("板块=%s 成分数=%d\n", b.Name, len(b.Codes)) // Codes 7字符: 市场(0深/1沪/2北)+代码
}

// 按名取中证2000成分
if b := protocol.SpBlockByName(sp, "中证2000"); b != nil {
	fmt.Printf("中证2000 成分数=%d\n", len(b.Codes)) // 2000
}
```

---

## 🔁 复权日线 (前复权 / 后复权, 对齐通达信)

复权基于股本变迁(gbbq)的除权除息事件做**仿射变换** `price_adj = QFQMul × price_raw + QFQAdd`，
结果**四舍五入到分(2 位小数)，与电脑端通达信桌面端逐日对齐**(含配股、大比例送转、股改停牌复合事件均已实盘核验)。
成交量和成交额保持原值。使用同一证券的股本变迁和日线计算复权因子。

```go
code := "sh.600519"
gb, err := c.GetGbbq(code)
if err != nil { return err }
resp, err := c.GetKlineDayAll(code)
if err != nil { return err }
ks, err := resp.Klines()
if err != nil { return err }

var events protocol.XRXDs
for _, row := range gb.List {
    if row.IsXRXD() {
        events = append(events, row.XRXD())
    }
}
fs := events.Pre(ks).Factors()
qfq := protocol.ApplyQFQ(ks, fs)
hfq := protocol.ApplyHFQ(ks, fs)
_, _ = qfq, hfq
```

> 行情价格统一使用 `float64`，标准协议模型的价格及成交额单位为元；跨市场业务结果使用证券原币种/报价单位，不做汇率换算。协议和文件中的整数尺度仅在读写边界转换。旧 `protocol.Price`、`Yuan` 及价格转换方法已移除，详见 [价格迁移说明](docs/v2-migration.md#价格统一为-float64)。
> 事件与复权因子的计算方式见[复权算法](docs/gbbq_除权除息与复权算法.md)。

---

## 🏢 财务 / F10 公司资料 / 行业归属

```go
c, _ := tdx.DialDefault()
defer c.Close()

code := "sh.600000"
// 财务/基本面: 流通股本/总股本/上市日期/股东户数/净利润等
if fi, err := c.GetFinanceInfo(code); err == nil {
    fmt.Println(fi.LiuTongGuBen, fi.ZongGuBen, fi.GuDongRenShu, fi.JingLiRun)
}

// F10 公司资料: 先取分类, 再读正文
if cats, err := c.GetCompanyCategory(code); err == nil && len(cats) > 0 {
    cat := cats[0]
    content, _ := c.GetCompanyContent(code, cat.Filename, cat.Start, cat.Length)
    _ = content
}

// 行业归属(通达信新行业 T + 申万行业 X), 全市场
hy, _ := c.GetTdxHy()
for _, v := range hy { _ = v.TdxHy; _ = v.SwHy }
```

---

## 🗄 报表/配置数据 (zhb.zip)

通达信板块/配置文件以 `zhb.zip` 总包经 report file 协议(0x06B9)整体下发，含 44 个文件(tdxzs.cfg/tdxbk.cfg/incon.dat/tdxstat.cfg 等)。

```go
// 任意报表文件原始字节(无需预查大小, 自动分块拉取)
raw, _ := c.GetReportFile("zhb.zip")

// 下载 zhb.zip 并解压 → 文件名→原始字节
files, _ := c.GetZHBFiles()
for name := range files { fmt.Println(name) }

// 板块名↔指数代码(id)   /   概念简称↔全称
zs, _ := c.GetTdxZs()   // []*protocol.TdxZs{Name, Code(880xxx), Type, ...}
bk, _ := c.GetTdxBk()   // []*protocol.TdxBk{Short, Full}
_ = zs; _ = bk
```

---

## 📊 个股统计 / 资金流向 / 新股申购

来自 `zhb.zip` 的全市场逐股数据。`tdxstat.cfg` 字段经 10 只大市值股对照实盘核验(见 `protocol/model_stat.go` 命中率注释)，未核验字段保留在 `Fields`。

```go
// 个股综合统计: 市盈TTM/静态市盈/股息率/涨跌幅/连涨连跌天数/区间涨跌幅(5/10/20/60日/YTD, 均已核验)
stat, _ := c.GetTdxStat()
for _, s := range stat {
	fmt.Printf("%s PE_TTM=%.2f 静PE=%.2f 股息=%.2f%% 连涨跌=%d 5日=%.2f%% 20日=%.2f%% YTD=%.2f%%\n",
		s.Code, s.PETTM, s.PEStatic, s.DivYield, s.TrendDays, s.Chg5, s.Chg20, s.ChgYTD)
}

// 资金流向 + 板块归属(股→板块id 反向映射)
stat2, _ := c.GetTdxStat2()
s2b := protocol.StockBlockIndex(stat2) // map[证券代码]板块指数代码
_ = s2b

// 新股申购
xgsg, _ := c.GetXgsg()
for _, x := range xgsg {
	fmt.Printf("%s %s 申购日=%s 发行价=%.3f\n", x.Code, x.Name, x.Date, x.IssuePrice)
}
```

---

## 🌍 扩展行情 TdxExHq (期货 / 港股 / 外盘, 端口 7727)

扩展行情走独立服务(端口 7727)。`NewClient()` 自动管理两类连接；`DialEx*` 返回绑定扩展协议的单连接，业务查询同样使用 `Get*`。

```go
ex, err := tdx.DialExDefault() // 或 DialEx(addr) / DialExHosts(hosts)
if err != nil { panic(err) }
defer ex.Close()

markets, _ := ex.GetMarkets()                       // 市场代码表
n, _ := ex.GetCount(protocol.ExchangeHK)                               // 指定市场品种数量
insts, _ := ex.GetCode(protocol.ExchangeHK, 0, 100)               // 指定市场代码分页
q, _ := ex.GetQuote("hk.00700")                   // 单品种五档行情
bars, _ := ex.GetKline(protocol.TypeKlineDay, "hk.00700", 0, 20) // K线
ticks, _ := ex.GetTrade("hk.00700", 0, 30)        // 分笔成交
rangeBars, _ := ex.GetKlineRange("hk.00700", "20261009", "20261009") // 一分钟区间
_ = markets; _ = n; _ = insts; _ = q; _ = bars; _ = ticks; _ = rangeBars
```

---

## 🌐 服务器列表 (端口 7709)

`Hosts`、`ExHosts` 及地域子列表使用 `Addrs`（底层为 `[]string`），统一存储 `IP:端口`，可直接传给 `NewHostDial`、`NewRandomDial` 或 `NewRangeDial`，无需再拼接端口。通用 `New*Dial` 只使用传入的完整地址，空列表报错，不自动选择默认地址；每个地址的建连超时为 5 秒。协议入口仍兼容裸 IPv4/IPv6：`Dial` / `DialHosts*` 默认补 `7709`，`DialEx` / `DialExHosts` 默认补 `7727`；空标准/扩展列表分别使用 `Hosts` / `ExHosts`。完整 IPv6 地址使用 `[IPv6]:端口`。

`Addrs.Sort(timeout...)` 对地址列表进行 TCP 测速，按连接耗时返回新的 `Addrs`，不修改输入或默认列表。标准行情使用 `tdx.Hosts.Sort()`，扩展行情使用 `tdx.ExHosts.Sort()`；自定义列表使用 `tdx.Addrs(hosts).Sort()`。需要更新默认列表时显式赋值，例如 `tdx.Hosts = tdx.Hosts.Sort()`。地址须包含端口，空输入返回空列表；超时是整轮测速的时间上限（默认一秒）。测速仅检查 TCP 建连，不验证行情协议。

最近测试时间：**2026-10-13 16:54–16:55（北京时间）**，标准行情 41 个地址、扩展行情 16 个地址均通过 TCP 连通性测试；尚未验证行情握手和查询。

### 🏙 上海

| IP              | 测试时间       | 运营商 | 结果 |
|-----------------|------------|-----|----|
| 124.71.187.122  | 2026-10-13 | 华为  | ✅️ |
| 122.51.120.217  | 2026-10-13 | 腾讯  | ✅️ |
| 111.229.247.189 | 2026-10-13 | 腾讯  | ✅️ |
| 122.51.232.182   | 2026-10-13 | 腾讯  | ✅️ |
| 118.25.98.114   | 2026-10-13 | 腾讯  | ✅️ |
| 124.70.199.56  | 2026-10-13 | 华为  | ✅️ |
| 121.36.225.169   | 2026-10-13 | 华为  | ✅️ |
| 123.60.70.228   | 2026-10-13 | 华为  | ✅️ |
| 123.60.73.44    | 2026-10-13 | 华为  | ✅️ |
| 124.70.133.119  | 2026-10-13 | 华为  | ✅️ |
| 124.71.187.72   | 2026-10-13 | 华为  | ✅️ |
| 123.60.84.66    | 2026-10-13 | 华为  | ✅️ |
|124.223.163.242| 2026-10-13 |腾讯云| ✅️ |
|150.158.160.2|2026-10-13|腾讯云| ✅️ |
|101.35.121.35|2026-10-13|腾讯云| ✅️ |
|111.231.113.208|2026-10-13|腾讯云| ✅️ |

### 🏙 北京

| IP             | 测试时间       | 运营商 | 结果 |
|----------------|------------|-----|----|
| 62.234.50.143  | 2026-10-13 | 腾讯云  | ✅️ |
| 81.70.151.186  | 2026-10-13 | 腾讯云  | ✅️ |
| 101.42.240.54  | 2026-10-13 | 腾讯云  | ✅️ |
| 101.43.159.194  | 2026-10-13 | 腾讯云  | ✅️ |
| 120.53.8.251 | 2026-10-13 | 腾讯云  | ✅️ |
| 152.136.191.169  | 2026-10-13 | 腾讯云  | ✅️ |
| 49.232.15.141  | 2026-10-13 | 腾讯云  | ✅️ |
| 82.156.174.84  | 2026-10-13 | 腾讯云  | ✅️ |
| 101.42.164.241  | 2026-10-13 | 腾讯云  | ✅️ |

### 🏙 广州

| IP              | 测试时间       | 运营商 | 结果 |
|-----------------|------------|-----|----|
| 124.71.9.153"| 2026-10-13 |   华为| ✅️ |
| 116.205.163.254"| 2026-10-13 | 华为| ✅️ |
| 116.205.171.132"| 2026-10-13 |华为| ✅️ |
| 116.205.183.150"| 2026-10-13 |华为| ✅️ |
| 111.230.186.52"| 2026-10-13 |腾讯| ✅️ |
| 110.41.2.72"| 2026-10-13 |华为| ✅️ |
| 110.41.147.114"| 2026-10-13 |华为| ✅️ |
| 101.33.225.16"| 2026-10-13 |腾讯云| ✅️ |
| 175.178.112.197"| 2026-10-13 |腾讯云| ✅️ |
| 175.178.128.227"| 2026-10-13 |腾讯云| ✅️ |
| 43.139.95.83"| 2026-10-13 |腾讯云| ✅️ |
| 159.75.29.111"| 2026-10-13 |腾讯云| ✅️ |
| 43.139.18.171"| 2026-10-13 |腾讯云| ✅️ |
| 81.71.32.47"| 2026-10-13 |腾讯云| ✅️ |
| 129.204.230.128"| 2026-10-13 |腾讯云| ✅️ |

### 🏙 武汉

| IP            | 测试时间       | 运营商 | 结果 |
|---------------|------------|-----|----|
| 119.97.185.59 | 2026-10-13 | 电信  | ✅️ |

---

## ⚠️ 免责声明

1. 本项目仅供 **学习、研究和技术交流** 使用，禁止用于任何商业或非法用途。
2. 使用本项目产生的任何数据、损失或法律责任，作者 **不承担任何责任**。
3. 对第三方服务器或服务的访问，用户需自行遵守相关法律法规及服务协议。
4. 请勿将本项目用于侵犯他人权益或违反监管规定的行为。

---

## 📄 许可证

MIT License - 详见 [LICENSE](LICENSE)

⭐ 喜欢这个项目吗？点个 Star 支持一下吧！  


## 验证

默认测试使用离线样本，覆盖行情查询、协议解析、指标计算和本地文件读写。

```sh
go test ./...
```

`go test .` 仅运行根包测试，`go test ./...` 也会运行[跨包测试](tests/integration/README.md)。

爬虫和扩展行情的实连测试需显式启用：

```sh
TDX_SPIDER_LIVE=1 go test ./extend/spider -run '^Test(GetSinaFactor.*|NewSpiderTHS)$'
TDX_EXHQ_LIVE=1 go test . -run '^TestExLive$'
```

升级 SDK 或迁移同步代码前，请查看 [v2 迁移指南](docs/v2-migration.md)。源码与维护入口见 [目录说明](docs/structure.md)。
