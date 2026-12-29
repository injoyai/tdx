# 统一行情 Client

`tdx.NewClient()` 返回统一业务接口 `tdx.Client`，默认实现为 `*tdx.MarketClient`。一个业务对象按证券代码自动选择标准行情或扩展行情，返回同一组统一结果类型。单协议连接使用相同的 `Get*` 方法名、参数和返回结构。公开 `ExQuote/ExBars/ExMinute/ExHistMinute/ExTrade/ExHistTrade` 已移除，`ExQuoteList` 改名为 `GetQuoteList`；代码列表与数量使用统一 `GetCode/GetCodeAll/GetCount`，`ExMarkets` 改为 `GetMarkets`，`ExBarsRange` 收敛为 `GetKlineRange`，指数 K线查询并入 `GetKline*`。

## 使用

```go
c := tdx.NewClient(tdx.WithRedial(false))
defer c.Close()
c.SetTimeout(10 * time.Second)

a, err := c.GetKlineDay("sz.000001", 0, 100)
if err != nil { return err }
h, err := c.GetKlineDay("hk.00700", 0, 100)
if err != nil { return err }
f, err := c.GetKlineDay("cff.IF2609", 0, 100)
if err != nil { return err }
_ = a; _ = h; _ = f

quotes, err := c.GetQuote("sz.000001", "hk.00700", "us.AAPL")
if err != nil { return err }
for _, q := range quotes {
    fmt.Println(q.Instrument.String(), q.Price)
}
```

构造不联网，因此没有构造错误返回值；首次访问某类协议时建连，连接错误由查询方法返回。两类协议各复用一条连接，默认服务器和重连策略沿用 `DialDefault`/`DialExDefault`；`client.Option` 同时应用于两类连接。可并发查询；`SetTimeout` 覆盖当前和未来连接，默认仍为标准 2 秒、扩展 10 秒。`Close` 先取消首次建连、退避重试及后续连接生命周期，释放已建立的连接，再等待建连结束并释放晚到的连接，允许重复/并发调用，关闭后不会重新建连。两类连接各自控制初始化；一类建连变慢不会阻塞另一类查询或 `SetTimeout`。每个 TCP 地址的建连超时为 5 秒，首次连接、握手与重试合计最多 `tdx.DefaultDialTimeout`（30 秒）；请求超时与建连超时分别计时。默认自动重试可以通过 `WithRedial(false)` 关闭，首次建连也可由查询 context 或 `Close` 取消。必须通过构造函数使用，零值不用于查询。

需要取消或整个查询的截止时间时，使用请求视图：

```go
ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
defer cancel()
bars, err := tdx.WithContext(ctx, c).GetKlineDayAll("sz.000001")
```

`tdx.WithContext(ctx, c)` 返回与 `c` 同类型的请求视图，共享连接、超时设置和重连生命周期。原对象的上下文不变。取消会停止等待和后续分页，不返回部分快照。等待响应时取消会清理该请求并忽略迟到响应。发送中断可能留下半帧，此时会关闭当次传输以避免协议污染。关闭视图也会关闭原客户端。

ETF、可转债等标准报价需要价格精度元数据时，使用同一连接取得所属交易所代码表，仅缓存在该连接的 `StConn` 实现中，不依赖全局缓存、数据库或额外连接。已缓存代码复用精度，缺少代码时重新读取对应市场；缺失精度信息会返回错误，不猜测价格。

标准连接通过可取消的报价门控保护各证券的 Decimal 缓存；并发查询等待门控时可由自己的 context 取消，不影响当前报价请求。缓存按交易所刷新并保留其他市场精度；不保存完整扩展代码索引。

## 连接池与取消

`tdx.NewPool` 从工厂返回值推断 `T`。下面创建 `*tdx.Pool[tdx.ExClient]`，在回调里直接调用扩展方法。

```go
pool, err := tdx.NewPool(func() (tdx.ExClient, error) {
    return tdx.DialExDefault()
}, 2)
if err != nil { return err }
defer pool.Close()
return pool.DoContext(ctx, func(c tdx.ExClient) error {
    _, err := c.GetQuoteList(protocol.ExchangeHK.Uint8(), 2, 0, 10)
    return err
})
```

- `ClientPool[T]` 只要求 `DoContext(context.Context, func(T) error) error`。池负责等待空闲连接和绑定请求上下文，回调结束后归还原对象。自定义池也应履行这项约定。
- 回调不得保留或关闭请求视图，也不得修改共享超时。池关闭时释放空闲连接，借出的连接归还时关闭。
- 手动借用时，`GetContext(ctx)` 只控制等待。用 `defer pool.Put(c)` 归还原对象，查询时再调用 `tdx.WithContext(ctx, c)`。
- 自定义客户端可实现 `WithContext(context.Context) T`，返回类型要与传入的静态类型 `T` 一致。未匹配时沿用原对象，请求由客户端自己的超时控制。详见[迁移指南](v2-migration.md#client-接口与单协议连接)。

## 日志

SDK 日志使用标准库 [log/slog](https://pkg.go.dev/log/slog)。默认使用 slog.Default，SDK 不调用 slog.SetDefault；应用负责选择输出位置、格式和级别。NewRangeDial 和地址测速也使用应用的默认 slog 日志。

可为标准／扩展连接设置独立日志：

```go
logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
    Level: slog.LevelDebug,
}))
c := tdx.NewClient(
    tdx.WithLogger(logger),
    tdx.WithDebug(true),
    tdx.WithLevel(tdx.LevelDebug),
)
defer c.Close()
```

WithLogger(nil) 使用 slog.Default，不影响其他连接或全局日志。通讯读写记录使用 Debug 级别，包含 prefix 和 data 字段，默认 HEX 编码。必须同时通过 WithLevel 和 slog Handler 的过滤才能输出。需要 UTF-8 编码时，可向 `tdx.NewClient` 传入 `client.WithUTF8()`，其中 `client` 来自 `github.com/injoyai/ios/v2/client`。

WithLevel(LevelNone) 关闭通讯日志，LevelAll 允许全部通讯记录，Info／Error 过滤保留。WithDebug(false) 关闭通讯及连接事件日志；响应解析错误仍以 Error 写入该连接的 Logger，并保留错误传播和异常堆栈。自定义 slog Handler 的级别继续决定这些 Error 是否输出。

使用 `tdx.WithLevel(tdx.LevelRead)` 可记录收包并过滤发包。ios v2 原生日志将读写合并为 Debug，级别数值与 tdx 不同。自定义选项见 [ios v2 迁移说明](v2-migration.md#连接依赖升级到-ios-v2)。

## 协议实现

源码按职责集中：`client_interface.go` 按协议能力定义业务接口；`client.go` 集中 `MarketClient` 门面、市场路由、统一返回模型和标准结果转换，对应测试放在 `client_test.go`。`conn_st.go` 包含标准连接、建连入口、业务请求和解码；`conn_ex.go` 对应拓展连接。内部 `conn.go` 仅负责收发、请求关联和生命周期；`query.go` 及 `conn_query.go` 保存共享业务算法及校验。内部传输不实现 `Client`，业务查询不经传输层转发到门面。

根目录保留需要访问包内实现的测试：`client_test.go` 验证统一门面、接口和结果转换；`conn_test.go` 验证共享传输及连接生命周期；`conn_query_test.go` 验证标准/扩展业务查询、代码列表和报表文件；`query_test.go` 验证分页、停止条件及历史日期检查。`dial_test.go`、`hosts_test.go`、`pool_test.go` 分别覆盖拨号、服务器地址和连接池。两类协议共用的表驱动用例保持在同一个文件中，管道模拟和协议收发辅助函数集中在 `test_helpers_test.go`；`conn_live_test.go` 集中实连测试及限流辅助函数，仍须通过原有环境变量显式启用。

SDK 的公开接口、JSON 和本地数据一致性测试位于 [`tests/integration/`](../tests/integration/README.md)，市场规则验收位于 `tests/acceptance`。使用 `go test ./tests/...` 运行这些测试。

### 选择客户端

| 函数参数类型 | 可用方法 | 可传入的原生客户端 |
| --- | --- | --- |
| `tdx.CommonClient` | 45 个公共查询，以及 `Close` 和 `SetTimeout` | `NewClient()`、`*StConn`、`*ExConn` |
| `tdx.StClient` | 公共方法及 20 个标准专用方法，包括财务、F10、除权和板块 | `NewClient()`、`*StConn` |
| `tdx.ExClient` | 公共方法及 `GetInstruments`、`GetQuoteList` | `NewClient()`、`*ExConn` |
| `tdx.Client` | 全部 69 个方法 | `NewClient()` |

只读单页 K 线时，参数也可用 `tdx.KlineReader`。接口决定能调用哪些方法，实际传入的客户端决定能否跨协议查询。

`MarketClient` 按证券代码或交易所的市场定义选协议。比如 `GetKlineDay("sz.000001", 0, 100)` 走标准连接，换成 `"hk.00700"` 就走扩展连接。混合 `GetQuote` 按协议分组，扩展品种逐个查询，标准品种合并请求，最后按原顺序和重复次数返回。财务等标准专用查询直接使用标准连接，扩展品种表和批量报价列表直接使用扩展连接。

通常只需 `NewClient()`。需要单协议连接时直接建连：

```go
standard, err := tdx.DialDefault(tdx.WithRedial(false))
if err != nil { return err }
var c tdx.StClient = standard
defer c.Close()
_, err = c.GetQuote("sz.000001")
return err
```

拓展连接使用 `DialExDefault()`。两种连接各自指定握手、心跳、默认超时和解码，共享内部传输实现；不再使用 `NewStConn(conn)` / `NewExConn(conn)` 包装，也不对外暴露通用 `Conn`。通过建连入口取得可用对象，零值不用于查询。

标准和扩展连接按消息 ID 和命令配对响应。命令不符时，当前请求在业务解码前返回错误，同一连接仍可继续查询。

`GetGbbq(code)` 查询单只证券的股本变迁和除权除息记录，校验响应头中的市场和代码，逐条核对记录身份。没有证券信息的全零空响应仍返回空列表。查询沪深北全部股票时，可先用 `GetStockCodeAll()` 取得代码，再逐只调用 `GetGbbq`。调用方决定失败后是否重试、是否继续处理其他证券以及如何保存结果。

标准行情的报价成交额、代码表 `LastPrice`、集合竞价价格和股本变迁有效字段出现 NaN 或无穷值时，整次查询报错。`GetReportFile` 和 `GetBlockFileRaw` 拒绝残缺的分块头和声明长度与实际内容不符的分块，不返回部分文件。

对 `*StConn` 调用 `GetInstruments()` 或对 `*ExConn` 调用 `GetFinanceInfo(...)` 会编译失败。`standard.GetQuote("hk.00700")` 用的是公共方法，编译器无法判断字符串中的市场，运行时会在发包前返回协议不匹配错误。

财务和 F10 使用统一证券代码，如 `GetFinanceInfo("sh.600000")` 和 `GetF10("sh.600000", protocol.F10CategoryShareholders, protocol.F10CategoryInstitutions)`。省略分类时查询[全部 F10 资料](queries.md#结构化-f10)。`GetF10Category` 可查看该证券提供的 F10 目录。`GetTdxHy()` 读取全市场行业归属，无需传入证券代码。

`GetFinanceInfo` 在发送前拒绝可转债查询。响应类型、市场或代码与请求不符，或浮点字段出现 NaN 或无穷值时，返回错误和空结果。指数和基金可能只有部分字段有值。

当前股票财务报文的 `CSRCIndustryCode` 保留通达信行业分类数字码，对应 `incon.dat` 中的 `#ZJHHY`。前两位按 A=10、B=11 依次表示门类，后两位为大类，保留前导零。例如 `1003` 对应 A03（畜牧业），`1966` 对应 J66（货币金融服务）。`Industry` 是报文中独立的行业码，仍按原值返回。

股票财务金额用元，股本用股。`MeiGuShouYi`（每股收益）和 `MeiGuJingZiChan`（每股净资产）直接读取报文中的元/股数值。字段更名和旧快照处理见[财务字段迁移](v2-migration.md#财务字段迁移)。

- `JingLiRun`、`ZhuYingShouRu` 分别为本期归母净利润和营业收入，上年同期值为 `TongQiJingLiRun`、`TongQiYingYeShouRu`。`ShuiHouLiRun` 为合并净利润，包含少数股东损益。`JingZiChan` 为归母净资产。
- `JingYingXianJinLiu` 为经营活动现金流量净额。`ZongXianJinLiu` 为经营、投资和筹资三项净额之和，不含汇率变动影响，可能与现金及现金等价物净增加额不同。
- A 股查询的 `LiuTongGuBen` 为流通 A 股股数。`GuDongRenShu` 可包含 B 股或 H 股股东，也可能随季末后的披露更新。`UpdatedDate` 为资料更新日期，不能据此确定财报截止日或股东统计日。
- `BaoLiu2` 保留原始数值。仅凭某项返回零，无法区分实际为零和来源未提供该项。

## 代码与市场

| 输入示例 | 协议市场 |
|---|---|
| `sz.000001`、`sh.600000`、`sh/stock.600000` | 沪深 A 股 |
| `sh/bshare.900901`、`sz/bshare.200012` | 沪深 B 股，也可用 `sh900901`、`sz.200012` |
| `bj.920001`、`bj/index.899050` | 标准北交所 |
| `nq.830899`、`nq/stock.400002`、`nq/bshare.420008` | 扩展新三板 44，六位数字。市场 44 的 92 开头代码须加 `nq` 前缀，裸码仍表示北交所股票 |
| `sh/index.000001`、`sz/index.399001`、`sh/block.880741` | 指数、板块 |
| `sh/fund.551000`、`sz/fund.159915`、`sz/fund.180101` | 沪深基金，含 ETF、LOF 和公募 REITs |
| `sh/bond.110075`、`sz/bond.123126` | 沪深可转债 |
| `sh.019001`、`sz.131810` | 可解析的其他标准品种，缺少成交量倍率时行情查询报错 |
| `hk.00700`、`hk/stock.00700` | 扩展香港主板 31 |
| `kg.08017`、`kg/stock.08017` | 扩展香港创业板 48，五位数字，保留前导零 |
| `hb.299883`、`hb/stock.901033` | 扩展 B股转H股 43，按名录使用六位数字 |
| `ap.03917F`、`ap/stock.03917H` | 扩展港股暗盘 98，五位数字和券商后缀，F 为富途，H 为辉立 |
| `hk.02800`、`hk/fund.02800`、`hk.00823` | 扩展香港基金 49 |
| `hk.HSI`、`hk/index.CES120`、`hk.HZ5021` | 扩展港股指数 27 |
| `us.ANT`、`us.BRK.B`、`us/stock.SHOP` | 扩展美股 74 |
| `de.ADS`、`de/stock.VOW3` | 扩展德国股票 73，字母和数字组合，至少包含一个字母，统一大写 |
| `se.D05`、`se.1D0`、`se.O87` | 扩展新加坡股票 78，按名录使用字母数字代码，至少包含一个字母，统一大写。名录含多类证券，不加 `/stock` |
| `shfo.BR920TBL` | 扩展上期所商品期权 6，使用名录中的八位大写字母数字编码。示例对应的合约名为 `BR2702-C-19000` |
| `cffo.IO910669` | 扩展中金所股指期权 7，使用名录中的八位大写字母数字编码。示例对应的合约名为 `IO2701-C-4000` |
| `sho.10013027` | 扩展上海个股期权 8，使用名录中以 1 开头的八位合约编码 |
| `szo.90008243` | 扩展深圳个股期权 9，使用名录中以 9 开头的八位合约编码，调整合约仍用原编码 |
| `gfeo.LC924ABL` | 扩展广期所商品期权 67，使用名录中的八位大写字母数字编码。示例对应的合约名为 `LC2702-C-100000` |
| `of.000001`、`of/fund.161725` | 扩展开放式基金净值 33，六位数字，保留前导零 |
| `fb.005097`、`fb/fund.005097` | 扩展货币型基金 34，六位数字，保留前导零 |
| `hg.2_CPI`、`hg.5_M2-M1`、`hg.9_930994` | 扩展国内宏观指标 38，一位数字和下划线开头，后接字母或数字，内部可用 `_` 和 `-` 分隔。主体转大写，最长 9 字节 |
| `sge.Au99.99`、`sge.Au(T+D)` | 扩展上海黄金 46，保留名录中合约代码的大小写、点和括号等符号 |
| `ta.S20717`、`ta/fund.SADR35` | 扩展阳光私募基金 56，六位代码以大写 `S` 开头，前 1 至 4 位为大写字母，其余为数字。其他代码仅列在名录中 |
| `tb.880007`、`tb/fund.881010` | 扩展券商集合理财 57，六位数字，含字母的代码只列在名录中 |
| `tc.940018`、`tc/fund.940037` | 扩展券商货币理财 58，六位数字，含字母的代码只列在名录中 |
| `csi.000300`、`csi.H30533`、`csi.932000CN` | 扩展中证指数 62 |
| `tz.UV050`、`tz/index.UV915` | 扩展风控指数 68，仅支持 ETF 期权成交比，代码为 `UV` 加三位数字 |
| `bz.999001`、`bz/index.T99005` | 扩展华证指数 69，六位数字或 `T` 加五位数字 |
| `cni.980015`、`cni/index.98000600`、`cni.CN6050`、`cni.CNT` | 扩展国证指数 102，字母统一大写 |
| `mz.000001`、`mz/index.000102` | 扩展更多其它指数 105，仅支持六位数字中证商品指数，保留前导零，查询时省略 `.CCI` |
| `fe.EURUSD`、`fe.USDJPY`、`fe.USDCNH` | 扩展基本汇率 10，六位英文字母，统一大写 |
| `fx.EURCHF`、`fx.AUDCAD`、`fx.JPYHKD` | 扩展交叉汇率 11，六位英文字母，统一大写 |
| `wi.A_IXIC`、`wi.A_NDX`、`global/index.B_SDAX.K` | 扩展国际指数 12 |
| `co.GC27G`、`co/future.SI27H` | 扩展纽约 COMEX 16 |
| `ny.CL27G`、`ny/future.NG27G` | 扩展纽约 NYMEX 17 |
| `cb.ZS27H`、`cb/future.YM27H` | 扩展芝加哥 CBOT 18 |
| `pr.HSI2612`、`pr/future.HSI2612` | 扩展香港金融期货 23 |
| `ph.TCH2612`、`ph/future.TCH2612` | 扩展香港股票期货 25 |
| `cff.IF2609`、`cff/future.IF2609` | 中金所期货合约 47 |
| `cff.IF300`、`cff/index.IF300` | 中金所行情中的现货指数 47 |
| `czc.SR2609`、`dce.A2609`、`shf.cu2609`、`gfe.SI2609` | 扩展 28、29、30、66 |
| `qhz.IMCI`、`qhz.T001` | 扩展期货类指数 42，支持纯字母和字母数字代码 |

`IsETF` 和 `GetETFCodeAll` 按沪深基金品类筛选，包含上海 `551xxx` 科创债 ETF，以及深圳 `180101–180999`、`181001–181999` 不动产基金。上海 `999997`、`999998`、`999999` 分别按 B 股指数、A 股指数、上证指数处理。查询和名录保留原代码，不合并同一指数的不同代码。

市场简称和完整市场键不区分大小写，规范输出使用小写。按第一个点分隔市场键和代码主体，例如 `US.BRK.B` 解析为 `us.BRK.B`。完整市场键和沪深北以外的市场须使用点。中文名称、数字市场号和市场后缀均无效。标准代码为 6 位数字，扩展代码最多 9 个 ASCII 字节。

沪深北默认支持两种[简写](#市场中间件)。带市场简称时可省略点，如 `SH600000`、`sz000001`、`bj899050`。省略市场时只匹配六位数字的 A 股号段，`6` 开头归上海，`0` 或 `30` 开头归深圳，`92` 开头归北京。解析只判断号段，不核实证券是否上市。五位输入不会补零。B 股、指数、基金、转债和板块须指定市场，例如 `000001` 表示深圳股票，`sh.000001` 表示上证指数。

沪深北简称按代码分类。沪深均支持 `stock`、`bshare`、`index`、`fund`、`bond`，上海还支持 `block`，北京支持 `stock`、`index`。品种键与分类必须一致，例如 `sh/index.600000` 报错。分类为 `other` 的代码用简称。同一路由的品种键共享协议编号，例如 `sh/index.000001` 和 `sh.000001` 都使用市场 1。

港美股和国际指数主体统一大写，期货和期货类指数主体保留大小写。香港创业板使用 `kg`，直接查询市场 48。香港主板、香港基金和港股指数共用简称 `hk`。查询 `hk` 下的五位数字简写时，扩展连接先查进程共享的证券归属表。对于归属未知的五位数字港股，连接按市场定义提供的候选编号 31、49 依次请求报价，核对响应的市场号和代码，并将其余字段全零的报价视为缺少归属证据。仅当一个候选返回有效报价时才能确认归属。发起探测的 `GetQuote` 直接使用这份报价。两边都无有效报价、两边都有有效报价或任一请求失败时返回错误。同一进程内的连接和连接池共享同一代码的探测过程。成功后只缓存市场归属，后续查询仍从各自的连接读取行情。失败结果不缓存。连接重建后仍可复用已确认的归属，不设固定有效期。已知路由时直接指定 `hk/stock`、`hk/fund` 或 `hk/index`。显式路由按该市场校验代码格式，不查询品种表来验证证券是否存在。

`protocol.ParseInstrument` 做离线格式解析并返回 `{Exchange, Code}`。使用 `hk` 的数字简写且缺少协议编号时，返回需要品种快照的错误，并列出候选编号。`protocol.ResolveInstrument(code, nil)` 可根据已导入或探测确认的归属离线解析五位数字港股简写。也可通过 `protocol.ResolveInstrument(code, load)` 提供品种快照。已知编号可直接使用完整键，如 `hk/fund.00823`。单独传入 `hk` 查询市场列表时解析为主板 31。

`Instrument.String()` 返回简称形式。`QueryCode()` 在多路由市场保留完整路由。`CodeKey()` 返回完整市场键形式，已声明品种键时带品种。`StorageCode()` 用于持久化，不能直接传给行情查询。

美股市场 74 保留通达信品种名录中的特殊符号。除原有的点、连字符分隔形式外，还支持字母主体后接 `+`、`=`、`^`、`-`、`^-`、`+-` 或 `+` 加一个字母，如 `us.AAC+`、`us.AAC=`、`us.AIIA^` 和 `us.NE+A`。代码主体含后缀最多 9 字节。

统一门面覆盖上表市场。仅有枚举的市场可通过[注册行情市场](#注册行情市场)复用现有协议格式。未接入统一路由的市场可使用既有 `SendFrame` 配合 `protocol.MEx.Frame*` 请求，并按响应类型取原始结构。底层扩展解码找不到品种规则时，数量保留报文值，单位由调用方确认。若规则已明确成交量不可用，仍返回 0。

启用自动重连时，重连握手失败会在退避后继续尝试。首次握手失败直接返回错误。`WithRedial(false)` 禁用重连。对端断开或调用 `Close()` 时，等待响应的请求优先返回已解码的结果，尚未收到响应则返回 `net.ErrClosed`。重连不会重发旧请求。重新拨号失败不会再次触发上一条连接的断开通知。

`Close()` 会停止重连。底层同步写入（含 `WithWriteWith` 和 `OnWrite`）以及构造时注册的 `WithConnect`、`WithDealMessage`、`WithDisconnect` 回调执行期间，调用 `Close()` 会发起关闭并提前返回，包括其他协程在此期间调用的情况。在 `OnWrite` 内关闭客户端后，请直接返回 `net.ErrClosed`，不要继续调用 `write()`。需要确认清理完成时，在回调和写入结束后，从外部等待单协议连接的 `Done()` 或再次调用统一客户端的 `Close()`。

`SetTimeout()` 配置请求超时。原始 SendFrame、Write 系列及 Done／Closed／Err／GetKey 从具体连接使用，业务接口不包含这些能力。底层 Client、Wait、Logger／Event 及 Reset／Restart／Read 等入口不再公开；日志及重连使用构造选项配置。完整迁移见 [v2 指南](v2-migration.md)。

`Done()` 在运行循环结束时关闭。`Closed()` 和 `Err()` 反映当前这次连接的断开状态，重连成功后恢复。`Err()` 在收到关闭信号且尚未取得断开原因时返回 `net.ErrClosed`。

### 市场中间件

市场中间件统一用 `MarketID.Use` 注册。建议在启动时配置一次，进程内所有客户端和连接池共享。每次调用都要检查返回的错误。

| 目的 | 调用示例 | 生效方式 |
| --- | --- | --- |
| 省略市场简称后的点 | `protocol.MarketSH.Use(protocol.CompactCode)` | 沪深北市场默认启用，`sh600000` 等同于 `sh.600000` |
| 省略股票市场前缀 | `protocol.MarketID("bj/stock").Use(protocol.BareStock)` | 沪深北的 `/stock` 默认启用，`920000` 等同于 `bj.920000` |
| [跨重启复用港股归属](#港股归属表) | `protocol.MarketHK.Use(protocol.FileStore(dir))` | 读取文件，加载成功后替换内存表 |
| 从已取得的名录补充归属 | `protocol.MarketHK.Use(protocol.WithInstruments(items))` | 合并本批记录，保留未出现的代码 |
| [补充北交所指数名录](#北交所指数名录) | `protocol.MarketID("bj/index").Use(protocol.WithCodes(entries))` | 默认包含北证50和北证专精特新，可继续导入 |

两种简写无需手动注册，重复注册结果相同。带点的输入始终按显式市场解析。简写只影响输入，`600000` 和 `sh600000` 的查询代码均为 `sh.600000`，存储代码均为 `sh600000`。

每次 `Use` 传入一个中间件值。需要持久化港股归属时，先调用 `Use` 加载存储，成功后再调用 `Use` 导入名录。

#### 北交所指数名录

SDK 获取北交所证券代码名录时，只下载通达信的 `zhb.zip` 并读取其中的 `tdxbjmore.cfg`，不从北交所官网或其他第三方抓取代码。**此限制仅适用于证券代码名录的来源。** 应用仍可主动调用 `extend/spider` 的新浪、同花顺接口查询行情或复权因子。这些接口不参与名录生成。

通达信没有单独的北交所指数名录接口，报表也未完整收录指数。SDK 通过 `bj/index` 中间件默认补入北证50（`899050`）和北证专精特新（`899601`）。中间件只补充代码和名称，指数行情仍可按代码向通达信查询。

有新指数时，在启动时导入已核实的六位代码和名称即可，无需重复传入默认项。

```go
func addBJIndex(code, name string) error {
    return protocol.MarketID("bj/index").Use(protocol.WithCodes([]protocol.CodeEntry{
        {Code: code, Name: name},
    }))
}
```

导入按现有指数规则校验代码（`899xxx`），名称不能为空。任一记录无效时整批不生效。新代码按导入顺序追加，重复导入同一代码只更新补充名录中的名称，位置不变。`protocol.ExchangeBJ.SupplementalCodes()` 返回当前补充名录的副本。传入 `protocol.WithCodes(nil)` 或空列表会清空全部补充项，包括默认两项。配置仅在当前进程内共享。

## 查询接口

| 方法 | 返回 |
|---|---|
| `GetQuote(codes...)` | `[]Quote` |
| `GetQuoteList(market, category, start, count)` | `[]protocol.QuoteListItem`，仅扩展市场。允许空页和短页，返回超过 count 条或含其他市场的记录时整页报错 |
| `GetKline(category, code, start, count)` | `*KlineResp` |
| `GetKlineMinute/5Minute/15Minute/30Minute/60Minute/Day/Week/Month/Quarter/Year` | `*KlineResp` |
| `GetKlineAll/GetKlineUntil`，以及各周期的 `All/Until` 方法 | `*KlineResp` |
| `GetKlineRange(code, startDate, endDate)` | `*KlineResp` |
| `GetMinute(code)`、`GetHistoryMinute(date, code)` | `*MinuteResp` |
| `GetTrade(code, start, count)`、`GetHistoryTrade(date, code, start, count)` | `*TradeResp` |
| `GetTradeAll/GetHistoryTradeDay` | `*TradeResp` |
| `GetCode(exchange, start, count)`、`GetCodeAll(exchange)` | `*CodeResp` |
| `GetCount(exchange)` | `int`，指定市场数量 |
| `GetMarkets()` | `[]Exchange`，市场发现结果 |

**如何选择 K 线周期**

周期固定时，在编辑器里输入 `c.GetKline`，通过自动补全选择日线、周线或不同分钟数的快捷方法，无需记忆周期编号。周期由配置或用户输入决定时，使用通用方法，传入相应的 `protocol.TypeKline*` 常量。

| 查询需求 | 固定周期的快捷写法 | 对应的通用写法 |
|---|---|---|
| 最近 100 根日线 | `c.GetKlineDay(code, 0, 100)` | `c.GetKline(protocol.TypeKlineDay, code, 0, 100)` |
| 全部可用周线 | `c.GetKlineWeekAll(code)` | `c.GetKlineAll(protocol.TypeKlineWeek, code)` |
| 按条件读取 5 分钟线 | `c.GetKline5MinuteUntil(code, stop)` | `c.GetKlineUntil(protocol.TypeKline5Minute, code, stop)` |

`c.GetKlineMinuteUntil(code, stop)` 等价于 `c.GetKlineUntil(protocol.TypeKlineMinute, code, stop)`。所有 K 线查询都保留原生首分钟，不额外请求分笔。需要单列开盘竞价时，调用 [`tdx.SplitAuction`](#竞价拆分)。

日期为有效 `YYYYMMDD`。K 线单次数量 1..800，实时/历史分笔单次数量分别为 1..1800/1..2000。K 线周期使用既有 `protocol.TypeKline*` 常量；`Day/Day2` 和 `Minute/Minute2` 在业务入口分别视作日线、一分钟别名，返回的 `Category` 分别统一为 `protocol.TypeKlineDay` 和 `protocol.TypeKlineMinute`，实际发包周期由市场规则决定。其他周期沿用协议编号，能否取得数据取决于服务器，不能把成功路由视为每个市场/周期已经通过实盘验证。周期编号或数量超出协议编码范围时在发送前报错。

标准股票、指数和板块指数统一调用 `GetKline*`，内部自动选择股票/指数解码，不需要另选 `GetIndex*`。沪深北分别使用 `sh`、`sz`、`bj` 市场键。`Instrument.Kind()` 返回品种分类，`Instrument.Rules()` 返回该证券的 K 线周期和量价规则。

`Instrument.Rules()` 明确声明当前 SDK 的行情支持范围。报价、分时、分笔分别读取 `Quote.Supported`、`TimeShare.Supported`、`Trade.Supported`。`Kline(category, mode).Supported` 检查周期和普通／区间查询方式，先将日线和一分钟别名映射为市场的实际协议周期。市场通过 `KlinePeriods` 和 `RangePeriods` 声明可请求的协议周期。区间查询采用一分钟周期。路由另外声明交易时段（`RouteInfo.Session`）；历史分时等报文不带逐条时间的布局按该时段从记录序号推导钟面，未声明时段的市场返回错误。

每类规则的 `Fields.Price`、`Fields.Volume`、`Fields.Amount` 声明对应统一字段。标准指数分时和分笔声明成交额，日内 K 线声明价格与成交额；港股指数 K 线声明价格与成交额。字段缺失沿用返回模型的零值或 nil 约定，已知零成交额保留非 nil 的 0。报价返回模型没有成交额字段。`Supported` 表示支持该查询方式。若 `Fields.Volume=true`，还需要有效的成交量倍率。分时和分笔声明 `Fields.Price=true` 时，`PriceDivisor` 必须为有限正数，价格换算溢出时查询返回错误。未声明价格时无需提供除数。实际数据覆盖取决于服务器。

查询在相关行情请求发出前校验支持范围。报价批量查询先检查全部证券，历史分笔在查询日线前检查分笔支持范围。字段有可用声明时校验对应换算参数，规则中的倍率用于转换已声明的字段。


`protocol.MarketID` 常量包含预留的市场键。`protocol.Markets()` 只列出已注册的市场键。例如，默认情况下可以引用 `protocol.MarketUZ`，但其 `Info()` 返回的 `bool` 为 `false`。

`MarketID.Info()` 返回 `(MarketInfo, bool)`，其中包含市场简称、名称、协议路由、时区和收盘时间。`Exchange.Route()` 获取指定协议市场的存储键、协议类型及代码表来源。基本汇率、交叉汇率、国际指数、COMEX、NYMEX 和 CBOT 保留报文日期及时分，未指定统一收盘时刻。开放式基金净值、货币型基金收益率、国内宏观指标、阳光私募基金、券商集合理财、券商货币理财和中证商品指数仅按日期提供。上述市场的 `TimeZone`、`CloseTime` 和 `SourceTimeZone` 均为空。

每个“市场 + 品类”组合由一个 `protocol.Market` 对象定义。例如 `sh/stock` 和 `sh/index` 分别声明行情规则，共用 `sh` 路由。内置和应用市场使用同一套[注册与校验规则](#注册行情市场)。所有市场键都有 `Use` 方法，注册时检查目标路由或品类的能力。扩展行情的当日和历史分笔都按具体品种的 `Trade.Nature` 解码方向和成交性质，原始编码保留在 `Extended.Nature`。


| 市场 | `TimeZone` | `CloseTime` | `SourceTimeZone` |
|---|---|---|---|
| 上期所和广期所商品期权、中金所股指期权、沪深个股期权、新三板、风控指数、华证指数 | `Asia/Shanghai` | `15:00` | 留空 |
| 沪深北各品类、中证指数、上海黄金及当前接入的国内期货 | `Asia/Shanghai` | `15:30` | 留空 |
| 国证指数（含覆盖港股的指数） | `Asia/Shanghai` | `16:00` | 留空 |
| 香港主板、香港基金、香港创业板、B股转H股、港股指数 | `Asia/Hong_Kong` | `16:10` | 留空 |
| 香港金融期货 | `Asia/Hong_Kong` | `16:30` | 留空 |
| 香港股票期货 | `Asia/Hong_Kong` | `16:00` | 留空 |
| 港股暗盘 | `Asia/Hong_Kong` | `18:30` | 留空 |
| 美股 | `America/New_York` | `20:00` | `Asia/Shanghai` |
| 德国股票 | `Europe/Berlin` | `17:30` | `Asia/Shanghai` |
| 新加坡股票 | `Asia/Singapore` | `17:00` | 留空 |

对应关系依据 [IANA 地区时区表](https://data.iana.org/time-zones/tzdb/zone1970.tab)：北京时间为 `Asia/Shanghai`，香港为 `Asia/Hong_Kong`，美国东部为 `America/New_York`；[NYSE 交易时间说明](https://www.nyse.com/trade/hours-calendars) 明确采用美国东部时间。调用方可用 [`time.LoadLocation`](https://pkg.go.dev/time#LoadLocation) 加载时区，美股由纽约时区规则处理夏令时，不使用固定 UTC 偏移。

```go
info, _ := protocol.MarketUS.Info()
loc, err := time.LoadLocation(info.TimeZone)
if err != nil {
    panic(err)
}
fmt.Println(time.Now().In(loc)) // 查看市场当地时间
```

扩展市场通过 `MarketSpec` 或 `MarketDef` 的 `SourceTimeZone` 声明报文时分所属的 IANA 时区，`TimeZone` 声明市场当地时区。同一市场的各品类共用声明，适用于日内 K 线、历史分时和历史分笔。来源时区留空时保留原始时分。

日内 K 线保留报文日期，历史分笔保留请求日期。每条记录独立换算时分，分页不影响结果。若在来源时区的前一天、当天和后一天中无法唯一匹配市场日期，查询返回错误。扩展 K 线的原始时间均从 `Extended.Datetime` 读取。

例如美股报文 `2026-12-14 00:00` 对应北京 12 月 15 日零点，统一 `Time` 为 `2026-12-14 11:00`。夏令时的 `2026-10-30 00:00` 对应 `2026-10-30 12:00`。分页回调和排序均使用换算后的 `Time`。日及更长周期保持原有时间口径。

扩展分时的原始分钟编号为 `Extended.Hour*60+Extended.Minute`，跨午夜后可继续递增。`GetHistoryMinute` 使用同一市场的 `SourceTimeZone` 和 `TimeZone`，按请求日期与连续分钟编号换算当地时分，保留请求日期和报文顺序。美股分时 09:30 对应一分钟 K 线的结束时间 09:31。未声明来源时区或调用无日期的 `GetMinute` 时，`Time` 返回源时区的 `HH:MM`。例如原油期货的编号 2339 对应 14:59，原始 `Hour` 为 38。分笔使用日内分钟编号，午夜回到零。

例如查询美股 2026 年 12 月 14 日的历史分笔，报文时分 `23:59`、`00:00` 对应纽约当地 `10:59:00`、`11:00:00`，两条记录的 `Date` 都是 `20261214`。实时分笔没有日期，保留来源时区的时分。原始时分和成交标记见 `Extended.Hour`、`Extended.Minute` 和 `Extended.Nature`。

`CloseTime` 保存项目约定的当地收盘边界（`HH:MM`），美股包含盘后时段。这些元数据不包含节假日日历，也不保证行情源已覆盖全部盘后记录。

报价先解析全部输入再发送，标准品种合并请求，扩展品种顺序请求；结果保留原输入顺序与重复项。任何连接、请求或响应品种校验失败返回错误，不返回部分报价；标准请求超过 `uint16` 帧长上限会提前报错。批量报价列表的布局由市场路由声明（2=港股、3=期货）；未声明对应布局的请求报错，不按编号猜测。混合结果不保证来自同一瞬间。

标准和扩展行情的 K 线自动分页每页请求 700 根，按原始响应条数推进偏移，直到收到空页或 `Until` 的停止条件命中。页按偏移从近到远读取，页内从新到旧检查。时间重复时优先保留偏移较小的页，同一页内取该时间的最后一根。每个时间只对保留的版本调用一次 `stop`。最终列表按交易顺序返回，包含命中记录和之后的已读记录。`Count` 为最终有效记录数，类型为 `int`。

**跨午夜的日内 K 线**　当 `instrument.Rules()` 返回的规则满足 `MinuteClockWraps()` 时，分页和区间查询保留同一源日期内的报文顺序。例如 `23:59`、`00:00`、`09:01` 可以属于同一交易日。回调从 `09:01` 向前检查，命中 `23:59` 时保留三根。定位已存分钟请按完整时间键判断相等，不能用 `<=` 比较同日时分。其他市场及日线以上周期按 `Time` 升序。

`GetKlineAll`、`GetKlineUntil` 及相应的分周期自动分页方法在标准连接使用 16 位偏移，在扩展连接使用 32 位偏移。偏移超限、扩展行情连续两次读到有记录但无新增时间点的重复页、连续整页占位累计超过 65535 条时返回错误，不返回部分历史。普通单页 `GetKline` 的 `start` 参数仍为 `uint16`。协议层 `MEx.FrameBarsAt` 可直接编码 `uint32` 偏移。实际历史长度取决于服务器保留范围。

标准行情的 `stop` 回调使用报文时间和页内解码的 `Standard.Last`。跨页衔接昨收时，回调保留的记录仍保持页内值。午休时间修正在合页、去重和裁剪后执行。如果回调在 13:00 命中，返回列表以 13:00 开始，缺少前一根时保留该时间。返回结果以已读记录中时间严格更早的最近一根收盘价衔接 `Last`，包括被停止边界裁掉的前驱。没有已读前驱时，首根的 `Last` 为 0。

扩展报价、批量行情、分时及 K 线的浮点价格和实际成交额出现 NaN 或无穷值时，查询返回错误。无效报价不会用于确认或保存港股归属。扩展 K 线的持仓和金额共用四字节，按品种和周期规则解释。期货持仓请读 `Extended.Position`。普通和区间查询在品种规则未声明成交额时均返回 `Amount=nil`、`Extended.Amount=0`，完整保留持仓整数。直接调用 `protocol.MEx.DecodeBars`、`DecodeBarsPage` 或 `DecodeBarsRange` 时，解码器也只在规则声明成交额时换算该字段。没有匹配规则时，成交额为 0，原始位保留在 `Position`。

扩展日线解码会跳过 32 字节全零的占位记录。例如首页的 700 条报文记录中有 1 条占位，返回 699 条有效记录。自动分页从偏移 700 继续，若该页只含 2 条占位，下一次请求从 702 开始。因此单页的 `Count` 不能用于推算下一页偏移，短页和 `Count == 0` 也不能证明历史已读完。

代码分页 `start` 为 `uint32`，表示指定市场内偏移，`count` 为 `uint16`，有效范围 1..1000。标准沪深协议每次最多 1000 项，按请求数量截取；沪深偏移超过 65535 提前报错。扩展品种按全局序号分页，再按 `Exchange` 过滤，分页偏移作用于过滤后的列表；统一 `GetCount` 返回指定市场数量，因此扩展数量和分页查询均会扫描全局列表，暂不引入跨查询缓存。超出列表的页返回空列表。北交所沿用 `zhb.zip/tdxbjmore.cfg`，其报表成员与解析器由市场定义选择，可能包括已分配未上市代码。未知代码来源不得回退为普通分页；报表成员缺失时返回包含市场与文件名的错误。列表不自动推断美股的股票/ETF/指数类别。

`GetMarkets` 的 `Exchange` 包含协议市场编号 `Market`、名称、简称和 `Protocol`；扩展原始分类等字段保留在 `Extended`。标准单连接返回内置沪深北，扩展单连接返回服务器市场表；跨市场入口合并两者，只需建立扩展连接，发现失败不返回部分结果。发现市场不意味着对应行情路由已接入。旧扩展全局计数和全局列表分页可使用 `SendFrame` 与 `protocol.MEx.FrameCount/FrameInstrument`。

用 `Protocol` 和 `Market` 共同识别市场。扩展市场的 `ShortName` 在扩展路由已注册时使用 SDK 简称，其他情况保留服务器简称。例如标准行情的上海市场与扩展行情的临时股编号均为 1，简称分别为 `sh` 和 `TP`。原始扩展简称始终可从 `Extended.ShortName` 读取。

`protocol.ParseExchange` 可离线识别已定义的市场简称和名称。例如 `uz`、`ib` 分别对应 70、90，默认均无行情路由。枚举不会向 `GetMarkets()` 补入服务器未返回的扩展市场。接入自定义路由时，已定义的简称和编号须配对使用。

北交所保留通达信报表的顺序和名称，仅在末尾追加[指数名录](#北交所指数名录)中报表缺少的代码。`GetCodeAll(ExchangeBJ)`、`GetCount` 和 `GetCode` 都使用合并后的列表。空报表、仅有注释、缺字段、市场错误或代码无效时，整次获取失败。`protocol.ParseTdxBjMore` 仍只宽松解析原始文本，不能用它判断全量快照是否完整。

`GetCodeAll` 获取沪深名录时，按每页实际返回的条数推进偏移。即使一页不足 1000 条，也继续请求，直到返回 0 条。中途请求或解码失败时返回错误，不返回部分名录。

`GetIndexCodeAll` 依次读取沪、深、北目录并筛选指数，包含北交所名录中补充的指数。

`GetKlineRange` 固定查询一分钟区间，日期包含两端。扩展使用原固定周期 7 的区间协议（普通扩展分钟周期为 8），原始字段保留在 `Extended`。港美股返回原币种成交额，期货的统一金额为 nil。标准行情读到空页或整页早于起始日期时结束。页内同时有起始日之前和区间内的记录时继续翻页，以纳入与边界页交叠的记录。仍需翻页且所需偏移超过上限时返回错误。

扩展行情先查整个区间，再以首个和最后一个返回日期为边界，向两侧续查，续查包含边界日。响应只有一个日期时，将该日和两侧的剩余日期拆开请求。SDK 按分钟去重，按日期升序返回。日内顺序与自动分页一致，边界日以单日复核的顺序和字段为准。续查为空却包含已读到数据的边界日时，单独复核该日并继续查询其余日期。单日复核缺少任一已读分钟，或任一次请求失败时，整次调用返回错误。协议尚无已确认的完整性标志，所有响应中都未出现的分钟仍可能无法识别。

扩展区间查询默认在连接就绪后共用 1 分钟超时，覆盖品种确认、首次查询和续查。`MarketClient` 的首次建连使用独立的建连超时。通过 `tdx.WithContext` 指定显式截止时间时，该截止时间替代默认的区间查询预算，同时约束 `MarketClient` 的首次建连。`SetTimeout` 仍限制单次协议请求。

#### 竞价拆分

`tdx.SplitAuction(instrument, first, trades)` 接受一根原生首分钟和同一证券、同一交易日按时间升序排列的分笔，返回竞价与连续成交两根 K 线。函数只读取传入的数据，不发起请求、不修改输入，也不依赖 `Use` 注册。市场不支持拆分、传入的记录不是首分钟或历史分笔日期不符时返回错误。

沪深北 A 股和沪深基金支持拆分。自定义品类须声明 `AuctionMinute=true`、标准协议、`protocol.DomesticSession` 和一分钟分页能力。可用 `rules.SupportsAuction(route.Session)` 判断，直接使用 `protocol/market` 包时由 `market.NewAuctionRule(exchange, rules)` 构造规则。

下面以沪市股票的历史分钟为例。已有本地数据时可直接调用最后的拆分函数。

```go
const code = "sh.600000"
const firstTime = "2025-01-06 09:31"
ks, err := client.GetKlineMinuteUntil(code, func(k tdx.Kline) bool {
    return k.Time <= firstTime
})
if err != nil {
    return err
}
if len(ks.List) == 0 || ks.List[0].Time != firstTime {
    return fmt.Errorf("缺少首分钟 %s", firstTime)
}
trades, err := client.GetHistoryTradeDay("20250106", code)
if err != nil {
    return err
}
auction, continuous, err := tdx.SplitAuction(ks.Instrument, ks.List[0], trades.List)
if err != nil {
    return err
}
fmt.Println(auction, continuous)
```

实时分笔可用 `GetTradeAll(code)` 获取。实时记录没有交易日期，调用方须确认分笔与首分钟属于同一交易日。

09:25（含）到 09:30（不含）的有效成交合并成 09:30 竞价。多笔成交按先后顺序计算四价，累计成交量、金额和单数。金额优先取 `Trade.Amount`，缺失时按成交价乘业务量计算。历史分笔没有单数，竞价的 `Standard.Order` 为 0。没有有效竞价分笔时，返回零量额的 09:30 占位和原生 09:31。

分笔与原生分钟的四价、量额不一致或连续分笔不全，都不影响拆分。09:31 取首笔连续成交价作开盘价，沿用原生收盘价。最高、最低价结合连续成交分笔、收盘价和超出竞价价格范围的原生极值计算。无连续成交分笔时沿用原生四价。

09:31 从原生首分钟扣除竞价量额和单数，原生成交额缺失时仍为 `nil`。单一价格成交且能精确还原原生总额时，较大的一侧承担协议舍入差。`Kline.Volume` 和 `Standard.Volume` 均保留最小单位的数量。若竞价数据超过原生总数，仍保留竞价，09:31 对应的余额取 0，此时两根合计可能超过原生总数。

09:30 占位只表示没有单独拆出竞价成交。判断当天是否有竞价成交时，需核对开盘前的分笔。`protocol.Kline.HasPrice()` 对无价占位返回 `false`，对原生零价返回 `true`。无价占位的 `RiseRate()` 返回 `(0, false)`，`RisePrice()` 返回 0。`Klines.Merge` 计算四价时跳过无价占位。该标记仅在内存中保留，请先合并再序列化。

`GetCallAuction(code)` 返回标准证券的集合竞价快照。`List[i].Time` 只保留报文时分秒 `HH:MM:SS`，例如 `09:15:02`。休市日或开盘前可能仍返回之前的快照，不能用查询日期推断交易日，也不能仅凭时分秒判断快照是否为当天数据。上面的 241 分钟拆分使用分笔，不依赖这份快照。

沪深北历史分时按记录顺序从 09:31 排到 15:00，超过 240 条会报错。扩展当日和历史分时的首条分钟编号必须在 0 至 1439 之间。后续编号可以跨午夜，但必须小于首条编号加 1440。

沪深历史分时与分钟 K 线各自保留来源的量价。午休边界的成交可能在两个接口中归入不同分钟，核对时可同时比较 11:30 和 13:01 的合计量。用 `protocol.Trades.Klines(date)` 合成时，11:30 的成交归入 11:30，13:00 的成交归入 13:01，15:00 的成交归入收盘分钟，盘后分笔不计入。

**港股历史分时与分钟 K 线的对齐**　`GetHistoryMinute` 和 `GetKlineMinute` 各自保留报文钟面。香港创业板和香港基金的全天样本中，分时 09:30 对应 K 线 09:31，午休边界的分时 12:00 对应午后首根 K 线 13:01。跨接口核对时应结合交易时段、价格和数量确认归属，不能对所有记录固定加一分钟。

香港主板股票和香港基金的一分钟 K 线将原始数量乘 100，返回股数或份数，粒度仍为百股或百份。历史分时可保留更细的数量。K 线量为零时仍可能有成交，金额也可能非零。逐分钟量额的比值可能超出高低价区间，不能据此反推精确成交量或成交均价。

实时分笔用 `GetTrade` 查询一页，或用 `GetTradeAll` 自动分页。指定交易日的历史分笔用 `GetHistoryTrade` 查询一页，或用 `GetHistoryTradeDay` 自动分页。单页返回条数超过请求数量时报错。自动分页按递增偏移查询，较早页排在结果前面。偏移超过 65535 或任一页失败时返回错误，不返回部分结果。

历史查询先核对同一证券在请求交易日的日线。没有对应日线时不发送分笔请求，返回保留证券和日期的空响应（`Count=0`）。日线查询失败时返回带代码和日期的错误。整日分页只在首个分笔请求前检查一次，单页查询每次检查，包括非零偏移。检查只要求日期存在，不以日线成交量判定。服务器不再保留对应日线时，即使分笔接口有数据也会跳过。日线存在也不保证分笔内容准确。

跨日查询由调用方按对应市场的交易日历确定日期范围，逐日调用 `GetHistoryTradeDay(date, code)`，自行决定何时重试和保存结果。每次调用独立检查日线，查询较早日期时可能反复读取多页日线。历史响应及每条分笔的 `Date` 都保留请求交易日（`YYYYMMDD`），不据此推断夜盘成交的自然日或未知的价格尺度。

`GetTrade` 和 `GetTradeAll` 返回实时分笔。响应和逐条记录的 `Date` 均为空，读 `List[i].Time` 获取 `HH:MM:SS`。标准报文精确到分钟，秒补 `00`。扩展实时和历史分笔均按品种的 `Trade.Nature` 解码秒数。`TradeFutures` 从原始标记取秒，其余编码补 `00`。休市时可能仍能读到之前的成交，不能根据查询日期确定交易日。

### 标准分笔时间与分钟合成

标准实时和历史分笔的报文都只提供日内分钟数。`Standard` 和 `StandardResponse()` 保留同一份解码记录，`protocol.Trade.Time` 为 `HH:MM` 字符串，不补日期、秒或时区。统一接口的 `tdx.Trade.Time` 为 `HH:MM:SS`，标准分笔秒补 `00`。例如同一笔成交的原始时间为 `09:30`，统一时间为 `09:30:00`。历史交易日从 `tdx.Trade.Date` 读取，实时记录的 `Date` 为空。

`protocol.Trades.Klines(date)` 每次只合成一个交易日，`date` 使用 `YYYYMMDD`。同一分钟内的开收盘取决于分笔输入顺序。只计入 09:25 至 11:30 和 13:00 至 15:00 的分笔，没有对应时段的记录时返回空切片。`Kline(t, last)` 和 `Klines(date)` 直接累加分笔的 `Volume` 和 `Amount`，无需再传品种。价格为零或负数的有量分笔不参与合成。标准指数即使点位为零，也会累计报文提供的成交额。自行构造分笔时应同时填写这两个字段。无效日期、空记录指针或格式错误的时间会返回错误。合成结果沿用标准 `protocol.Kline.Time` 的固定东八区约定。

`protocol.Trades.CheckedMinutes(date, dailyVolume, rules)` 直接累加盘中成交量，按日线精度核对总量。结果直接返回股数、份数或张数，零股按分钟保留，不要再次乘分钟倍率。量额溢出时报错。15:05 至 15:30 的盘后记录只参与差异诊断，其他时段外记录会导致校验失败。

补线前，先用 `resp.StandardDayTrades(date)` 检查历史响应和每条分笔的交易日，再调用 `trades.CheckedMinutes(date, dailyVolume, rules)`。使用同一证券同一天的日线业务量和品种规则。合成结果已单列 09:30 竞价，与原生分钟合并时避免重复计算首分钟的竞价成交。

以下示例按交易日顺序合成沪深股票的分钟线。传入的 `dates` 应来自已确认的交易日历。

```go
func stockMinutes(c tdx.StClient, code string, dates []string) (protocol.Klines, error) {
    var bars protocol.Klines
    for _, date := range dates {
        resp, err := c.GetHistoryTradeDay(date, code)
        if err != nil {
            return nil, err
        }
        trades, err := resp.StandardDayTrades(date)
        if err != nil {
            return nil, err
        }
        day, err := trades.Klines(date)
        if err != nil {
            return nil, err
        }
        bars = append(bars, day...)
    }
    return bars, nil
}
```

如果业务层已合并多日分笔，先按每条统一记录的 `Date` 分组，再逐日合成。原始分笔没有日期，一旦混合多个交易日，无法仅靠 `HH:MM` 还原归属。

### 扩展品种发现

通过 `Client.GetInstruments()` 获取扩展服务器可分页提供的全局品种表。查询不会自动更新[港股归属表](#港股归属表)。`MarketClient` 自动使用扩展连接，也可以直接调用 `ExConn.GetInstruments()`。分页扫描时检测到连接更换会返回可重试的 `io.ErrUnexpectedEOF`，重试从查询总数开始。

当覆盖报告末尾的一页少于请求条数、下一页为空时，SDK 在同一连接复查最后读到的品种、首个空偏移、报告末条偏移和总数。复查通过后返回实际读取的品种，并在连接日志记录服务器、报告数和实读数。其他缺页、请求失败或复查矛盾仍返回错误。扩展市场的 `GetCodeAll`、`GetCode` 和 `GetCount` 使用这个可读列表。

### 港股归属表

同一进程的所有连接和连接池共享港股归属，默认只保存在内存中。要跨重启复用，在启动时通过 `MarketHK` 或 `MarketHKFund` 注册一次文件存储即可。两者共用同一张表。注册只读取本地文件，无需调用 `GetInstruments()`。

```go
if err := protocol.MarketHK.Use(protocol.FileStore("./output/markets")); err != nil {
    return err
}
```

港股指数、沪深北和美股等不支持归属配置的路由会返回错误。文件存储只写 `dir/hk.json`，内容是五位数字代码到协议市场编号的映射，例如 `{"00700":31,"02800":49}`。文件不保存报价、归属来源和过期时间。

- 查询简写时，SDK 通过 `InstrumentLookup.Probe(ctx, check)` 合并同一代码的并发探测。唯一确认的归属立即供在线和离线查询使用。取消查询会停止等待，已经开始的保存继续执行。写盘失败会记录警告，保留内存结果。
- 批量更新时，应用取得完整的 `GetInstruments()` 结果后调用 `protocol.MarketHK.Use(protocol.WithInstruments(items))`。香港市场接收 31 和 49 的五位数字代码。同一代码以本次最后一条记录为准，可纠正历史探测结果。未出现的代码继续保留。配置目录后，批量导入会先原子替换文件，成功后再更新内存。
- 显式传入的品种快照优先于共享表，完整市场键直接指定路由。两者都不会修改共享归属。

应用也可以实现 `protocol.AssignmentStore`，通过 `protocol.MarketHK.Use(protocol.WithStore(store))` 接入。加载时调用 `Load("hk")`，更新时 `Save` 收到整张表的副本。同一市场的存储调用串行执行。自定义存储应自行限制读写耗时，避免阻塞后续导入或存储切换。回调中不要再次更新该市场的归属。`WithStore(nil)` 会解除存储并清空内存表，保留原文件。

同一目录由一个进程负责写入。重新加载会替换内存表，文件损坏时返回错误并保留旧表。首次升级没有 `hk.json` 时可[兼容读取旧归属文件](v2-migration.md)，下次确认新代码或导入有效港股记录时写入统一文件。

## 注册行情市场

应用启动时，用 `protocol.Register(markets...)` 一次注册同一市场简称下的所有品类对象。任一对象校验失败，整批都不会生效。注册后可直接调用 `GetKline`、`GetKlineDayAll`、`GetKlineMinuteAll` 等入口。

普通 7727 市场可用 `protocol.NewMarket(protocol.MarketDef{...})` 构造，配置可由应用从文件读入。这种定义支持分页日线（4）和 1 分钟线（8）。`Key` 同时是代码前缀和存储键，例如 `demoex` 的查询输入为 `demoex.Aa12`。它以小写英文字母开头，后续可包含小写英文字母、数字、下划线和短横线。`CodePattern` 匹配完整代码并保留大小写，证券代码最多 9 字节。`DayVolumeScale`、`MinuteVolumeScale`、`DayAmountScale`、`MinuteAmountScale` 分别声明量额倍率。通用的 `AmountScale` 可同时指定两个周期的成交额倍率。倍率为 0 表示字段缺失。

`MarketDef.Security` 指定具体品类时可用对应完整键，例如 `SecurityStock` 支持 `demoex/stock.Aa12`。若同一源日期内的分钟记录可能从 23:59 跨到 00:00，设置 `MarketDef.MinuteClockWrap=true`。

### 多个品类共用一条路由

下面用两个独立对象演示注册。`mixex.abc` 规范化为 `ABC`，命中股票。`mixex/index.IX` 命中指数，`mixex/stock.IX` 会被拒绝。两个对象共用协议编号 226、代码表和存储键 `mixex`。示例只声明扩展 K 线价格。

```go
package example

import (
    "strings"

    "github.com/injoyai/tdx/v2/protocol"
)

type mixProduct struct {
    symbol string
    kind   protocol.SecurityKind
}

func (mixProduct) Info() protocol.MarketSpec {
    return protocol.MarketSpec{
        Prefix: "mixex",
        Route: protocol.RouteInfo{
            ID: "mixex", Exchange: 226,
            Protocol: protocol.ProtocolExtended, CodeSource: protocol.CodeListExtended,
        },
    }
}

func (mixProduct) Resolve(c protocol.MarketCode, _ protocol.InstrumentSnapshot) (protocol.Instrument, error) {
    return protocol.Instrument{Exchange: c.Exchange, Code: strings.ToUpper(c.Symbol)}, nil
}

func (m mixProduct) Match(code string) bool { return code == m.symbol }

func (m mixProduct) Rules(protocol.Instrument) (protocol.InstrumentRules, error) {
    return protocol.ExtendedRules(m.kind), nil
}

func RegisterExample() error {
    return protocol.Register(
        mixProduct{symbol: "ABC", kind: protocol.SecurityStock},
        mixProduct{symbol: "IX", kind: protocol.SecurityIndex},
    )
}
```

### 实现 `protocol.Market`

- `Info() protocol.MarketSpec` 声明单个对象的 `Route`。同一简称下的对象共用 `Prefix`、`Name`、`TimeZone`、`CloseTime` 和 `Version`。同一协议编号的 `RouteInfo` 必须完全一致。注册表复制这些资料，`MarketID.Info()` 返回汇总的 `MarketInfo`。
- `Resolve` 校验和规范化代码，选择协议编号。同一路由共用首个对象的 `Resolve`，须覆盖该路由的所有品类。输入简称时从首条路由开始，可以选择同一简称下的其他路由。显式指定路由或品类时 `MarketCode.Explicit()` 为真，必须保留指定编号。可用 `InstrumentSnapshot.Resolve` 按候选市场查询。加载快照或报价探测成功后，SDK 用原始输入再次调用 `Resolve`，并校验指定的路由和品类。候选顺序不决定归属。
- `Match(code string) bool` 接收规范化后的代码主体。目标路由按注册顺序选取第一个匹配对象，再校验输入的品类键。独占路由且已由 `Resolve` 完成校验时可直接返回 `true`。
- 注册时 `Rules` 收到的 `Instrument` 只填写 `Exchange`，`Code` 为空。查询时会传入实际代码。两次返回的品类 `Security` 和竞价能力 `SupportsAuction(route.Session)` 必须一致，否则 `instrument.Rules()` 返回 `ok=false`。该方法还会按路由填入 `Protocol`。
- 手工构造只含 `Exchange` 的 `Instrument` 时，单品类路由可直接读取默认规则，多品类路由需要代码才能确定品类。`ExTradeCache.Nature` 留空时，注册路由使用各品类共同声明的默认分笔方向编码。编码不一致时返回中性方向，可显式指定 `Nature`。只有未注册的协议编号才使用原始协议的默认方向编码。

`Resolve`、`Match` 和 `Rules` 必须支持并发调用。改变代码归属或历史行情口径时更新同组的 `MarketSpec.Version`。

`protocol.Products()` 列出可用的 `前缀/品类` 键。`protocol.MarketID("sh/fund").Product()` 返回协议编号 1 和 `SecurityFund`。同一编号不能重复注册同一品类。同一简称下，若某品类对应多个协议编号，使用各自的路由键，不生成有歧义的品类键。`SecurityOther` 也不生成品类键，例如 `us/stock` 仅为路由键。

`protocol.Markets()` 按字典序列出已注册的路由键，每个协议编号只出现一次。多路由须各有独立 ID，不能占用共享简称。多品类共享的路由不能占用品类键，单品类独占的路由可以与品类键相同，例如 `hk/index`。路由名称与其他编号的市场键或名称不得冲突，比较时统一转为 Unicode 小写。数字名称保留给协议市场编号。

### 配置行情规则

标准协议可从 `protocol.StockRules()`、`protocol.FundRules()`、`protocol.IndexRules()` 或 `protocol.BondRules()` 取得基础规则，再按品类调整。扩展协议用 `protocol.ExtendedRules(kind)`。仅修改 `Security` 不会自动切换能力或倍率。读取具体证券的规则时用 `instrument.Rules()`，例如沪深基金还会指定报价精度和分时价格除数。

| `InstrumentRules` 字段 | 作用 |
|---|---|
| `AuctionMinute` | 允许在符合条件的标准行情路由[拆分竞价](#竞价拆分) |
| `Finance` | 标准协议允许解码财务报文。用 `SupportsFinance()` 查询，实际覆盖取决于行情源 |
| `MinuteClockWrap` | 扩展行情统一 `Time` 在同一日期内仍可能跨午夜。用 `MinuteClockWraps()` 查询 |
| `Day9VolumeScale` | 标准类型 9 的量纲与当前日线不同才填写。零值使用 `Day.VolumeScale` |

日线和分钟量分别通过 `Day.VolumeScale` 和 `Minute.VolumeScale` 配置。扩展分页行情用 `DayAmountScale`、`MinuteAmountScale`、`LongAmountScale` 和对应的 `Fields.Amount` 声明金额。扩展区间报文使用 `RangeAmountScale` 声明持仓槽中的金额。成交额可用时，分页和区间规则的 `AmountField` 均为 `AmountInAmount`，直接读取解码后的 `Amount`。`AmountScale` 只用于解码。

可注册的范围取决于已有请求与响应格式。接入新的报文格式需增加相应的解码器。

## 统一返回规范

`Client` 负责查询，`Resp` 只保存结果。返回对象可以在本地转换数据，不持有客户端、请求上下文或分页游标，也不会发起后续请求。应用决定查询范围、更新进度以及如何存储和展示数据。

统一查询的业务字段在不同市场和协议下使用相同的名称、含义、单位和缺失值约定。协议专有字段保留在原始协议对象中。带有 `Count` 和 `List` 的结果始终满足 `Count == len(List)`，只统计本次返回的有效记录。

- `KlineResp.Category` 表示业务周期。日线统一为 `protocol.TypeKlineDay`（9），一分钟线统一为 `protocol.TypeKlineMinute`（7）。需要查询发包编号时，使用该品种的 `rules.Kline(category, mode).Category`。
- 普通和区间扩展 K 线都通过 `Extended` 读取协议字段。原始时间、持仓槽、成交量和结算价分别对应 `Datetime`、`Position`、`Trade` 和 `Price`。成交额可用时，`Extended.Amount` 与 `*Kline.Amount` 相等，均为原币种金额，无需再乘倍率。用 `Kline.Amount != nil` 区分实际零金额和字段缺失。
- `GetKline` 只取指定偏移的一页。需要全部可用历史时使用 `GetKlineAll`，需要按条件停止时使用 `GetKlineUntil`。两者都由 SDK 自动翻页并返回合并结果。

例如，按日线从近到远查询，读到指定日期或更早的第一条记录时停止。结果包含命中的记录。

```go
days, err := c.GetKlineDayUntil("hk/stock.00700", func(bar tdx.Kline) bool {
    return bar.Time <= "2026-10-09"
})
if err != nil {
    return err
}
for _, bar := range days.List {
    fmt.Println(bar.Time, bar.Close)
}
```

## 数据契约

- 标准行情 K 线的原始量槽须为能用 `int64` 表示的非负整数，成交额须为有限非负数。任一记录不符合要求或指数成交量换算溢出时，解码返回错误，整页不返回部分数据。
- `GetQuoteList` 的总成交量 `ZongLiang`、内盘 `Inner`、外盘 `Outer` 和盘口数量均按品种计，股票用股、基金用份、期货合约用张。港股股票、香港基金和中金所合约的 `Amount` 已是原币种成交额，保留报文的 float32 精度，无需再乘手数倍率或合约乘数。期货类指数（市场 42）的 `Amount` 保留报文值，不能直接与合约成交额合计。
- `GetQuoteList` 的期货合约只返回第一档。买一价量见 `Bid[0]`、`BidVol[0]`，卖一价量见 `Ask[0]`、`AskVol[0]`。其余档位为零。
- 市场 47 同时提供合约和现货指数。对 `IF300`、`IC500`、`IH50`、`IM1000` 等现货指数，`GetQuote` 和 `GetQuoteList` 的成交量、内外盘量均以股计。指数没有挂单盘口，买卖价量均为零。批量报价的成交额以元计。
- 统一价格为 `float64`，使用证券原币种/报价单位；标准 `protocol` 模型的价格与成交额也为浮点元值，整数差值在解码边界换算，扩展浮点价格保留底层精度。没有汇率换算，也不把美元、港币或指数点标为人民币元。
- 协议解码时按市场规则换算一次。统一结果、`Standard`、`Extended` 和 `StandardResponse()` 的成交量、五档数量均为 `int64`，股票用股、基金用份、转债和期货用张。标准分钟 K 线合并计算除数与倍率，原始数量 150 的股票分钟保留 150 股。标准指数日内 K 线的成交量不可用，返回 0，保留价格和成交额。标准 K 线的 `WireVolume()` 仅供核对原始报文。
- 沪市 B 股（`900xxx`）按美元报价，报价、分时和分笔价格精度为三位小数。深市 B 股（`20xxxx`）按港元报价，精度为两位小数。K 线沿用原币价格，统一成交量以股为单位。类型 9 日线量只精确到整手，每手 100 股。
- 沪市板块指数的 `TypeKlineDay` 和 `TypeKlineDay2` 都请求类型 4，日线按每手 100 股换算。日内 K 线（含区间查询）保留价格与成交额，`Fields.Volume=false`。
- 通过 `protocol.Instrument.Rules()` 获取对应证券的量价规则。`Kline(category, mode)` 返回映射后的协议周期、成交量倍率、金额字段及其倍率，普通和区间请求分别使用 `KlinePage` 与 `KlineRange`。`Day.VolumeScale`、`Minute.VolumeScale` 和 `LongVolumeScale` 分别对应日线、分钟线和周月季年线，`KlineVolumeScale(category)` 按周期选用，`HasKlineVolume(category)` 标记可用的成交数量。各自规则的 `VolumeScale` 用于报价（含五档）以及数量槽位确认为成交量的分时和分笔。成交量转换拒绝零/负倍率、负数量和整数溢出。
- 沪深北未匹配品种规则的代码仍可解析和列入名录。若 `Fields.Volume=true` 且缺少有效倍率，报价、K 线、分时和分笔查询返回错误。批量报价中任一证券校验失败，整批返回错误。
- `SecurityOther` 只表示未细分品种。美股市场 74 的名录混有股票、ETF 和指数，SDK 使用 `us/stock` 路由，保留该市场明确声明的换算倍率。对于 `Fields.Volume=false` 的接口（如标准指数分钟 K 线），仍可查询价格，`Volume=0` 表示没有可用的成交量。
- 标准指数和沪市板块指数的分时与分笔数量槽存放金额，解码分别乘 10,000 和 100 转为元。`Standard.Number`（分时）、`Standard.Volume`（分笔）和统一 `Volume` 均为 0。点位为零时仍保留金额。标准分笔未提供金额时，仅在规则同时声明价格和成交量时按 `Price × Volume` 估算。金额缺失时，`protocol.Trade.Amount` 为 0，`tdx.Trade.Amount` 为 nil。
- 沪深可转债日线统一请求类型 4，两个日线入口均返回 `Category=9`。日线、分钟 K 线、报价、分时和分笔按每手 10 张解码，周、月、季、年线按千张解码。分时价格按其解码值 ÷100，分笔在协议解码时校准为元/张。报价价格继续按代码表精度换算。
- 期权市场 6、7、8、9、67 的统一接口支持各周期 K 线及一分钟区间查询，不支持报价、分时和分笔。价格按原报价单位返回。`Volume` 和 `Extended.Trade` 在上期所和广期所商品期权中按手返回，中金所股指期权和沪深个股期权按张返回。分钟线和日线的成交量倍率为 1，周、月、季、年线的倍率为 100，换算后可能少于日线合计。成交额 `Amount=nil`。`Extended.Position` 保留各周期报文原值，日线持仓可能与收盘分钟线不同。直接用 `protocol.MEx` 解码上期所、广期所、中金所和深圳期权报价、分时和分笔时仍保留报文数量。
- 广期所商品期权日线的 `Close` 和 `Extended.Price` 分别保留收盘价和结算价。零成交日的四价可能沿用昨结算，最近一根分钟线也可能早于最近一根日线。见[广期所校对记录](market-data-audit.md#2026-12-28-广期所商品期权)。
- 上期所商品期权的夜盘和日盘共用交易日期，分钟线按报文顺序返回，跨午夜时请勿按同日时分重排。已结算日线的 `Extended.Price` 为结算价。零成交日可能缺少日线，或四价沿用昨结算价。详见[零成交与盘后记录](market-data-audit.md#2026-12-28-上期所商品期权)。
- 中金所股指期权按指数点报价。通达信日量和 15:00 分钟量可能已含盘后记录，不能再叠加盘后分笔。按收盘时点做研究时请注意[盘后量仓差异](market-data-audit.md#2026-12-28-中金所股指期权)。
- 开放式基金净值（市场 33）的日线按估值日返回每份单位净值，倍率为 1。周、月、季、年线的开高低收分别取周期内首个、最高、最低和最后一个单位净值。该字段与累计净值、场内成交价口径不同。无成交量额，`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。
- 货币型基金（市场 34）的日线返回七日年化收益率，按百分数原值读取，`1.275` 表示 `1.275%`。周、月、季、年线的开高低收分别为周期内首个、最高、最低和最后一个七日年化收益率。按服务器提供的日期返回，可能含周末，缺日不补。各基金最新日期可能不同。无成交量额，`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。
- 国内宏观指标（市场 38）的日线按观测日期返回指标原值，频率和单位随指标而异。例如 `hg.2_CPI` 以上年同月为 100，每月一条，`hg.1_GDP` 每年一条。回测时请另行核实当期数据的发布日期和修订情况。周线和年线按周期内首个、最高、最低和最后一个观测值返回。无成交量额，`Volume=0`、`Amount=nil`。不支持月线、季线、日内 K 线、报价、分时和分笔，详见[宏观指标校对记录](market-data-audit.md#2026-12-29-国内宏观指标)。
- 上海黄金日结行情（市场 46）按合约原报价单位返回价格，成交额为人民币元。`Volume` 和 `Extended.Trade` 均为千克。通达信日线舍去不足 1 千克的部分，周、月、季、年线的量槽以 100 千克为单位，SDK 已乘 100。小额成交可能出现成交量为零、成交额非零。不支持日内 K 线、报价、分时和分笔。
- 阳光私募基金（市场 56）日线四价均为该日期的单位净值。净值日期可能不连续，缺日不补。周、月、季、年线分别取周期内首个、最高、最低和最后一个单位净值。`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。详见[阳光私募基金校对记录](market-data-audit.md#2026-12-29-阳光私募基金)。
- 券商集合理财（市场 57）保留完整名录，含字母的产品代码暂不支持行情查询。六位数字代码的日线按估值日返回每份单位净值。周、月、季、年线取周期内首个、最高、最低和最后一个单位净值。不同份额分别查询，不合并份额或补齐缺日。无成交量额，`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。详见[券商集合理财校对记录](market-data-audit.md#2026-12-29-券商集合理财)。
- 券商货币理财（市场 58）按百分数返回七日年化收益率，`0.705` 表示 `0.705%`。日线可含周末，缺日不补。周、月、季、年线的开高低收分别表示周期内首个、最高、最低和最后一个收益率。无成交量额，`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。`940037` 的部分历史日值和缺日影响长周期数据，详见[校对记录](market-data-audit.md#2026-12-29-券商货币理财)。
- 中证指数（市场 62）的日线和日内 K 线返回股数及人民币成交额。`Extended.Trade` 已从百万股换算为股，`Extended.Amount` 已从百万元换算为元。原始量字段精度为百万股。周线及更长周期提供价格。
- 风控指数（市场 68）的 `GetCodeAll(protocol.ExchangeTZ)` 保留完整名录。仅 ETF 期权成交比支持 1、5、15、30、60 分钟线、日周月季年线和一分钟区间查询。日线收盘值为认购成交张数除以认沽成交张数，按比值返回。成交量为认购和认沽合计张数，日内和日线精度为万张，周线及以上为百万张。成交额从百万元换算为元。`Extended.Trade` 和 `Extended.Amount` 已换算。分钟成交量之和可能显著低于日量，详见[校对记录](market-data-audit.md#2026-12-29-风控指数)。不支持报价、分时和分笔。
- 华证指数（市场 69）按 `GetCodeAll(protocol.ExchangeBZ)` 的名录查询，区分价格指数和全收益指数。支持 1、5、15、30、60 分钟线、日周月季年线和一分钟区间查询，不支持报价、分时和分笔。价格为指数点位，日内和日线成交量从百万股换算为股，周线及以上从亿股换算为股，成交额从百万元换算为元。`Extended.Trade` 和 `Extended.Amount` 已换算。日量请直接查日线。部分指数缺日，港股通综合的收盘和量额与官网有[差异](market-data-audit.md#2026-12-29-华证指数)。
- 国证指数（市场 102）按 `GetCodeAll(protocol.ExchangeCNI)` 返回的代码查询，不自动映射深市指数代码。支持各周期 K 线和一分钟区间查询，不支持报价、分时和分笔。价格为指数点位，日线和日内成交量从百万股换算为股，周月季年线从亿股换算为股，成交额按报文值乘 1,000,000 返回原币种金额。`Extended.Trade` 和 `Extended.Amount` 已换算。分钟量相加可能明显低于日量，查询日成交量请直接使用日线。个别跨市场指数的分钟报文含负金额，SDK 保留源值。
- 更多其它指数（市场 105）的 `GetCodeAll` 保留原始名录。只开放六位数字中证商品指数的日、周、月、季、年线。名录中的字母代码可能重复，暂不支持行情查询。四价按指数点位返回，`Close` 取收盘点位，结算点位另有口径。无成交量额，`Volume=0`、`Amount=nil`。不支持日内 K 线、报价、分时和分笔。首个周期可能缺少早期数据，详见[中证商品指数校对记录](market-data-audit.md#2026-12-29-中证商品指数)。
- 香港金融期货（23）和香港股票期货（25）支持 1/5/15/30/60 分钟线和日周月季年线，不支持单只或批量报价、分时和分笔。两者中仅股票期货支持一分钟区间查询。日线和分钟线按张计，周线及以上按百张计，`Volume` 和 `Extended.Trade` 均已换算为张。成交额 `Amount=nil`。日线 `Extended.Price` 和 `Extended.Position` 保留报文值，不宜直接当作当日结算价和收盘持仓。金融期货的夜盘和日盘可共用交易日期，分钟线请保留报文顺序。详见[香港期货校对记录](market-data-audit.md#2026-12-28-香港期货和期权)。
- 香港创业板（市场 48）的日线和 1/5/15/30/60 分钟线按股返回，一分钟区间查询也按股返回。周、月、季、年线的原始成交量按百股计，`Volume` 和 `Extended.Trade` 已换算成股。成交额以港元计。部分证券的分钟价格和日成交量存在[跨源差异](market-data-audit.md#2026-12-28-香港创业板)。
- B股转H股（市场 43）使用独立的六位证券代码。日线和分钟线的原始数量按股计，周线及以上、报价、分时和分笔按百股计，SDK 返回股数。分笔保留原始 `Extended.Nature`，统一方向为 0。使用该市场名录查询，不会写入 `hk` 的五位代码归属表。
- 港股暗盘（市场 98）按券商分别查询，代码后缀统一大写并保留在存储键中。日线和分钟线、报价、分时和分笔按股计，周线及以上从百股换算为股。分钟线支持分页，暂不支持区间查询。分笔保留原始 `Extended.Nature`，统一方向为 0。
- 港股指数（市场 27）的 K 线返回指数点位，`Volume=0` 表示协议没有提供股数，`Extended.Trade` 同样为 0。普通和区间 K 线的 `Extended.Amount` 均已换算为原币种金额。恒指金额对应港股市场成交额，单位为港元。报价、分时与分笔的成交数量接口对该市场返回错误。
- 基本汇率（10）和交叉汇率（11）支持 `GetQuote`、1/5/15/30/60 分钟线、日周月季年线及一分钟区间查询。按名录原方向和单位报价，例如 `fx.JPYHKD` 表示每 100 日元对应的港元数。无可用成交量额，`Volume=0`、`Amount=nil`。同一交易日期内可能跨午夜，请保留报文顺序。不支持 `GetQuoteList`、分时和分笔。不同来源的[分钟标签、报价和日切](market-data-audit.md#2026-12-28-基本汇率和交叉汇率)可能不同。
- COMEX（16）、NYMEX（17）和 CBOT（18）支持 1/5/15/30/60 分钟线、日周月季年线和一分钟区间查询。不支持报价、分时和分笔。价格沿用合约报价单位，`Amount=nil`。日线和分钟线的量按张计，周线及以上的量按百张计，`Volume` 和 `Extended.Trade` 均已换算为张。分钟线沿用交易日期，跨午夜按报文顺序返回。行情可能延迟，分钟汇总高低价可能不同于日线。请勿把日收盘价直接当作结算价，或把 `Extended.Position` 当作已确认的当日收盘持仓。见[美国期货校对记录](market-data-audit.md#2026-12-28-美国期货)。
- 国际指数 K 线返回指数点位，量为 0、金额为 nil，`Extended.Trade` 为 0。报价列表可经 `GetQuoteList` 获取原始字段，单品种报价、分时和分笔的统一数量接口返回错误。
- 新三板（44）、德国股票（73）和新加坡股票（78）支持 1/5/15/30/60 分钟线、日周月季年线和一分钟区间查询，不支持报价、分时和分笔。日线、分钟线的量按股或份计，周线及以上乘 100 后返回，保留源数据的百股或百份精度。`CloseTime` 取常规分钟线末根时刻，盘后数据仍可能更新。
- 新三板普通股支持 400、430、83、87、92 开头的六位代码，B 股支持 420 开头的六位代码。市场名录还可能包含市值指标，查询前请按品类选择。`Amount` 保留原币种。详见[新三板校对记录](market-data-audit.md#2026-12-29-新三板)。
- 德国股票日内时间按柏林当地时间返回。例如原始 `2026-12-28 00:30` 对应当地 `2026-12-28 17:30`。日线和最后一分钟可能包含盘后交易。`Amount=nil`，`Extended.Position` 保留报文值。详见[德国股票校对记录](market-data-audit.md#2026-12-29-德国股票)。
- 新加坡股票名录混有股票、基金和权证，统一使用 `SecurityOther`。日线及以上的 `Amount` 按证券原币种返回，不统一折为新元。分钟线和一分钟区间 `Amount=nil`，`Extended.Position` 保留报文值。详见[新加坡股票校对记录](market-data-audit.md#2026-12-29-新加坡股票)。
- 美股日线采用实际周期 4；AAPL 单根、多根请求对比及 MSFT 样本与独立报价确认量为股。原周期 9 的量值依请求数量变化，不能用固定乘数修复。
- 美股、标准指数和板块指数的统一报价保留行情摘要，五档价量数组全零。对应的协议五档数量也为零。
- `GetQuote` 的标准报价只用 `Standard.Kline` 保存量价摘要。`Standard.Kline.Time` 为 Go 零值，直接用 `encoding/json` 编码会保留零值。报价文本省略该时间。`Standard.ServerTime` 保留 `Reserved0` 的十进制字符串，不能据此确定报价日期或新鲜度。
- 沪深基金标准报价按三位小数校准。仍需要动态精度的品种沿用代码表。
- 沪深基金的 `GetMinute` 和 `GetHistoryMinute` 返回的 `Minute.Price` 单位为元/份。`Standard.Price` 和 `StandardResponse()` 保留标准分时解码值，统一价格为该值的十分之一。例如原始解码价为 `40.77` 时，统一价格为 `4.077`。
- K 线 `Amount` 为指针。标准行情、港股主板（31）、B股转H股（43）、新三板（44）、香港创业板（48）、香港基金（49）、港股暗盘（98）、美股（74）和港股指数的日线（扩展周期 4）、1/5/15/30/60 分钟线及周、月、季、年线返回原币种成交额。扩展成交额保留源协议的 float32 精度。协议不提供金额时为 nil。期货持仓、结算价等原始字段保留在 `Extended` 中。
- 分笔公共 `Direction` 为 1 买、-1 卖、0 中性或方向未知。香港主板、香港创业板和香港基金按港股标记解码，未知标记的 `NatureName` 为空。B股转H股、港股暗盘和美股方向暂为 0，保留原始 `Extended.Nature`。国内期货继续解码开平仓性质。上述市场的扩展分笔价格按市场配置以 `Extended.Price ÷ 1,000` 转为原币种或报价单位。期货指数的分笔价格尺度待确认，公开 `Price` 为 nil。原始整数保留。
- 每条数据的 `Standard` 或 `Extended` 保留完整的对应底层结构，避免丢失涨跌家数、均价、持仓、增仓、开平性质等特有信息。
- K 线 `Time` 保留源精度：日及更长周期为 `YYYY-MM-DD`，日内周期为 `YYYY-MM-DD HH:MM`；分时／分笔为 `HH:MM`／`HH:MM:SS`。不为日线补造 15:00。K 线不再附加 `TradingDate`；历史分笔的 `Date` 仍是请求交易日期，不等同于夜盘自然日。
- 历史分时等报文不带逐条时间的布局按路由声明的交易时段从记录序号推导钟面；沪深北共用 09:30-11:30、13:00-15:00，无午休时段按连续交易生成。市场未声明时段时明确报错，不回退到沪深钟面。
- 标准日内 K 线的单页查询和协议解码保留报文时间。沪深北的 `All`、`Until`、`GetKlineRange` 在合页后按市场规则同步校正 `Time` 与 `Standard.Time`。其他市场默认保留原时间。
- 对 1、5、15、30、60 分钟线，只有同一天相邻三根依次为「11:30 减一个周期、13:00、13:00 加一个周期」时，才把中间一根改为 11:30。例如 5 分钟线的 11:25、13:00、13:05 会变为 11:25、11:30、13:05。已有 11:30、前后缺根或跨日时保持原样。判断依据为记录日期，与程序运行日期无关。
- 行情结果只保留源日期／日期时分、分时／分笔钟面时间及已确认的交易日；已移除 `TimeZone` 和 `Timestamp()`，不附加或生成 Unix 时间戳。不根据证券所在地猜测来源时区，不修改全局 `time.Local`。需要真实时刻转换时，由调用方在确认来源口径后自行处理。
- 标准原始 `Kline.Time`／`Gbbq.Time`、本地文件及同花顺适配沿用 `protocol.Location()` 的固定东八区约定；原始日线的 15:00／00:00 是内部日期标签。时间口径变更见 [迁移说明](v2-migration.md#源时间交易日与真实时刻)。
- K 线和股本事件解码校验报文中的原始日期，日内 K 线同时校验分钟数。无效记录使整页返回错误。直接调用 `protocol.GetTime` 解析无效编码时得到零值。

`Dial*` 返回的单协议连接与 `NewClient()` 门面共享基础行情与代码查询的名称、参数和返回结构。单连接绑定建连时的协议，查询另一类品种会返回协议不匹配错误，不会额外建连；混合市场查询使用 `NewClient()`。K线全部周期及 `All/Until`、完整分笔查询均返回统一类型；指数 K线自动选择解码，独立 `GetIndex*` K线入口已移除。`Until` 回调接收 `Kline`，标准跨页昨收保留在原始 `Standard.Last`。财务、除权、公司资料、集合竞价、板块及报表等标准能力已接入业务接口，门面自动选择标准连接，传入扩展品种时返回错误。这些方法只在 `StClient` 和 `Client` 中声明，使用标准返回类型。`GetFinanceInfo` 的财务金额按千元转元，股本按万股转换，股东户数保留原值。统一结果不是 `protocol.Klines`，不能直接传给现有指标、复权或存储方法；需要原始协议响应时调用 `StandardResponse()`；它返回标准协议的解码记录，K 线、分时和分笔的数量均与统一结果同单位。该方法不转换扩展数据，并检查旧 uint16 数量上限。K 线、分时和分笔都提供 `StandardResponse()`；Count 按实际 List 长度生成，缺少 Standard 原始记录时返回错误。

## 指标与本地文件的量单位适配

`KlineResp.StandardResponse()` 返回标准解码记录，数量与 `List` 同单位。计算 `VWAP()` 和写入 `.day/.lc1/.lc5` 文件时，使用 `KlineResp.Klines()` 返回的业务数量。

```go
r, err := c.GetKlineDay("sh.600000", 0, 100)
if err != nil { return err }
ks, err := r.Klines()
if err != nil { return err }
fmt.Println(ks.VWAP())
```

一分钟结果经 `Klines()` 转换时，时间、四价、成交量和成交额都取自 `List` 的业务字段。首根保留原前收，此后沿用最近一根有价格的业务收盘价。无价占位不改变下一根的前收。成交额缺失会报错，明确的零金额有效。调整业务字段时保留 `Standard`，即可用 `StandardResponse()` 读取原始协议记录。

`Klines()` 仅接受标准行情，返回副本，保留 `List.Volume` 的股数、份数或张数。150 股仍为 150 股，转债日线的 890,310 张仍为 890,310 张。转换不受旧响应的 uint16 条数限制，修改副本不影响原始记录。

本地文件读写使用同一业务单位。股票零股原样保存。指数和板块在磁盘上按手存储，写入时要求成交股数能被 100 整除，读取时还原为股。

- 股票、ETF 和可转债的区间均价可直接用统一 `List` 中的总成交额除以总股数、份数或张数。只合计同一证券、量额口径一致且字段可用的记录，分母须大于零。转债按张计算可保留不足 100 张的成交量。单分钟量额的比值可能超出该分钟高低价。核对时同时检查原始量额、每个来源的分段和精度。SDK 保留报文量额，不使用高低价反推成交额。
- 标准指数日内成交量不可用，按上例转换后 `ks.VWAP()` 返回的零值不能用作点位。指数日线成交额除以成交股数得到每股金额，也不能表示指数均价。

## 验证

离线管道测试覆盖代码解析、协议/周期路由、指数解码、混合报价排序与重复项、无需全局元数据的转债校准、分页边界、扩展列表过滤、失败传播、关闭与懒加载并发。港股日线复用 2026-10-09 原始响应及已保存的独立来源样本。新接口没有宣称所有扩展市场/字段完成准确性交叉验证。

```sh
go test -race . ./tests/... ./internal/... ./protocol/... ./extend/... ./lib/...
go test ./examples/... -run '^$'
```

验证产物和发布版本固定样本对照保存在 `output/unified-client/`，该目录不提交。
