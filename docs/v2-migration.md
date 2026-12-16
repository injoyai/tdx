# v2 迁移指南

## 独立模块 tdx-pull

SDK 模块路径仍为 `github.com/injoyai/tdx/v2`。行情连接、协议与市场规则、`extend/local`、`extend/spider` 和 `lib/gbbq` 继续使用原路径。下表中的同步、存储、元数据、导出和 HTTP 功能迁入 `github.com/injoyai/tdx-pull`。只使用 SDK 的应用无需增加依赖。

| 原路径，相对 `github.com/injoyai/tdx/v2/` | 当前导入 |
| --- | --- |
| `extend/pull` | `pull "github.com/injoyai/tdx-pull"` |
| `extend/model` | `"github.com/injoyai/tdx-pull/model"` |
| `extend/export` | `"github.com/injoyai/tdx-pull/export"` |
| `extend/metadata` | `"github.com/injoyai/tdx-pull/metadata"` |
| `extend/metadata/httpclient` | `"github.com/injoyai/tdx-pull/metadata/httpclient"` |
| `extend/httpserver` | `"github.com/injoyai/tdx-pull/httpserver"` |
| `extend/storage` | `"github.com/injoyai/tdx-pull/storage"` |
| `extend/storage/sqlite` | `"github.com/injoyai/tdx-pull/storage/sqlite"` |
| `extend/storage/storagetest` | `"github.com/injoyai/tdx-pull/storage/storagetest"` |

新模块目前仅在本地拆分，尚未对外发布。若 `tdx`、`tdx-pull` 和应用 `app` 为同级目录，可在上级目录执行 `go work init ./tdx ./tdx-pull ./app`。已有工作区时改用 `go work use ./tdx ./tdx-pull ./app`，路径按本地位置调整。`go.work` 仅用于联调，`tdx-pull/go.mod` 指定所需 SDK 版本。

旧路径不提供转发。请同步更新应用、测试和自定义存储实现中的导入，避免混用不同包路径下的具名类型。仅变更包路径时，沿用已有 SQLite 文件、CSV 布局和 HTTP 路由。变更工作目录时请核对相对数据路径。下文还保留了早期 v2 的接口和数据格式迁移记录。

以下文件路径相对 `tdx-pull` 仓库根目录。

| 内容 | 位置 |
| --- | --- |
| 同步、收盘调度、分钟回补、历史分笔和自定义市场 | `README.md`、`examples/pull/main.go` |
| 证券、股本、复权与日历 | `metadata/README.md`、`examples/GetQFQKline/main.go` |
| HTTP 服务、元数据客户端与 CSV 导出 | `httpserver/README.md`、`metadata/httpclient/README.md`、`export/README.md` |
| 数据职责、快照及资源归属 | `docs/data-architecture.md` |
| 存储契约、SQLite 旧库及自定义后端测试 | `docs/storage.md`、`storage/storagetest/README.md` |
| 公开接口、更新事件与历次升级 | `docs/public-contracts.md`、`docs/v2-migration.md` |

## 证券代码格式

SDK、HTTP、元数据查询和拉取配置中的市场键不区分大小写，规范查询输出使用小写市场键和点分隔符。沪深北默认启用 [`CompactCode` 和 `BareStock`](unified-client.md#市场中间件)，支持简称直拼六位数字，A 股还可省略市场前缀。`600000`、`SH600000`、`SH.600000` 和 `Sh/Stock.600000` 的 `QueryCode()` 均为 `sh.600000`。其他市场和完整市场键必须保留点。

| 旧输入 | 新输入 |
|---|---|
| `600000.sh`、`600000.1`、`上海600000` | `sh600000`、`sh.600000` 或 `sh/stock.600000` |
| `000001` | 默认指向 `sz.000001`，上证指数用 `sh.000001` 或 `sh/index.000001` |
| `00700.31`、`02800.49`、`HSI` | `hk/stock.00700`、`hk/fund.02800`、`hk/index.HSI` |
| `BRK.B.US`、`IF2609.CFF` | `us.BRK.B`、`cff.IF2609` |

- 标准证券列表、`CodeModel.FullCode()`、`model.StandardCode` 和股本事件使用点分隔的查询代码。股本快照以规范查询代码为键。SQLite 内部沪深北股本事件键、行情文件和调度分区保持原样。构造持久化证券时使用 `pull.ParseCode`。
- `Instrument.CodeKey()` 返回完整市场键形式，例如 `sh/stock.600000`。`QueryCode()` 可用于再次查询，保留已确定的港股路由。`AddPrefix` 仅供主动转换裸数字，返回点分隔代码。独立的交易所参数仍按 `ParseExchange` 解析。
- 沪市 `900xxx` 和深市 `200xxx` 从 `SecurityOther` 改为 `protocol.SecurityBShare`。`CodeKey()` 返回 `sh/bshare.900901`、`sz/bshare.200012` 等完整键。原有带市场的简写和存储键不变。`IsStock` 和 `GetStockCodeAll` 仍只匹配 A 股。
- 品类键由注册表生成。多品类共用路由时，路由 ID 不能占用品类键。多路由须各有独立 ID，不能占用共享简称或其他编号的品类键。注册失败不会改写存储键或迁移文件。需要变更存量路由 ID 时，先备份并为新定义准备独立数据集。

## 自定义市场定义变更

**自行实现 `protocol.Market` 的应用需要改代码。** 使用内置市场查询或单独调用 `protocol.NewMarket(def)` 的应用可保留原接入方式。完整示例见[多个品类共用一条路由](unified-client.md#多个品类共用一条路由)。

1. 每个“市场 + 品类”实现一个对象。将 `Info() protocol.MarketInfo` 改为 `Info() protocol.MarketSpec`，每个对象只填一条 `Route`。同一简称下的对象共用名称、调度和版本，同一协议编号的路由声明必须完全一致。
2. 新增 `Match(code string) bool`，将品类选择从 `Rules` 移到这里。同一路由首个对象的 `Resolve` 负责校验和规范化所有品类的代码。确定协议编号后，按注册顺序匹配规范化代码。
3. 注册时 `Rules` 要接受仅有 `Exchange`、代码为空的 `Instrument`。查询实际代码时，品类和竞价能力须与注册时一致。移除手填的 `RouteInfo.Kinds` 或 `MarketInfo.Products`。`MarketID.Info()` 仍返回汇总的 `(MarketInfo, bool)`。
4. 在启动时调用一次 `protocol.Register(stock, index)` 注册同一简称下的全部对象。单个对象仍可调用 `protocol.Register(m)`。同一编号下品类不能重复。`SecurityOther` 和跨编号重名的品类不生成 `前缀/品类` 键，查询时使用相应路由键。

`protocol.StandardRules(kind)` 已移除。按协议布局选用 `protocol.StockRules()`、`protocol.FundRules()`、`protocol.IndexRules()` 或 `protocol.BondRules()`。扩展行情继续使用 `protocol.ExtendedRules(kind)`。内置证券的实际规则通过 `instrument.Rules()` 读取。

手写 `InstrumentRules` 时，`Security` 仅声明分类。按需设置 `Finance`、`AuctionMinute`、`MinuteClockWrap` 和 `Day9VolumeScale`，见[字段说明](unified-client.md#配置行情规则)。原来依赖 `SecurityFuture` 推断跨午夜的自定义市场，须显式设置 `MinuteClockWrap=true`，通过 `protocol.NewMarket` 构造时也要在 `MarketDef` 中设置。

### 自定义市场的数据绑定

自行实现市场时，影响代码归属、量价换算或历史覆盖的改动须同步更新同组的 `MarketSpec.Version`。仅拆分对象并保留原简称、版本和有序路由定义时，定义指纹保持不变。

所有 `protocol.NewMarket` 对象均按匹配顺序计入同一份市场定义，包括单个对象。定义标识包含路由及各对象的代码模式、品类、量价配置和跨午夜设置。单对象市场的标识格式有变化。自定义市场启用日内时间换算时，报文时区和市场时区共同参与绑定。仅调整调度时间不改变绑定。

从仍有 `MarketInfo.PreferBareSymbol` 和 `RouteInfo.BareSymbols` 的旧版升级时，请删除这两个字段的读写。自定义市场的代码仍须带市场前缀。自行实现的市场即使旧字段均为零值，删除字段也会改变定义指纹。该项变化不影响内置市场或单独注册的 `protocol.NewMarket` 对象。

定义指纹不匹配时，`pull` 在拉取前报错，保留原绑定和历史数据。请备份旧库，在新数据集中重建，或核对代码归属、量价单位和历史覆盖后显式迁移。不要只改写绑定值。

## 查询与拉取边界

- 自定义 `pull.Unit` 的名称须符合 `tdx-pull/README.md` 中“实现自己的拉取流程”的命名规则。含点或使用保留字 `hi`、`unknown` 的名称会在注册时被拒绝。改名时同步调整代码前缀、存储键和调度配置。旧数据不会自动迁移。
- `pull.Config.Schedules` 只接受与拉取任务同名的键。将 `sz/stock` 改成 `sz`，保留有独立路由的 `hk/fund`。普通分钟拉取期间规则变更会在 `Retry` 预算内按新规则重拉。
- 标准行情的跨日历史分笔按固定东八区取交易日。沪深北历史分时超过 240 条时报错。扩展分时允许跨午夜，首条分钟编号必须小于 1440，后续编号必须小于首条编号加 1440。独立的 09:30 集合竞价分钟不计入历史分时。
- 扩展分笔按具体品种的 `Trade.Nature` 解码。`protocol.ExTradeCache` 新增可选的 `Nature`，按位置初始化的调用方请改用具名字段，如 `protocol.ExTradeCache{Market: 31}`。只传市场号时按市场默认编码解析。
- 港股首次 `GetQuote` 直接复用本次确认归属的有效报价。查询取消时停止等待归属保存，已开始的 `AssignmentStore.Save` 仍会完成。自定义存储须自行控制超时。
- `protocol.Trade.Number <= 0` 时，`AvgVolume()` 和 `AvgAmount()` 均返回 0。需要区分缺少单数与真实零值时，请先检查 `Number`。

## 行情写入与竞价口径

- SQLite 无需迁移表结构。自定义后端可实现 `storage.DayTailStore`，在日线提交时校验请求前的尾记录，变化时返回 `storage.ErrDayTailChanged`。仅提供 `BarStore` 时保留原调用方式，应用仍须协调同一证券的写入。
- 已拆出独立竞价的日期，切换为未拆分的首分钟回补时可能收到集合竞价冲突错误。请核对该日的拆分配置和量额，再按同一口径回补。不会自动删除竞价或修正旧库里已重复计算的分钟。

## 分钟数据与复权修正

- `Gbbq.XRXD()` 保留事件的有效小数位。升级后请用原始股本事件及日线重算缓存的复权因子和复权价，无需重拉仍保留原始精度的事件。`protocol.Factor` 增加了私有精确系数，请将按位置初始化改为具名字段，例如 `protocol.Factor{QFQMul: 1, HFQMul: 1}`。公开 JSON 字段保持原样，精确系数不会随 JSON 保存。详见[复权算法](gbbq_除权除息与复权算法.md)。

- 关闭分笔补线后，历史重扫保留原生响应缺少的本地分钟。已有合成数据且原生响应未覆盖全部旧时间点的交易日整日保留，该年继续接受复查。开启补线时，复核失败的旧日保留原记录。SQLite 查询覆盖时会返回文件系统读取错误。存储接口和表结构不变。
- `Trades.Klines(date)` 及分笔补线在当日首次有效成交前以 0 表示未知价格。使用合成线回测时，应跳过这些无成交、无价格的分钟。升级不会重算已保存的数据，已取得覆盖标记的历史日需要另行核查。
- `Klines.Merge`、`Merge241`、`pull.MinuteToPeriod` 和 `pull.MinuteToSessions` 在计算四价时跳过尚无价格的占位分钟，保留原始零价。首笔成交所在周期的开盘和最低价可能变化。受影响的旧周期 CSV 需重新导出。协议合成线的无价标记仅在内存中保留，请先合并再序列化 `protocol.Kline`。保存扩展分钟线时请保留 `Source`。
- `ApplyQFQ` 和 `ApplyHFQ` 按上一交易日的因子转换非零昨收，零值继续表示缺失。因子集不含更早交易日时仍按首日因子转换。计算区间起点的除权日收益时，请在生成因子时包含前一交易日，复权后再裁剪输出。
- 北交所代码报表为空、仅有注释或存在损坏行时，整次快照获取失败。只有获取成功才应替换旧目录。
- 已移除 `protocol.FixKlineTime` 和 `TradingSession.LunchTimeFix()`。直接构造 `protocol.KlineCache` 时请移除 `Session` 字段。沪深北日内 K 线使用 `All`、`Until` 或标准区间查询即可自动校正午休时间，删除合页后手动修正的调用。单页和 `stop` 仍使用报文时间。
- 原生分钟回补会核对跨快照的午休时间。只有市场规则和原生量价都匹配时才合并为一个时间点，无法判定时返回冲突。旧库已经同时存有两个时间点时不会自动删行，需结合原始报文复核。
- 自定义分钟处理后，指标和本地文件请用 `KlineResp.Klines()`。它使用处理后的一分钟时间、四价和量额，金额缺失时返回错误。读取原始记录请用 `StandardResponse()`。
- 自行合页时，先按报文时间排序去重，通过 `instrument.Rules()` 取得规则。若 `fix := rules.KlineTimeFix(category)` 非 nil，将相邻三根标准协议时间传给 `fix(prev, current, next)`，用返回值更新中间一根时间。已有 11:30 或上下文不足时保留 13:00。
- 将 `bars := ks.Merge241(n)` 改为 `bars, err := ks.Merge241(n)`，检查错误后再使用结果。周期为正时，空记录、同一天内重复的分钟、标准 241 个时刻以外的分钟都会返回错误和空结果（`nil`）。例如原生 K 线的 13:00 无法直接归入 11:30 或 13:01，请先核实来源。
- `metadata.Gbbq.GetEquity` 和 `GetXRXDMap` 统一按北京时间确定交易日。用 UTC 等时区表示同一事件不再改变股本生效日和除权日期键，原始事件时间和复权公式保持不变。

## 公开接口契约收敛

本轮开发版接口直接调整，不新增旧名称转发：

| 原用法 | 当前用法 |
| --- | --- |
| 直接访问具体连接的 Client／Wait／Logger／Event，调用 Reset／Restart／Read 等上游方法 | 内部字段已私有化；连接仅保留业务接口、SendFrame、Write 系列及 Done／Closed／Err／GetKey。协议与日志配置通过构造选项传入，关闭使用 Close |
| `update.StartTimer` | 已移除。由应用安排定时任务，见[定时任务迁移](#定时任务迁移) |
| protocol.Kline.RiseRate() 返回百分数 | 接收 (ratio, available)，0.01 表示 1%；需要百分数时显式乘 100。区分不可用和真实零涨跌 |
| metadata.NewCodes(records)／index.Update(records) | 构造接收 (*Codes, error)，替换检查 error；输入须为规范且不重复的沪深北记录，失败保留旧索引，nil 列表有效 |
| model.KlineDay／KlineMinute.Amount 为 float64 | 改为 *float64，未知为 nil，真实零传入零值地址；SQLite 保存为 NULL，原列名和表布局保留，不改写历史零值 |
| 同花顺组合接口要求 tdx.Client | 改为 spider.DaySource，只需实现 GetKlineDayAll；完整 Client 仍可直接传入 |

周期聚合遇到未知金额时结果仍未知，不返回不完整金额之和。原有合法量价、周期便捷入口和本地文件单位不变。旧库的零值无法仅凭数值恢复其原有效性，保留已有值，由应用按明确范围另行核对。

## 存储与元数据边界修复

| 入口 | 当前行为与迁移影响 |
| --- | --- |
| SQLite 行情路径 | 在读写前拒绝越界市场路径和不安全文件名；自定义 `A/B` 返回错误，避免覆盖 `A-B`。期货查询使用 `cff.IF2609` 等点分隔写法，存储文件名保留合约的大小写区别；旧 source-time-v1 目录拒绝打开，须使用新目录；分钟年份限 1..9999。旧碰撞文件不自动修复 |
| httpserver.CodesSource | 改为只要求 `Snapshot() model.CodeModels`，自定义来源须提供完整独立副本；`*metadata.Codes` 可直接传入 |
| `/codes` | 一次快照返回全部证券，包含债券／其他品种，顺序改为输入快照顺序；分类路由也只读取一次快照，空分类返回 `[]` |
| httpclient.FetchCodes | 完整校验规范沪深北代码、重复证券和空行，非法响应返回 nil 和错误；空列表／null 仍有效 |
| pull.UpdateContext | 等待同一 Service 的前一轮更新时也可取消或超时，不影响活动任务 |
| local.ReadDay／ReadMinute1／ReadMinute5 | 截断、非法日期／时分、非有限值、股票零股无法无损转换为整数手时返回错误，不返回部分记录；合法量价和占位规则不变 |
| SQLite Identity | 使用解析符号链接后的绝对根目录；目录别名身份一致。旧相对路径完成键可能触发一次增量复查，旧键保留 |

路径限制与旧库边界见 `tdx-pull/docs/storage.md` 的“文件与旧库”。

## 遗留接口收敛

本轮直接调整开发阶段接口，不保留旧入口转发。

| 原用法 | 当前用法 |
| --- | --- |
| 自定义 ClientPool 只实现 Do | `tdx.ClientPool[T]` 要求 `DoContext(context.Context, func(T) error) error`，池负责取消等待和绑定请求视图 |
| pull 强制使用 ExConn 并发送品种帧 | 使用 `tdx.ExClient.GetInstruments`，SDK 完成扩展全局分页及完整性校验 |
| sqlite.NewUpdate、UpdateStore、Record、标记键 prefix | 已删除；PullStore 内部实现 LoadUpdate/SaveUpdate，updated.db 及 update 表的 Key/Time 列不变 |
| httpclient.DialCodesHTTP/DialGbbqHTTP、CodesHTTP/GbbqHTTP、Update/Close | httpclient.New(address, client)，再显式 FetchCodes(ctx)/FetchGbbq(ctx)；应用安排刷新和快照发布 |
| ListenCodesHTTP/ListenCodesAndGbbqHTTP | CodesHandler(index, equity)，挂载到应用管理的 http.Server |
| export.KlinesToCSV(..., protocol.Klines) | 传入 []tdx.Kline；统一成交量直接按股导出，未知成交额留空 |
| export.TradesToCSV(..., protocol.Trades) | 传入 []tdx.Trade；方向 1/-1/0 映射到原 CSV 的 0/1/2，未知价格／成交额留空 |
| downloader.Pull(ctx, code) | Pull(ctx, startYear, endYear, code)，明确指定年份范围（含两端） |
| model.CodeModel.Price | 已删除，标准报价精度只由连接内部处理 |
| tdx.DialPoolFunc | 已移除。以标准池为例，应用需要工厂时可声明 `func() (tdx.ClientPool[tdx.StClient], error)` |
| protocol.Message | 已移除；发送协议请求直接使用 *protocol.Frame |
| protocol.KlineReq 及其 Bytes | 使用 protocol.MKline.Frame(category, code, start, count)，code 包含交易所前缀 |
| protocol.GetPrice、CutInt、CutInt64 | 已移除宽松解码入口；协议消息使用对应 M*.Decode，内部统一校验变长整数的边界和结束位 |
| protocol.String、GetHourMinute、tdx.IntegerDay | 已移除孤立工具；通用字节和日期处理由应用按自身输入契约完成 |
| protocol.Kline.Amplitude | 使用 MaxDifference，仍返回 High-Low 的价差，单位不变 |

`Pool[T]` 保留 Get、Put、Do、Go。同步业务通过 DoContext 借用，原生客户端支持取消等待连接、等待响应和后续分页。pull.UpdateContext 在任务边界检查取消，取消后不继续提交行情或完成标记。行情存储接口本身没有新增 context 参数。

CSV 保留原表头、UTF-8 BOM 和列顺序，分钟合成保留沪深 241 根、竞价及午休规则。日线源时间只有日期，导出时间列为空；CSV 表头仍适用于人民币、股数口径。指标、复权和本地文件编码继续按其整数手契约使用 KlineResp.Klines；复权／本地文件结果导出时按来源契约显式转回统一股数，不能将协议数量直接当作股数。HTTP 原始 JSON 格式和 SQLite 数据布局不变。

## 元数据获取与存储解耦

`Service.SyncCodes`、`SyncGbbq`、`SyncWorkdays` 改名为 `FetchCodes`、`FetchGbbq`、`FetchWorkdays`，只获取并校验快照，不写入存储。失败返回零值快照。`storage.CodesStore`、`GbbqStore`、`WorkdayStore` 及 Config 同名字段删除，不保留转发接口。

只获取元数据时配置 Pool 即可。需要持久化的调用方在 Fetch 成功后显式调用 SQLite 的 ReplaceCodes、ReplaceGbbq、SaveWorkdays，或使用自己的保存方式。标准证券自动发现改为 ListCodes(ctx)，指定 Codes 时可省略。SQLite 元数据文件、事务和范围替换规则不变；不删除或迁移已有数据。

## 连接依赖升级到 ios v2

使用 `tdx.NewClient`、`tdx.Dial*` 和 `tdx.With*` 的常规调用方式不变。显式引用 ios 的调用方需要改用 `github.com/injoyai/ios/v2 v2.0.16`，v1 和 v2 的函数类型不能混用。

| 自定义代码 | 迁移方式 |
| --- | --- |
| `ios.DialFunc`、`ios.ReadWriteCloser` | 从 `github.com/injoyai/ios/v2` 导入，适用于 `tdx.DialWith` 和 `tdx.DialExWith` |
| `client.Option`、`*client.Client` | 从 `github.com/injoyai/ios/v2/client` 导入 |
| 原生连接事件 | 使用 `client.WithConnect(func(c *client.Client) { … })`，回调不再返回错误。重连间隔用 `c.OnReconnect(fn)` 设置 |
| 原生连接标识及消息 | 使用 `c.Key()` 和 `msg.Bytes()`。tdx 连接仍提供 `GetKey()` |

首次握手失败会由拨号函数或触发建连的查询返回。已启用重连时，重连握手失败只关闭当次传输，后续继续重试。握手失败时也可能触发 `WithConnect`，请以拨号或查询结果判断是否成功。

原生 `WithConnect` 和 `WithDealMessage` 回调会追加执行。SDK 在同步连接回调全部返回后才放行业务写入和心跳。请及时返回，避免在回调内同步等待同一连接的请求。报表和板块文件的 `BlockInfoResp.Data` 与消息回调收到的原始帧各自持有独立数据。

ios v2.0.16 会忽略 `client.WithWriteWith` 转换函数返回的错误。若要在写入前拒绝发送，请通过 `c.OnWrite(func(write func() error) error { … })` 返回错误，只在允许发送时调用 `write()`。

## 日志改为标准库

tdx、扩展包和定时任务使用 log/slog，默认日志跟随应用的 slog.Default。新增 WithLogger(*slog.Logger) 设置独立连接日志；nil 回到默认日志，SDK 不修改全局配置。不新增日志接口或独立日志包。

通讯读写使用 Debug 级别和结构化 prefix/data 字段，保留 HEX／UTF8 编码及 WithDebug、WithLevel 配置。原 ios 把 LevelNone=0、LevelAll=999 直接转换为旧 logs.Level，导致关闭／全部的实际过滤相反；本次修正为 LevelNone 关闭、LevelAll 允许全部，再由 slog Handler 筛选。现有 LevelInfo、LevelRead、LevelWrite、LevelError 等常量值不变。默认 slog Handler 不输出 Debug，查看原始帧须启用 Debug Handler 和对应通讯级别。

示例查询结果使用 fmt 输出到 stdout，诊断通过 slog 输出，默认到 stderr；结果不再带旧日志前缀或依赖 Debug 开关。示例自身的参数校验和执行错误以 exit 1 结束，替代原 panic／exit 2，资源在返回错误时先关闭，不再打印预期错误的 panic 堆栈。标准 flag 的语法错误仍返回 exit 2，-h 仍返回 0。协议数据、重试等待和错误传播不变。

连接日志保留 tdx 的级别值和读写过滤。请将 `tdx.WithLevel` 与 `tdx.Level*` 配套使用。原生 `client.WithLevel` 使用 `github.com/injoyai/ios/v2/module/common` 的级别值，读写共用 Debug。连接配置见 [日志说明](unified-client.md#日志)。

## 移除通用工具与拨号函数类型

| 移除的入口 | 迁移方式 |
| --- | --- |
| `tdx.DialClientFunc` | 使用 `func() (tdx.Client, error)`。`tdx.NewPool` 仍可直接接收返回具体客户端类型的工厂函数。 |
| `protocol.I64Sqrt` | 需要整数平方根时由调用方实现或使用 `math/big.Int.Sqrt`。旧函数对非正数返回 0，负数须先处理。 |
| `protocol.FloatUnit` | 仅展示金额时可使用 `protocol.FloatUnitString`。需要分别取得数值和单位时，由调用方处理原有的万、亿两级缩放。 |
| `lib/zip.Encode`、`lib/zip.Decode` | 通用 ZIP 操作可使用标准库 `archive/zip`。股本文件的 `gbbq.Download`、`gbbq.DownloadAndDecode` 仍自动解压。 |

## 移除区间收益计算

`extend.DoIncomes`、`extend.Income` 和 `extend.Incomes` 已移除。请删除根包 `github.com/injoyai/tdx/v2/extend` 的导入。需要区间收益时，由调用方选取基准日和目标日并计算。`extend/local` 和 `extend/spider` 的导入路径保持不变。

单根 K 线的 `protocol.Kline.RiseRate()` 仍返回涨跌比例及可用性，以昨收为基准，缺少昨收时使用开盘价。显示百分数前先检查可用性，再将比例乘以 100。

## 定时任务迁移

`github.com/injoyai/tdx/v2/lib/update` 已移除。应用通过自己的调度器调用 `pull.Service.UpdateContext(ctx)`。`tdx-pull` 的 `Schedule` 仍按市场时区、收盘时间和延迟计算更新边界，不启动定时任务。

如需延续旧行为，先校验带秒的东八区定时表达式，立即执行一次更新，成功后再开始调度。同一任务避免重叠执行，定时更新失败时按原尝试次数重试，间隔五分钟。停止时取消重试等待，并在正在执行的更新结束后释放资源。

## 完成标记统一存储

`update.Store`、`update.Tracker`、`update.NewWithStore` 和 `pull.Config.Tracker` 已删除，不提供兼容包装。

行情调用方只配置 `pull.Config.Store`。`storage.BarStore` 直接定义 `LoadUpdate(key) (unix int64, has bool, err error)` 和 `SaveUpdate(key, unix) error`，已有行情后端无需改方法签名。pull 按市场计算更新边界，读取完成时间并比较 `has && unix >= cutoff.Unix()`。市场任务全部成功后保存本轮开始时选定的窗口边界 `cutoff.Unix()`。读写错误继续返回，失败不会被视为完成。

任务键按当前市场计算，排除其他市场的代码、调度和定义。原多市场任务或含其他市场调度的任务，升级后首次调用可能多执行一次增量检查。旧标记保留，行情数据和年度覆盖无需迁移。

原来为其他业务使用 Tracker 的调用方，应在应用自己的存储中管理标记和业务边界。sqlite 的标记组件已收为 PullStore 内部实现。SQLite 的 `updated.db`、`update` 表和 Key/Time 列保持不变。原先单独通过 Tracker 保存到其他数据库的标记不会自动迁入行情 Store，首次调用可能重新执行增量检查。

## 扩展能力目录

早期 v2 曾将共享模型、查询和存储从 SDK 根目录移到 `extend` 下。现在可直接迁到[独立模块 tdx-pull](#独立模块-tdx-pull)，无需经由中间路径。

| 早期导入路径 | 当前导入路径 |
| --- | --- |
| `github.com/injoyai/tdx/v2/model` | `github.com/injoyai/tdx-pull/model` |
| `github.com/injoyai/tdx/v2/metadata` | `github.com/injoyai/tdx-pull/metadata` |
| `github.com/injoyai/tdx/v2/storage` | `github.com/injoyai/tdx-pull/storage` |
| `github.com/injoyai/tdx/v2/storage/sqlite` | `github.com/injoyai/tdx-pull/storage/sqlite` |
| `github.com/injoyai/tdx/v2/extend/metadatahttp` | `github.com/injoyai/tdx-pull/metadata/httpclient` |

HTTP 客户端包名从 `metadatahttp` 改为 `httpclient`，使用 `New` 和显式 `FetchCodes/FetchGbbq`，应用负责安排刷新。SDK 源码分组见[目录说明](structure.md)。

## 统一同步、存储与纯内存查询

这是公开接口重构，不保留旧自动更新构造和 manage。

原 extend/codes、extend/gbbq、extend/workday 合并到 `github.com/injoyai/tdx-pull/metadata`，分别使用 metadata.Codes、metadata.Gbbq、metadata.Workday；三个对象仍独立构造，不提供旧导入路径或转发层。原 codes.Interface、gbbq.Interface 已移除，调用方按实际需求声明接口；HTTP 服务的最小代码查询接口为 httpserver.CodesSource。internal/gbbq 的计算已并入查询实现，lib/gbbq 继续独立负责文件下载、解密和解析。

| 原入口 | 当前方式 |
| --- | --- |
| codes.New(选项或记录...) | metadata.NewCodes(records)，纯内存代码索引 |
| codes.Base / NewBase / internal/codecache | 合并为 metadata.Codes / metadata.NewCodes(records)，空索引用 metadata.NewCodes(nil) |
| codes.CodeModel / CodeModels | 直接使用 model.CodeModel / CodeModels |
| pull.Code / KlineDay / KlineMinute / MinuteCoverage / MinuteEmptyScan，sqlite 同名别名 | 直接使用 model 对应类型；不再由同步器或后端重导出 |
| pull.MinuteSourceTrade | model.MinuteSourceTrade |
| pull.Store | storage.BarStore；Config.Store 字段保留 |
| gbbq.New(选项或事件...) | metadata.NewGbbq(events)，纯内存事件查询与复权 |
| workday.New(选项或快照...) | metadata.NewWorkday(model.WorkdaySnapshot)，纯内存日历 |
| 元数据 WithClient / WithDB / WithStore / WithSpec / Close | 已移除；pull.Fetch* 获取快照，应用自行决定持久化 |
| 各元数据包的 Store / SQLStore | 不再要求元数据存储接口；可直接使用 storage/sqlite 的具体方法 |
| manage.New / InitGbbq / AddWorkdayTask | 已删除；应用创建资源、安排任务、发布快照 |
| Config.CodeCache | ListCodes(ctx)；指定证券时可省略 |
| Config.Gbbq | 已删除，原始行情不回填派生字段 |
| QFQKlineDay / HFQKlineDay | Client 获取行情，再调用 metadata.Gbbq.QFQ / HFQ |
| GetTurnover 的标量返回 | Turnover 返回 (value, available)，区分未知与有效零 |
| pull.Trade.CodeCache | CodeName func(string) string；Workday 接收 RangeYear 接口 |
| update.NewSQLStore / update.Record | 行情通过 BarStore 读写完成标记；SQLite 标记实现为 PullStore 内部细节 |
| 独立数据库模块 | `github.com/injoyai/tdx-pull/storage/sqlite`，其他后端由应用实现接口 |

`pull.New` 不启动定时任务。仅配置 `Pool` 获取元数据时，构造服务不联网。配置 `Store` 后，解析 `hk.00823` 等指定代码可能通过 `ExPool` 查询品种表，可用 `pull.NewContext` 限制查询时间。

显式调用 FetchCodes、FetchGbbq、FetchWorkdays 获取元数据，或 UpdateContext 同步行情。元数据获取成功返回经过完整性校验的快照，失败返回零值。应用决定是否持久化及何时发布。使用 SQLite 时显式调用 ReplaceCodes、ReplaceGbbq、SaveWorkdays，数据与刷新时间仍在单次事务中提交。

共享业务模型位于 model。代码记录不再包含数据库 ID、InDate、EditDate，HTTP 代码 JSON 同步移除这些字段；日线不再含 FloatStock、TotalStock、Turnover。保留原始行情的源时间和量价口径，SQLite 旧额外列不会自动删除。新合并后端 sqlite.New(dir) 在 metadata.db 保存元数据；旧独立元数据库和不带覆盖信息的 workday 表不会自动搬迁／推断覆盖范围。

HTTP 元数据服务通过 CodesHandler(index, equity) 接收现成查询快照，由应用监听和关闭。metadata/httpclient.New 不联网，FetchCodes(ctx)/FetchGbbq(ctx) 显式获取完整查询快照。股本响应须包含有效代码和日期，事件代码须与所在分组一致；通过 metadata.NewGbbq 完整校验后返回，由应用成功后发布。空对象或 null 仍表示空快照。

接入方法、数据架构和存储契约见[独立模块文档索引](#独立模块-tdx-pull)。

SDK 模块路径为 `github.com/injoyai/tdx/v2`，根包名仍为 `tdx`。下面的旧入口已移除，不再提供兼容别名。

## 市场默认时区与收盘后更新

`protocol.MarketInfo` 新增 `TimeZone string`，由 `MarketID.Info()` 返回市场定义中的 IANA 时区，供调用方调度使用。国内市场及当前国内期货为 `Asia/Shanghai`，港股及港股指数为 `Asia/Hong_Kong`，美股为 `America/New_York`。对应关系及查证来源见 [统一接口文档](unified-client.md)。

`MarketID.Info()` 返回 `(MarketInfo, bool)`，未知市场返回空资料及 `false`。国际指数市场 12 跨多个来源地区，`TimeZone` 和 `CloseTime` 留空。通过 pull 同步时为 `protocol.MarketInternationalIndex` 设置 `Config.Schedules`。

`MarketInfo` 同时新增 `CloseTime string`（当地 `HH:MM`，不含延迟）：国内为 `15:30`，港股股票、基金及指数为 `16:10`，美股为 `20:00`（包含盘后）。pull 对香港市场默认延迟 20 分钟，其他有默认调度的市场延迟 5 分钟。若应用原来仅在 `16:15` 调用普通更新，请改在香港当地时间 `16:30` 或之后、当天午夜之前调用。显式配置的 `Config.Schedules` 仍优先。普通更新在允许时间前跳过请求，之后按市场每天成功一次。不再使用整体完成标记或固定东八区 15:01 边界。`Update(true)` 仍保留市场级去重，允许提前拉取；提前标记不阻止当天收盘后的更新。`pull.Config.Workday` 已移除，调用方删除该字段，不再按中国日历过滤跨市场更新；`pull.Trade` 的历史交易日历使用不变。详情见 `tdx-pull/README.md` 的“收盘后更新”。

`MarketSpec`、`MarketInfo` 和 `MarketDef` 增加 `SourceTimeZone`，结构体字面量请使用字段名。该字段声明扩展日内 K 线、历史分时及历史分笔的来源时区，统一结果使用市场的 `TimeZone`。自定义市场的时区与[数据绑定](#自定义市场的数据绑定)共用同一声明。使用示例见 [统一接口文档](unified-client.md)。

扩展历史分时 `GetHistoryMinute` 保留请求日期。美股返回纽约当地时分，调用方应移除重复换算。实时分时 `GetMinute` 没有日期，仍返回源时区的时分。两者的 `Minute.Time` 均为 `HH:MM`。读取原始 `ExMinuteTick` 时，跨午夜的 `Hour` 可以超过 23。

扩展历史分笔的 `Trade.Date` 保留请求日期，`Trade.Time` 按市场声明换算为当地时分秒。实时分笔缺少日期，保留源时分。分钟编号应在 0–1439，越界时整次查询返回错误。分笔秒数按 `Trade.Nature` 解码，除 `TradeFutures` 外均补 `00`。读取原始成交标记请用 `Extended.Nature`。

美股分钟中间件的 `day.Trades()` 现在与 `day.Bars` 一样使用纽约当地时间。普通查询和指定日期回补均按纽约日期选择实时或历史分笔。若自定义中间件曾自行换算实时分笔，请移除该换算。

## 成交量统一为最小单位

`Quote`、`KlineResp`、`MinuteResp`、`TradeResp` 移除 `VolumeUnit`，`VolumeUnknown` 和 `protocol.VolumeUnit` 枚举也移除。统一成交量及五档买卖量使用股票股数、期货合约张数；HTTP、分页结果和停止回调使用相同口径。调用方删除原先依据单位再乘 100 的代码，避免重复转换。原始 `Standard/Extended/RangeExtended` 与 `StandardResponse()` 保留各自的协议单位；指标或本地文件编码使用 `KlineResp.Klines()`，由它将统一股数转为整数手。

`protocol.KlineInfo.VolumeUnit` 改为换算倍率 `VolumeScale`。报价以及原始槽位提供成交量的分时和分笔使用 `InstrumentRules` 下对应的 `Quote`、`TimeShare`、`Trade` 规则。标准指数日、周、月、季、年线的解码量乘 100，与统一报价口径一致。标准指数分时和分笔的调用方改读 `Amount`，其中分时原始量乘 10,000、分笔原始量乘 100，单位元，两者的 `Volume` 均为 0。旧版 SDK 已入库的记录需在受影响范围内重新获取。期货倍率为 1。

沪深北未匹配品种规则的代码不再默认将成交量乘 100。解析和代码名录保持不变，缺少成交量倍率的报价、K 线、分时及分笔查询会返回错误。批量报价只要包含一项此类代码，整批失败。调用方按所需接口检查 `Fields.Volume` 和 `VolumeScale`，避免仅凭 `SecurityOther` 排除已声明倍率的市场。升级不会改写已存数据，旧记录的实际单位需按品种和接口核实。

配置和存储字段中的市场键类型改为 `protocol.MarketID`。`MarketID.Info()` 读取市场资料及其全部协议路由。单个编号的协议及代码表配置从 `Exchange.Route()` 读取。量价规则从 `Instrument.Rules()` 读取，按周期和报文布局调用 `rules.Kline(category, mode)`。港股股票、基金、指数共用 `hk` 市场定义，各自的拉取和存储键仍对应 31、49、27。

内置和应用市场通过同一注册表接入，见[自定义市场定义变更](#自定义市场定义变更)。协议类型由路由声明，`Instrument.Rules()` 会填入该协议。升级时移除 `extend/pull/market` 导入和相应的 `market.Register()` 调用，应用专有拉取流程继续使用 `pull.Register(Unit)`。

市场中间件统一通过 `MarketID.Use` 注册。以下旧入口已删除。

| 旧调用 | 新调用 |
| --- | --- |
| `id.UseMinute(steps...)` | `id.Use(steps...)`，展开的切片改用 `[]protocol.MarketMiddleware` |
| `id.SetMinuteMiddlewares(steps...)` | 在启动时选好需要的步骤，使用 `id.Use(steps...)` 注册一次 |
| `id.SetMinuteMiddlewares()`、`id.ResetMinuteMiddlewares()` | 删除清空、重置调用。只给需要的市场或品种注册步骤，缩小范围时修改配置后重启 |
| `protocol.LoadInstrumentMarkets(dir)` | `protocol.MarketHK.Use(protocol.FileStore(dir))` |
| `protocol.ImportInstruments(items)` | `protocol.MarketHK.Use(protocol.WithInstruments(items))` |

[市场中间件](unified-client.md#市场中间件)的每次调用都要检查错误。分钟步骤只能追加，`Use()` 不会清空配置。原先先给整个市场注册、再对某些品种清空的用法，改成仅给目标品种注册。例如只给沪市股票补线时，使用 `protocol.MarketID("sh/stock").Use(protocol.TradeFallback)`。不支持的内置步骤会使整批注册失败。

存储和名录分开注册，先加载存储，再按需导入。SDK 不再遍历所有注册市场调用 `Import`，自定义市场的导入逻辑由应用自行调用。

SDK 已移除港股内置代码表。数字港股的 `ParseInstrument` 和 `DecodeCode` 在缺少协议编号时返回需要品种快照的错误。在线确认和名录导入的归属由港股股票和基金共享，`protocol.ResolveInstrument(code, nil)` 和 `pull.ParseCode` 可直接复用。没有归属时，离线调用可传入品种快照或使用 `hk/stock.00700`、`hk/fund.02800`。默认仅使用内存。

`pull.New` 在创建服务时解析并分组 `Config.Codes`，`Recheck` 不会重新解析。要让 `hk.02800` 跟随新名录更新归属，请用新快照重建服务。复用 `s.Config()` 且已配置 `ExPool` 时，也可先设置 `cfg.InstrumentSnapshot = protocol.InstrumentSnapshot{}`，让新服务重新获取快照。显式的 `hk/stock.02800` 始终指定主板，已知是基金时应使用 `hk/fund.02800`。

启动时注册[文件存储](unified-client.md#港股归属表)可读取 `hk.json`。只有新文件不存在时才合并旧的 `hk-probes.json` 和 `hk-instruments.json`，同一代码以旧导入文件为准。首次成功保存后只读取和更新 `hk.json`。旧文件保留原样，旧版本无法自动读取新文件中的后续更新。

`InstrumentRules` 补充显式行情支持声明。查询报价、分时和分笔前读取各自的 `Supported`，查询 K 线使用 `rules.Kline(category, mode).Supported`。自定义市场填写 `KlinePeriods`、`RangePeriods` 和各类行情的 `Fields`，并为可用数量及价格字段配置换算参数。价格、成交量和成交额分别通过 `Fields.Price`、`Fields.Volume`、`Fields.Amount` 声明。需要从记录序号推导分钟钟面的布局还须在路由声明 `Session`，沪深北共用 `DomesticSession`；未声明时段的市场会报错，普通分钟查询不受影响。港股指数和国际指数的历史分笔会在读取日期范围和日线之前报不支持错误。


扩展一分钟的 `rules.Kline(category, protocol.KlineRange).Category` 现在返回区间报文实际使用的 7，与 `GetKlineRange` 一致。分页仍使用 8。自定义扩展市场用 `RangePeriods = 1 << protocol.TypeKlineMinute` 声明区间能力，原有的一分钟别名 8 也可识别，零值仍表示禁用。

将旧的 `InstrumentRules.SplitAuction` 和 `TradeFallback` 布尔字段改为有序列表 `rules.MinuteMiddlewares = []protocol.MinuteMiddleware{protocol.SplitAuction, protocol.TradeFallback}`。用 `rules.MinuteMiddlewares.Has(protocol.SplitAuction)` 判断是否启用。自定义函数通过 [`protocol.MinuteFunc`](unified-client.md#分钟中间件) 接入。`InstrumentRules` 含切片，不能用 `==` 比较或作为 map 键。中间件不参与 JSON 序列化。

注册和执行内置分钟步骤统一检查 `rules.SupportsAuction(route.Session)`。两项都需要标准协议、`protocol.DomesticSession`、一分钟分页支持和 `AuctionMinute=true`。`StockRules()` 和 `FundRules()` 已声明该能力。直接在 `Rules` 中声明不支持的步骤会导致注册失败。通过 `Use` 按路由启用时，仅对支持该能力的品类生效。

沪深北分别使用 `protocol.MarketSH`、`MarketSZ`、`MarketBJ`。A 股、B 股、指数、ETF/LOF、转债和板块指数由 `Instrument.Kind()` 区分。K 线周期和倍率通过 `Instrument.Rules()` 获取，从 `model.Code` 出发时先调用 `code.Instrument()`。期货市场键使用各自交易所简称，`Code.Code` 保存合约主体。

`KlineInfo.ToStorageVolume` 现在返回 `(int64, error)`，调用方须处理零/负倍率、负数量和溢出错误，不再对零值配置偷偷采用 ×100。期货、美股 pull 存储从旧默认 ×100 改为保留张数/股数；港股分钟 K 线采用 ×100。标准分钟 K 线不再先除 100 再乘倍率，原量槽与倍率一次组合且保留余数（量槽 150 的股票分钟仍为 150 股，旧实现会截断为 100）；受影响的历史数据应按新口径重新拉取或核对。已有数据库不自动修改，旧记录不能未经核对混用。

沪市板块指数日线的 SDK 和 HTTP `Category` 从 9 改为 4，`Standard.Volume` 保留整手数。统一 `List` 和 pull 的日线 `Volume` 从低精度手数改为股数，调用方应移除额外的手转股换算。日内 K 线的 `Volume=0` 表示成交量不可用，原量槽不能作为股数。升级不会自动改写旧库，增量更新也不会覆盖全部历史。需要统一历史口径时，按受影响日期重拉板块日线和分钟线并重新导出。旧日线乘 100 无法找回不足百手的尾数。

使用 `pull` 重拉板块日线时，调早 `StartAt` 仍会从库内最后一日续拉。可在独立的空库中拉取并核对受影响的日期范围。分钟区间回补会保留行情源未返回的本地记录，这些记录仍需单独核对。

`extend/local` 读写中证指数（`csi`）的 `.day`、`.lc1`、`.lc5` 时，文件成交量字段和 `Read*`、`Write*` 的成交量均为整数手。统一行情 `List` 中的 14,000,000 股应先无损换算为 140,000 手传给 `Write*`，文件中也写入 140,000。中证走扩展行情，不能使用仅支持标准行情的 `KlineResp.Klines()`。旧版（含 `v2.0.4-beta.2`）误按股票写入股数，大额成交量还可能超出文件上限。文件没有单位标记，请从可信数据重新生成受影响的中证文件，避免直接混读新旧文件。

沪深可转债日线改用类型 4。SDK 和 HTTP 的日线 `Category` 从 9 改为 4，`Standard.Volume` 与 `StandardResponse()` 中的成交量从千张数改为手数，每手 10 张。统一结果 `List` 和 pull 仍使用张数，调用方不要再次乘倍率。直接解码存档报文时，按实际类型调用 `StandardKlineBusinessVolume`，旧类型 9 仍按千张换算。旧库的成交量已经是张数，缺失的余量只能通过重新拉取对应日期恢复。

可转债的日线、分钟线和报价/分时/分笔按 ×10 归一为张，周月季年线仍按 ×1000 换算。分时和分笔分别按各自编码校准价格。港股指数 K 线返回指数点位和 `Volume=0`，报文金额 ×1,000,000 转为原币种 `Amount`。港股指数报价、分时和分笔的成交数量接口返回错误。港股个股 K 线仅有百股精度。完整边界见 [数据契约](unified-client.md#数据契约)。以下历史迁移条目的量单位说明以本节为准。

美股日线从周期 9 改为 4：相同 AAPL 日期，旧周期单根返回 1,172,584，多根末条返回 395,396；周期 4 单根、多根均为 39,539,690 股，与独立报价一致。此类旧数据不能整体乘倍数修正，应保留旧库后重新拉取或逐条核对。

## Client 接口与单协议连接

`tdx.NewClient()` 仍返回 `tdx.Client`，默认实现 `*tdx.MarketClient` 按市场自动路由。**单协议连接和池有源码不兼容变更**。标准 `Dial*` 返回的 `*tdx.StConn` 实现 `tdx.StClient`，扩展 `DialEx*` 返回的 `*tdx.ExConn` 实现 `tdx.ExClient`。两者都实现 `tdx.CommonClient`，都不再实现完整 `tdx.Client`。

公开 `Conn` 已移除。内部 `conn` 仅负责 TCP 收发、请求关联、超时及关闭/重连，不实现 `Client`，也不包含业务查询或协议专用解码。标准业务和解码归 `StConn`，拓展归 `ExConn`；共享分页、日期检查等通过绑定业务对象的 `queries` 执行，不再经由传输层绕回 `MarketClient`。

| 旧调用或类型 | 当前调用或类型 |
|---|---|
| 业务参数 `*tdx.Client` 或 `*tdx.Conn` | 按需使用 `tdx.CommonClient`、`tdx.StClient`、`tdx.ExClient` 或完整 `tdx.Client` |
| 标准连接变量 `*tdx.Conn` | `*tdx.StConn`，由标准 `Dial*` 直接取得 |
| 拓展连接变量 `*tdx.Conn` | `*tdx.ExConn`，由 `DialEx*` 直接取得 |
| `NewStConn(conn)` / `NewExConn(conn)` | 已移除，直接使用对应 `Dial*` 返回值 |
| `NewPool` 工厂 `func() (*tdx.Conn, error)` | `func() (T, error)`，返回类型决定池类型 `*tdx.Pool[T]` |
| `IPool.Get/Put` | 获取、归还同一类型 `T` 的原客户端 |
| `IPool.Do/Go` 回调 `func(*tdx.Conn)` | `Do` 与 `DoContext` 接收 `func(T) error`，`Go` 接收 `func(T)` |
| `CloseAll()` | `Close()`，结束整个生命周期并停止重连 |
| 原始 `SendFrame`、连接状态、日志等 | 从 `*StConn` / `*ExConn` 使用；业务 `Client` 不包含这些能力 |
| Codes/Gbbq/Workday 的客户端注入与对应工厂 | 通过 `pull.Config.Pool` 传入 `tdx.ClientPool[tdx.StClient]`，调用相应的 `Fetch*` |

```go
var c tdx.Client = tdx.NewClient(tdx.WithRedial(false))
defer c.Close()
if _, err := c.GetQuote("sz.000001", "hk.00700"); err != nil {
    return err
}

pool, err := tdx.NewPool(func() (tdx.StClient, error) {
    return tdx.DialDefault(tdx.WithRedial(false))
}, 1)
if err != nil { return err }
defer pool.Close()
return pool.DoContext(ctx, func(c tdx.StClient) error {
    _, err := c.GetKlineDay("sz.000001", 0, 100)
    return err
})
```

`DialDefault` 和 `DialExDefault` 接受可变参数，使用上面的无参闭包创建池。工厂返回 nil 或接口包装的空指针时，池报错并关闭已创建的客户端。

- 原先把 `DialDefault()` 的结果赋给 `tdx.Client` 的代码，可直接保留返回值，或把变量改为 `tdx.StClient`。扩展连接同理。只用公共查询的函数接收 `tdx.CommonClient` 即可。
- `pull.Config.Pool` 和 `pull.Trade.Pool` 接收 `tdx.ClientPool[tdx.StClient]`，`pull.Config.ExPool` 接收 `tdx.ClientPool[tdx.ExClient]`。工厂、池和回调的类型须一致。`Pool[*tdx.StConn]` 和 `Pool[tdx.Client]` 的回调签名都与 `ClientPool[tdx.StClient]` 不同，不能直接传入。按上例在工厂声明接口返回值即可。
- 需要统一路由的独立池可用 `tdx.NewPool(func() (tdx.Client, error) { return tdx.NewClient(), nil }, 2)`。需要直接发协议帧时，工厂返回具体连接指针。
- `tdx.WithContext(ctx, c)` 保持参数的静态类型。`*MarketClient`、`*StConn`、`*ExConn` 自身的 `WithContext` 方法现在分别返回对应指针。依赖原方法签名的接口或方法值须同步调整。
- 自定义客户端的 `WithContext(context.Context) T` 要与传给泛型函数或池的 `T` 完全一致。旧实现返回 `tdx.Client` 时，直接调用可写成 `tdx.WithContext[tdx.Client](ctx, custom)`。签名不匹配时返回原对象，单次查询依赖其自身超时。自定义池在 `DoContext` 内负责绑定一次，借用方不再重复绑定。

`Client.Close()` 保持关闭已有及晚到连接、停止重连的语义，可重复调用；传输层不再提供 `CloseAll` 兼容入口。财务、F10、集合竞价、除权、板块、报表和标准分类代码列表由 `StConn` 实现。对 `ExConn` 调用这些方法，或对 `StConn` 调用 `GetInstruments`、`GetQuoteList`，均无法编译。门面自动取得标准连接，标准接口的返回类型和单位保持不变。

财务和 F10 的 Go 调用将原 `(exchange, code)` 合并为证券代码字符串，例如 `GetFinanceInfo("sh.600000")`、`GetCompanyCategory("sh.600000")` 和 `GetCompanyContent("sh.600000", filename, start, length)`。实现 `Client` 的调用方也需同步更新这三个方法的签名。

## 跨市场统一查询

单协议业务连接实现使用简名 `StConn` / `ExConn`，此前 `StandardClient` / `ExtendedClient` 不保留别名；直接由对应 `Dial*` 创建。

统一返回对象去掉 `Market` 前缀，名称对应如下；`Client`、`MarketClient` 保持现有名称。

| 旧返回类型 | 新返回类型 |
|---|---|
| `tdx.MarketQuote` | `tdx.Quote` |
| `tdx.MarketKlineResp` / `tdx.MarketKline` | `tdx.KlineResp` / `tdx.Kline` |
| `tdx.MarketMinuteResp` / `tdx.MarketMinute` | `tdx.MinuteResp` / `tdx.Minute` |
| `tdx.MarketTradeResp` / `tdx.MarketTrade` | `tdx.TradeResp` / `tdx.Trade` |
| `tdx.MarketCodeResp` / `tdx.MarketCode` | `tdx.CodeResp` / `tdx.Code` |
| `tdx.MarketExchange` | `tdx.Exchange` |
| `protocol.ExQuoteListItem` | `protocol.QuoteListItem` |

上述类型不保留旧名别名，外部类型声明和回调参数需同步改名；字段、单位和 JSON 形状保持不变。
`GetQuoteList` 仍只支持扩展市场；记录的 `Extended/RangeExtended` 原始协议类型保留 `Ex*` 名称，以区分不同的协议结构。

`tdx.NewClient()` 返回业务接口 `tdx.Client`，默认跨市场实现为 `*tdx.MarketClient`，按代码自动选择标准/扩展连接，并通过统一的 `GetQuote/GetKline*/GetMinute/GetTrade/GetCode/GetCodeAll/GetCount/GetMarkets` 返回统一结果。构造不联网，错误由首次查询返回。`Dial*` 和连接池仍可使用；单协议连接的基础行情与代码查询已变更返回类型，须按下表迁移，HTTP 直接返回统一模型；新结果不是旧 `protocol.Klines`，不能直接用于原指标/复权/存储 API。字段、单位及支持边界见 [统一 Client](unified-client.md)。

## 标准与扩展函数收敛（需迁移调用方）

不再公开同一业务的两套函数；以下移除入口没有兼容别名：

| 已移除入口 | 统一调用 |
|---|---|
| `ExQuote(market, code)` | `GetQuote("hk.00700")`，返回列表，单品种取 `[0]` |
| `ExBars(category, market, code, start, count)` | `GetKline(category, "hk.00700", start, count)`，记录位于 `List` |
| `ExMinute(market, code)` | `GetMinute("hk.00700")` |
| `ExHistMinute(market, code, date)` | `GetHistoryMinute("20261009", "hk.00700")` |
| `ExTrade(market, code, start, count)` | `GetTrade("hk.00700", start, count)` |
| `ExHistTrade(market, code, date, start, count)` | `GetHistoryTrade("20261009", "hk.00700", start, count)` |
| `ExQuoteList(...)` | `GetQuoteList(...)`，市场分页语义和参数不变 |
| `ExBarsRange(market, code, date, date2)` | `GetKlineRange("hk.00700", "20261009", "20261009")`，一分钟区间，原扩展字段在 `RangeExtended` |
| `GetIndex/GetIndexUntil/GetIndexAll` 及指数周期便捷方法 | 对应 `GetKline/GetKlineUntil/GetKlineAll/GetKlineDay…`，自动选择指数解码；`GetIndexCodeAll` 是代码列表入口，仍保留 |
| `ExMarkets()` | `GetMarkets()`，返回 `[]Exchange`，原分类字段在 `Extended.Category` |
| `ExCount()` | `GetCount(exchange)`，返回指定市场的 `int` 数量，语义不再是全局总数 |
| `ExInstruments(start, count)` | `GetCode(exchange, start, count)`，按市场内偏移分页，返回 `*CodeResp` |

原标准 `Client.GetQuote/GetKline/GetMinute/GetHistoryMinute/GetTrade/GetHistoryTrade` 的返回类型也分别改为 `[]Quote`、`*KlineResp`、`*MinuteResp`、`*TradeResp`，与 `MarketClient` 相同。日期统一使用有效 `YYYYMMDD` 字符串；代码包含市场前缀，可用 `protocol.Instrument{Exchange: ex, Code: code}.String()` 构造。

统一价格为原币种/报价单位浮点值，支持的扩展分笔价格按市场规则填充。需要协议特有字段或原始单位时，从记录的 `Standard/Extended` 获取解码结构。例如旧 `quote.Kline.Close.Float64()` 改为统一 `quote.Price`，期货持仓从 `quote.Extended.ChiCang` 读取。由股票分笔生成指标时可将 `Trade.Standard` 收集为 `protocol.Trades`。标准指数的分笔金额和数量请直接读取统一结果。

`DialDefault/DialExDefault` 仍只连接对应服务，通用 `Get*` 查询其他协议品种会报错；跨市场使用 `NewClient()`。`Client` 与 `MarketClient` 的全部 K线周期、`All/Until` 便捷方法均返回 `KlineResp`；`Until` 的回调参数改为 `Kline`。独立指数 K线查询和 `ExBarsRange` 均已移除，无兼容别名。统一代码路由仍只覆盖已接入的市场；此前直接用任意市场编号调用六组 `Ex*` 的代码，在未接入市场上需使用已有 `SendFrame` 与 `protocol.MEx.Frame*`，不能仅把市场编号替换成未知前缀。

完整成交查询 `GetTradeAll/GetHistoryTradeDay/GetHistoryTradeBefore/GetHistoryTradeFull` 统一返回 `*TradeResp`，支持两类协议。单日历史响应和逐条 `Trade.Date` 保留请求日期；跨日响应的整体 `Date` 为空，每条记录有自己的日期。分页顺序、协议偏移 65535 护栏及标准跨页昨收保持；中途失败不返回部分历史。`Count` 使用 int，原标准 uint16 结果需要显式转换。

历史分笔查询新增同代码、同交易日期的日线检查：没有对应日线时返回空分笔，日线查询失败时返回错误；整日分页仅检查一次，跨日查询逐日检查。调用方不能再依赖无对应日线时分笔接口的非空返回；当天实时分笔不受影响。此保护可能增加日线分页请求，详见 [统一 Client](unified-client.md)。

`GetHistoryTradeBefore/Full` 的交易日历参数改为 `TradingCalendar`（提供 `Range` 方法）。日历实现使用 `*metadata.Workday`（`metadata`），它是中国市场历史日历；其他市场必须由调用方提供对应日历。查询从最早可获取月线所对应月份开始，不保证服务器保留上市以来的全部分笔；`Before` 沿用日历的日期结束边界，获取整日数据，不按结束时刻截断当天分笔。扩展夜盘日期和价格尺度不作猜测换算。

复权和协议数据处理可使用 `resp.StandardResponse()` 获取原 `protocol.KlineResp/MinuteResp/TradeResp`。它只提取保留的标准解码结构，价格和成交额已为浮点元值，不将扩展字段冒充标准数据；扩展结果和超过 uint16 数量上限的结果会报错。它保留标准指数的解码量；VWAP 或本地文件写入器使用新增的 `KlineResp.Klines()`：

```go
r, err := c.GetKlineDayAll("sz.000001")
if err != nil { return err }
ks, err := r.Klines()
if err != nil { return err }
vwap := ks.VWAP()
_ = vwap
```

`Klines()` 返回记录副本，将统一 `Kline.Volume` 的股数转为整数手，原始记录及 HTTP 响应不变。缺少标准来源或不能无损换算的股数会报错；此切片适配不受旧响应的 uint16 条数限制，沪深可转债切换日线协议后更常出现不能整除 100 的记录，此时整次转换返回错误。保留十张粒度请直接使用 `List`，不要将 `StandardResponse()` 的手数用于按百单位计算的指标或本地编码器。

`GetKlineRange(code,startDate,endDate)` 固定查询一分钟线，日期使用 YYYYMMDD，包含两端日期。扩展保留原区间协议的固定请求周期 7（与普通扩展一分钟查询的周期映射不同），持仓和结算价等字段在 `RangeExtended`，金额未确认时保持未知，成交量转换为股/张，无法确认单位时报错；标准通过分页筛选日期区间，超出可读取分页范围时报错。未接入的协议市场仍须使用 `SendFrame`。

`GetKlineMinuteUntil(code, stop)` 默认返回原生分钟，所有内置市场的分钟中间件初始为空。需要拆竞价时先调用 `protocol.MarketSH.Use(protocol.SplitAuction)` 并检查错误，深圳、北京分别注册。参见[运行时配置](unified-client.md#分钟中间件)。如需始终跳过分钟中间件，使用 `GetKlineUntil(protocol.TypeKlineMinute, code, stop)`。单页、全量和区间查询行为不变。

`Client` 已移除 `GetKlineMinute241Until`，调用方、自定义客户端及测试替身统一使用 `GetKlineMinuteUntil`。注册 `SplitAuction` 后，沪深北 A 股和沪深 ETF/LOF 遇到 09:31 时会查询对应交易日的分笔，分笔查询失败时返回错误。`stop` 仍检查拆分前的分钟，命中 09:31 时返回 09:30 和 09:31。未启用拆分的品种直接返回普通分钟线，原来依赖报错判断是否拆分的调用方可改查 `instrument.Auction()`（未启用时返回 `nil, nil`）。

声明 `MinuteClockWrap` 的市场，日内 K 线在 `GetKlineAll`、`GetKlineUntil` 和 `GetKlineRange` 中保留同一源日期内的报文顺序。回调由新到旧检查，命中后保留该记录和后续记录。对应的分周期方法遵循相同规则。其他市场及日线以上周期按 `Time` 升序。同一时间有多个版本时，保留偏移较小的页内最后一根，`stop` 只检查这个版本。标准 `GetKlineRange` 在整页早于起始日时结束分页。扩展 `GetKlineRange` 按日期续查并按分钟去重，单日复核缺少已读分钟或请求失败时通过原有错误返回值报告。扩展区间的默认一分钟预算在连接就绪后开始，显式的请求上下文截止时间也约束统一客户端的首次建连。[统一行情客户端](unified-client.md#查询接口)

代码查询在 `Client` 与 `MarketClient` 上使用相同签名：`GetCount(exchange) (int, error)`、`GetCode(exchange, start uint32, count uint16) (*CodeResp, error)`、`GetCodeAll(exchange) (*CodeResp, error)`。原标准 `GetCode(exchange, start)` 需增加 `count`（旧分页大小为 1000）；`code.Code` 改为 `code.Instrument.Code`，小数位等特有元数据从 `code.Standard` 读取。分页 `count` 为 1..1000；扩展协议需扫描全局列表再按市场过滤，偏移按过滤后的列表计算。北交所数量和分页包含指数名录补充的记录。

`GetMarkets()` 在标准连接上返回内置沪深北，在扩展连接上返回服务器市场表；`NewClient().GetMarkets()` 合并两者，并在扩展发现失败时返回错误。服务器列出的市场不一定已接入统一行情查询。需要旧扩展全局总数或全局分页时，使用既有 `SendFrame(protocol.MEx.FrameCount())` / `SendFrame(protocol.MEx.FrameInstrument(start, count))`，不能用任意单市场查询替代。历史 HTTP `/ex/count`、`/ex/instruments` 继续通过协议层保持原全局语义。pull 的全局品种快照入口改名 `Service.GetInstruments()`，本轮缓存范围保持不变。

HTTP 查询直接返回统一函数的结果，包含证券标识和单位；不再转换回旧 `protocol` 响应。扩展日线/一分钟参数经市场周期映射；特殊市场、周期能否取得数据仍以实际服务支持为准。内置 pull 接口已同步迁移并保留原存储口径。

## 接口替换

| 已移除的入口 | v2 入口 |
|---|---|
| `protocol.HistoryTradeResp` | `protocol.TradeResp` |
| `Client.GetMinuteTrade` | `Client.GetTrade` |
| `Client.GetMinuteTradeAll` | `Client.GetTradeAll` |
| `Client.GetHistoryMinuteTrade` | `Client.GetHistoryTrade` |
| `Client.GetHistoryMinuteTradeDay` | `Client.GetHistoryTradeDay` |
| `Client.GetKlineHour` | `Client.GetKline60Minute` |
| `Client.GetKlineHourAll` | `Client.GetKline60MinuteAll` |
| `Client.GetKlineHourUntil` | `Client.GetKline60MinuteUntil` |
| `extend.NewPullKline` / `PullKlineConfig` / `PullKline` | `pull.New` / `pull.Config` / `pull.Service` |
| `extend.GetBjCodes` / `lib/bse.GetCodes` | `Client.GetCodeAll(protocol.ExchangeBJ)` |

另外移除或统一以下入口：

| 已移除的入口 | v2 用法 |
|---|---|
| `protocol.TypeMinuteTrade` / `TypeHistoryMinuteTrade` | `TypeTrade` / `TypeHistoryTrade`，消息数值不变 |
| `protocol.Factor.QFQ` / `HFQ` | `QFQPrice(raw)` / `HFQPrice(raw)`，或使用 `Mul * raw + Add` |
| `PreKline.PreLast` / `Factor.PreLast` / `QFQFactor()` / `HFQFactor()` | `XRXDs.Pre(ks).Factors()` 获取仿射系数；单事件参考价用 `XRXD.Pre(raw)` |
| `extend.Kline` / `extend.Klines` | 指标使用 `protocol.Kline/Klines`；落库模型使用 `model.KlineDay/KlineMinute`，注意单位转换 |
| `extend.Klines.REF/HHV/LLV` | 调用方检查长度后按切片取值或遍历计算高低值 |
| `extend.Info` | 调用方按需要组合行情、股本和换手率数据 |
| `extend.DefaultDayKlineExportTitle` / `DefaultMinuteKlineExportTitle` | CSV 导出使用 `KlinesToCSV`；自定义列由调用方定义 |

`protocol.Klines` 成为唯一指标实现。VWAP 按每个成交量单位代表 100 个最小单位换算，成交额为元。股票从 `pull` 取得股数后须先转为整数手。转债数量不能整除 100 时，可直接用统一结果的总成交额除以总张数。标准指数日内成交量不可用，日线量额之比也不能表示指数点位。

ATR 使用最近 n 个真实波幅，RSI 使用最近 n 次涨跌，纯上涨窗口返回 100，平盘、周期无效或不足 n+1 根时返回 0。RSI/ATR 为已有的简单滚动窗口口径，不改为其他平滑算法。

第三方爬虫使用 `spider.Factor/Factors`，它们是数据源返回的比例模型，不等同于通达信仿射复权模型。

## 请求等待与超时

两种连接均在解码前校验响应命令。`GetGbbq` 拒绝与请求证券不符的响应和混入其他证券的明细。扩展报价、分时和 K 线遇到非有限浮点价格或成交额时返回错误，整数持仓仍按原始位读取。

`SendFrame` 先注册回调再发送，避免快速响应早于等待注册而被丢弃；回调注册与响应处理互斥，超时或写入失败会清理回调与请求缓存，迟到响应会被忽略。标准行情默认请求超时仍为 2 秒，扩展行情仍为 10 秒，覆盖排队、发送和等待响应全过程。发送中途超时或短写会关闭当次连接，避免残缺帧污染后续请求；仅排队或等待响应超时则保留连接。

标准与扩展行情的握手、心跳、业务请求和重连初始化共用写入门控，保护底层连接状态与写入统计；新连接先完整发送握手，再放行业务写入。具体连接的 `Write` 及其字符串等写入方式保持稳定入口。心跳绑定当次连接。`Close()` 取消连接生命周期、关闭传输并等待读取流程退出后释放底层资源，门面还会取消进行中的首次建连和重试。截断或非法的成交、分时、股本和 F10 响应直接返回解码错误；压缩帧最多读取声明解压长度加一字节，超长响应直接报错。

扩展行情响应的头部或声明的记录不足时返回 `io.ErrUnexpectedEOF`，不再返回部分记录或把损坏响应当成空结果；合法的零记录响应仍正常返回。HTTP 服务的 `Close()` 同时释放自建的标准与扩展行情连接池，初始化失败也会清理已建连接池。

TCP 传输使用幂等关闭封装，避免重复关闭导致底层库跳过断开回调与缓存清理；`Origin()` 返回值仍支持 `net.Conn` 接口，调用方应依赖接口而非断言具体的 `*net.TCPConn` 类型。

真实只读验证按 `PROJECT_RULES.md` 第 8.5 节执行。标准与扩展行情测试共用每秒一次、最多 1000 次的写入限流，可用 `TDX_STD_LIVE=1 TDX_EXHQ_LIVE=1 go test -race . -run '^(TestStandardLive|TestExLive)$' -count=1 -v -timeout=150s` 启用；分别用 `TDX_STD_HOST` / `TDX_EX_HOST` 指定服务器 IP 或 `IP:端口`。标准测试只做一次受控重连，普通离线测试跳过真实访问。HTTP 上游验证在 `tdx-pull` 仓库根目录使用 `TDX_HTTP_LIVE=1 go test -race ./httpserver -run '^TestServerLive$' -count=1 -v -timeout=45s`，须在行情测试完成后单独执行，不并行启动。

数据准确性还须按项目规则第 8.6 节对照独立来源，其他来源单线程、请求起始间隔至少 5 秒。`TDX_CROSS_LIVE=1 go test -race . -run '^TestCrossValidationSamplesLive$' -count=1 -v -timeout=45s` 保存小样本到 `output/live-validation/cross/tdx-samples.json`，供另行串行获取独立数据并逐字段比较；该测试成功只表示样本获取成功。港股主板日线现用 category=4，腾讯控股样本的 `ExKline.Trade` 为百股，×100 与独立来源在整数百股精度内一致；不能将该单位推广到其他扩展接口。小时线的来源聚合差异和港股分时的时间标签仍须确认。

标准行情代码、K 线与五档报价也检查记录边界和变长整数；截断或溢出响应直接返回解码错误。`protocol.MQuote.Decode` 统一返回 `(QuotesResp, error)`；不保留丢弃错误的旧签名。

`Hosts`、`ExHosts` 及地域子列表类型改为 `Addrs`（底层为 `[]string`），统一存储 `IP:端口`，从列表取得地址后不要再拼接端口。`NewExRangeDial` 已移除，使用 `NewRangeDial(tdx.ExHosts)`；自定义扩展列表必须显式带端口，若需要保留裸 IP 默认补 `7727` 和空列表使用 `ExHosts` 的行为，直接使用 `DialExHosts(hosts)`。`Dial` / `DialHosts*` 仍兼容裸 IP，默认补 `7709`；`DialEx` / `DialExHosts` 默认补 `7727`，显式端口均保留。

默认地址列表也为空时，拨号返回错误；扩展拨号不会回退到标准列表。将测速结果赋给默认列表后无可用地址时也适用此规则。

`NewTCPDial`、`NewHostDial`、`NewRandomDial`、`NewRangeDial` 只使用传入的完整地址，不补端口、不选择协议默认列表；列表为空时返回拨号错误。原 `New*Dial(nil)` 选择标准列表的用法须改为显式传入 `tdx.Hosts`。需要兼容裸 IPv4/IPv6 和空列表选择协议默认地址时，使用 `Dial` / `DialHosts*` 或 `DialEx` / `DialExHosts`。完整 IPv6 地址使用 `[IPv6]:端口`，裸 IPv6 可以带 zone，如 `fe80::1%eth0`。

四个 `New*Dial` 都使用调用方的 context 建连，每个地址最多等待 5 秒；遍历地址间的退避等待也可取消。轮询和随机拨号函数可以在多个客户端之间并发复用。

测速实现移入 `Addrs.Sort(timeout ...time.Duration) Addrs` 方法，`SortHosts` / `SortExHosts` 已移除。原 `SortHosts(hosts, timeout...)` 改为 `tdx.Addrs(hosts).Sort(timeout...)`；标准和扩展内置列表直接使用 `tdx.Hosts.Sort(timeout...)` / `tdx.ExHosts.Sort(timeout...)`。地址须包含端口；方法返回新的 `Addrs`，不修改输入或全局默认列表。需要保留原更新默认列表的行为时显式赋值：

```go
tdx.Hosts = tdx.Hosts.Sort()
tdx.ExHosts = tdx.ExHosts.Sort()
```

`Addrs` 可直接传给现有接收 `[]string` 的拨号函数，无需转换或泛型；普通 `[]string` 也可以赋给默认列表。若外部代码使用反射或断言检查默认列表的具体类型，需要同步改为 `Addrs`。

超时是整轮测速的时间上限（默认一秒），按 TCP 连接耗时排序；全不可用或输入为空时返回空列表，不使用默认地址，也不无限等待第一个可用地址。测速仅检查 TCP 建连，不代表行情握手或查询成功。

### 元数据查询与调度

manage 已删除。独立模块的 `metadata` 只处理调用方提供的数据。元数据由 `pull` 获取，应用决定何时刷新及是否持久化。

HTTP 元数据客户端只提供 New 和 FetchCodes/FetchGbbq，不持有后台任务或查询缓存；取消由请求 context 控制，应用安排调度和发布。外部 HTTP 数据请求（代码/股本缓存、同花顺、新浪和股本文件下载）默认总超时 30 秒；非成功状态、畸形同花顺响应，以及新浪复权因子中的空记录、非法数字、NaN 或无限值均返回错误。

`tdx-pull` 的内置代码解析复用 SDK 协议层校验：扩展代码最多 9 字节，美股须含字母，期货合约须同时含字母和数字，期货类指数接受 `qhz.IMCI`。`CodeKey()` 对已注册品种输出完整键，例如 `cff/future.IF2609`、`qhz/index.IMCI`、`csi/index.000300` 和 `wi/index.A_IXIC`。原有简称和路由键仍可查询，国际指数的 `wi.A_IXIC`、`global/index.A_IXIC` 仍使用 `global/index` 存储。沪市 880/881 板块的市场键为 `sh`，证券类别为 `protocol.SecurityBlock`。自定义市场保留自己的代码规则。

边界行为修正：`Merge241(n<=0)` 原样返回。pull 的 `DayToPeriod` / `MinuteToPeriod` / `DayToCalendar` 直接合并原始浮点量价，保留超过三位小数及负价格；不再往返整数厘。美股代码主体统一转大写参与去重和文件定位。旧的小写美股库不会自动重命名，使用前应在停机备份后合并到大写文件名，包含相应 WAL/SHM；不要直接覆盖已有大写库。


`local.WriteMinute1` 仅在当日包含 15:00 收盘记录时补尾盘占位，盘中或部分日的数据原样编码；已有占位不会重复补入。

代码快照在明确交易所范围内原子替换，SQLite 内部保留未变化证券身份，但数据库 ID 不再出现在业务模型中。退市项只从当前代码快照移除，不删除其行情或股本历史。

设置请求超时统一使用 `Client.SetTimeout(duration)`；原先直接调用单连接 `Client.Wait.SetTimeout` 的代码需迁移到该方法。具体连接的 `Wait` 保留原类型，用于内部响应关联，直接修改它不会调整 `SendFrame` 的计时器。

## 成交行为

成交接口的参数、返回类型、分页顺序和请求协议保持一致；HTTP 服务的成交查询使用统一结果模型。

标准行情的全部代码、成交、K 线分页使用整数累加偏移；偏移或累计数量超过 `uint16` 上限（65535）会报错，不会回绕或返回错误数量。此时调用方不应将结果视为完整历史。`GetBlockFileRaw` 按元信息校验文件长度，缺块返回 `io.ErrUnexpectedEOF`，过长分块也会报错。

成交查询使用 `GetTrade` / `GetTradeAll` 和 `GetHistoryTrade` / `GetHistoryTradeDay`，支持边界见 [统一 Client](unified-client.md)。

北交所以通达信 `zhb.zip` 中的 `tdxbjmore.cfg` 为主表。由于报表未完整收录指数，[北交所指数名录中间件](unified-client.md#北交所指数名录)默认补入北证50（`bj.899050`）和北证专精特新（`bj.899601`）。报表同码记录优先。`GetIndexCodeAll` 现在按沪、深、北顺序筛选，读取北交所报表失败时返回错误。已有快照需重新获取才会反映名录变化。

需要带 `bj` 前缀的代码时，对 `CodeResp.List` 中的记录调用 `item.Instrument.CodeKey()`。报表可能包含已分配但尚未上市的代码。示例见 [GetCodeAll](../examples/GetCodeAll/main.go)，使用 `-exchange 2 -all`。

## K 线拉取服务

从[独立模块](#独立模块-tdx-pull)导入根包。内置市场通过 SDK 协议注册表自动适配，无需手动注册拉取任务。

```go
import pull "github.com/injoyai/tdx-pull"
```

| 旧调用 | 新调用 |
|---|---|
| `Types: []string{extend.Day, extend.Minute}` | `Day: true, Minute: true` |
| `Types: []string{extend.Day}` | `Day: true, Minute: false` |
| `Update(m)` | 在 Config 中传入 Pool、Store 和自动发现所需的 ListCodes，然后调用 `s.UpdateContext(ctx)` |
| `Run(m, spec)` | 调用方安排定时任务，在任务内调用 `s.Update()` |
| `DayKlines(code, start, end)` | `s.QueryDay(c, start, end)`，其中 `c` 由 `s.ParseCode(code)` 获取 |
| `DayKlinesAll(code)` | `s.QueryDay(c, "", "")` |
| `DayKline(code, n)` | 查询升序日线后检查长度，按切片下标选取；最新一根为 `ks[len(ks)-1]` |
| `MinKlines(code, start, end)` | `s.QueryMinute(c, start, end)` |

`Config.Store` 必须显式设置，原 `Config.Dir` 已移除；SQLite 目录由 `sqlite.NewPull(dir, maxCachedEngines)` 配置。`StartAt` 改用 `YYYYMMDD` 字符串，未设置时默认最近两年，非法格式或不存在的日期在创建服务时直接报错；`pull.New` 不创建数据库。`Day` 与 `Minute` 都为 `false` 时默认同时拉取两种数据。服务使用完成后调用 `s.Close()`，注入的存储、连接池及元数据组件仍由调用方关闭。

日线查询返回 `[]*model.KlineDay`，分钟查询返回 `[]*model.KlineMinute`。拉取层直接使用统一 Client 的源时间、浮点价格和最小单位成交量（股票为股、期货为张），不再提取原始协议记录重复换算，不再受 `StandardResponse()` 的 uint16 条数限制。`protocol` 的价格和成交额也为浮点元值，不再乘 1000。

Amount 改为 *float64：Client 未提供金额时保存 nil／SQL NULL，非 nil 的 0 为真实零。移除 AmountUnknown，新库不另加状态列。聚合仅在全部组成记录金额已知时求和，否则为 nil。旧库既有 0 保持非 nil 的 0，不自动推断为未知或重写历史。扩展原始持仓字节不会作为金额落库。源时间格式库的旧状态列不再映射或使用，不自动删列、改历史金额；过去自定义写入非零未知金额的记录需自行核对并重拉。完整示例位于 `tdx-pull/examples/pull/main.go`，服务说明见该仓库的 `README.md`。

行情参数和倍率通过 `Instrument.Rules()` 获取。可转债周月季年线解码量乘 1000，日线和日内乘 10；标准指数日、周、月、季、年线乘 100，日内 K 线、分时和分笔缺少可用的成交量，返回 `Volume=0`，成交额读 `Amount`。港股主板及香港基金日线和分钟线乘 100，美股日线和分钟线为股；港股和美股的周、月、季、年线分别乘 10000、100，并返回原币种成交额。报价及已确认数量口径的分时、分笔使用各自规则的 `VolumeScale`。港股指数 K 线统一量为 0，金额倍率为 1,000,000。

港股主板日线实际周期为 4，旧周期 9 的首条量异常无法直接按比例恢复。历史存储或导出中的旧口径数据需按受影响日期重查或重拉。pull 可通过品种快照确认数字港股的存储归属。快照标明属于 49 时，`pull` 存于 `hk/fund`。

## 财务字段迁移

`GetFinanceInfo` 返回的 `protocol.FinanceInfo` 和 HTTP `GET /finance` 的 `data` 同步移除下列旧字段。表中按同一报文位置列出新旧名称。部分旧名称误述了数据含义，依赖原含义的计算需要另找对应数据。

| 移除的字段 | 新字段 | 含义与单位 |
|---|---|---|
| `GuoJiaGu` | `CSRCIndustryCode` | 通达信证监会行业分类数字码，保留报文原值，取消原来的万倍换算 |
| `FaQiRenFaRenGu` | `TongQiJingLiRun` | 上年同期归母净利润，元 |
| `FaRenGu` | `TongQiYingYeShouRu` | 上年同期营业收入，元 |
| `ZhiGongGu` | `MeiGuShouYi` | 本期每股收益，元/股 |
| `ChangQiFuZhai` | `ShaoShuGuDongQuanYi` | 少数股东权益，元 |
| `ZhuYingLiRun` | `YingYeChengBen` | 营业成本，银行、保险公司为营业支出，券商可对应营业总支出，元 |
| `BaoLiu1` | `MeiGuJingZiChan` | 股票每股净资产，元/股，仅更名，数值与精度不变 |

读取旧股票快照时，`BaoLiu1` 的值可以直接映射至 `MeiGuJingZiChan`。不要再乘金额倍率或用最新股本重新计算。`BaoLiu2` 保留原名和原值。

`CSRCIndustryCode` 保持 `float64`，HTTP 返回 JSON 数字。当前股票报文的 `1966` 对应行业分类 `J66`，旧版会输出 `GuoJiaGu=19660000`。请移除依赖该字段计算国家持股数的逻辑。历史报文的字段含义和行业分类版本需单独核实，不能直接把旧值除以一万当作行业代码。

财务金额按千元转元，每股指标直接读取。股本仍按万股转股，股东户数直接读取。旧快照不会自动迁移。涉及单位或含义变化的字段请用原始报文重新解码，或重新查询最新快照。历史快照须保留原报告期，不能只改列名或用最新值回填。

批量查询时请排除可转债。可转债响应无法按 `FinanceInfo` 解释，`GetFinanceInfo` 和 `protocol.MFinance.Decode` 会返回错误，HTTP `GET /finance` 对该请求返回 400。已保存的转债快照不能作为公司财报使用。

## 数据库支持

`storage` 定义行情存储接口和可选的条件写入接口，SQLite 实现位于 `github.com/injoyai/tdx-pull/storage/sqlite`。sqlite.New(dir) 提供行情与元数据具体读写方法；Open(filename)、NewMetadata(db)、NewPull(dir,limit) 可独立使用；完成标记仅作为行情后端内部实现。其他行情后端由应用实现 BarStore；元数据持久化由应用决定。纯内存业务包不接收数据库或 Store。

已移除 `pull.Config.TradeFallback` 和 `Service.TradeFallbackEnabled()`。删除原配置项，在需要补线的市场或品种上调用 `Use(protocol.TradeFallback)`。用 `rules.MinuteMiddlewares.Has(protocol.TradeFallback)` 判断当前证券是否启用补线。注册在进程内共享，内置市场默认不补线。任务去重标记的计算方式已变化，升级后同一窗口可能再执行一次增量更新。历史覆盖字段 `MinuteCoverage.TradeFallback` 保留，无需迁移。

启用补线时，pull 通过 `GetKlineUntil(protocol.TypeKlineMinute, ...)` 取原生分钟，按交易日执行中间件。自定义客户端和测试替身须支持这个入口，拆竞价和补线共用当日分笔。

自定义行情后端启用 `TradeFallback` 时，须实现 `storage.MinuteRangeStore`。分笔兜底在事务内核对原快照，并限定分钟替换范围。已有 `BarStore.SaveMinute` 的调用方式与删尾语义沿用。详见 `tdx-pull/docs/storage.md` 的“行情契约”。

国际指数、期货类指数和期货的分钟增量从新到旧查找最后源日期中已存的分钟，命中第一根即停止，包含该根以接收更正。数据库仍按时间键排序。普通续拉不会扫描命中点之前的缺口，指定 `StartAt` 和 `EndAt` 可显式回补。

已实现 `MinuteRangeStore` 的后端现在对所有内置市场的普通分钟同步都会收到 `ReplaceMinuteRange` 调用。请支持无覆盖标记的增量批次，以及只设置 `Coverage.From`、替换至年末的原生历史完成批次。快照冲突须返回 `storage.ErrMinuteRangeChanged`。仅实现 `BarStore` 的后端无需改动。

## 存量数据库

旧服务使用 `day-kline/`、`min-kline/` 与 `update.db`；新服务按市场存储，例如 `sz/day/sz000001.db` 和 `sz/min/sz000001/sz000001-2026.db`，去重库为 `updated.db`。旧 `cn/*` 市场输入和目录不参与新读写，也不自动迁移。

旧表与新表的字段结构、时间字段和量价单位不同，不能仅重命名目录直接复用。新服务不会自动读取或转换旧服务数据库；需要单独转换存量数据，或在新目录重新拉取。重新拉取只能恢复服务器仍可提供的历史，旧库应保留以便转换。

新服务自身已有 SQLite 表的补字段、覆盖标记兼容继续保留，与上述旧服务目录迁移是两回事。

## 缓存目录由调用方配置

Go 最低版本为 1.25.0。目录由 SQLite 后端或应用配置。旧元数据文件不会自动搬迁；旧日历缺少来源及覆盖范围，不自动转换为新日历。详见 `tdx-pull/docs/storage.md`。

## 协议模型与 HTTP 输出

协议模型直接使用 Go 字段名编码。F10 分类和扩展行情原始结构的 JSON 键改为首字母大写，包含 HTTP 直接返回的记录及统一结果的 `Extended`、`RangeExtended` 字段。例如 `filename` 改为 `Filename`，`avgPrice` 改为 `AvgPrice`。HTTP 响应外层仍使用 `code`、`msg`、`data`。

直接用 `encoding/json` 编码会保留标准报价的零值时间，HTTP 响应省略该字段。标准分笔的原始 `Time` 在两种输出中均为 `HH:MM`。

## 源时间、交易日与真实时刻

标准报价的 `Standard.Kline.Time` 原来填入本机解码时刻，现在保留 `time.Time` 零值。Go 调用方可用 `Time.IsZero()` 判断时间缺失。HTTP `/quote` 的 `data[i].Standard.Kline` 不再包含 `Time`，`Standard.ServerTime` 仍为报文原值的十进制字符串。如需记录接收时间，请在调用方单独记录。旧报价中的本机时间不能作为行情更新时间。

`protocol.Kline.String()` 省略零值时间。带时间的历史 K 线保持原格式。

统一 API 的日／周／月／季／年 K 线 `Time` 只返回源日期 `YYYY-MM-DD`；日内 K 线保留 `YYYY-MM-DD HH:MM`。不再为日期标签添加 `15:00`。统一 `Kline` 已移除 `TradingDate`，时间只保留 `Time`。`KlineResp` / `MinuteResp` / `TradeResp` 已移除 `TimeZone`，不再附加来源时区或生成时间戳。

美股 1、5、15、30、60 分钟 K 线的 `Time` 保留交易日期，时分使用纽约当地时间。分钟主键与旧版北京时分不兼容。日线不受影响。应用若已自行转换美股时分，请移除二次转换。

`protocol.CallAuction.Time` 从 `time.Time` 改为 `string`。Go 调用方将 `item.Time.Format("15:04:05")` 改为直接读取 `item.Time`。HTTP `GET /call_auction` 的 `data.List[i].Time` 从 RFC 3339 时间戳改为 `"09:15:02"` 这样的 `HH:MM:SS` 字符串。移除请求中的 `date` 参数，传入该参数会返回 HTTP 400。旧快照中的日期由解码器补入，不能作为交易日使用。读取存量 JSON 时须区分两种格式。

`protocol.Trade.Time` 从 `time.Time` 改为 `string`。实时和历史分笔均直接读取 `item.Standard.Time`（`HH:MM`），移除原有的 `.Format("15:04")`。统一字段 `item.Time` 仍为 `HH:MM:SS`。历史日期使用 `item.Date`，旧实时分笔中的日期来自查询时钟，不能作为交易日。`protocol.TradeCache` 已移除 `Date`，历史请求仍须向 `MHistoryTrade.Frame` 传入日期。

原来的 `bars := trades.Klines()` 改为 `bars, err := trades.Klines(date)`。交易日必须为有效的 `YYYYMMDD`，同一次调用只传入该日的分笔。跨日结果需先按统一记录的 `Date` 分组，详见[标准分笔时间与分钟合成](unified-client.md#标准分笔时间与分钟合成)。

沪深 ETF/LOF 的实时和历史分时已修正 `Minute.Price` 放大 10 倍的问题。使用统一价格的调用方应移除自行除以 10 的处理。已保存的旧分时不会自动改写，核对时请区分统一价格与保留原解码值的 `Standard.Price`。分钟 K 线不受影响。

HTTP `/minute`、`/trade` 和 `/trade/all` 传入 `date`（包括空值）即返回 HTTP 400。按日期查询分时请用 `/minute/history`，查询分笔请用 `/trade/history` 或 `/trade/history/day`。

标准原始协议和本地文件中仍使用 `time.Time` 的字段保留固定东八区约定，协议日线 15:00、本地日线 00:00 为内部日期标签，不代表所有市场的成交或收盘时刻。交易日判断和内置中国市场定时任务仍使用东八区，不依赖主机 `TZ`。

pull 存储不兼容旧数据，需为 SQLite 后端指定新的数据目录重新拉取；新目录标记为 `.time-format`，内容为 `source-time-v2`。旧 `.storage-timezone` 或未标记旧数据库会被拒绝，不自动迁移、覆盖或清理旧目录。

| 旧接口／字段 | 新接口／字段 |
| --- | --- |
| 日线 `Unix int64` 主键 | `Time string` 源日期主键 |
| 分钟线 `Unix int64` 主键 | `Time string` 源日期时分主键；不再保留 `Unix` / `TimeZone` 附加字段 |
| `LastDayUnix` / `LastMinuteUnix` / `LastUnix` | `LastDayTime` / `LastMinuteTime` / `LastTime`，空库返回空字符串 |
| `QueryDay` / `QueryMinute` 的 `time.Time` 边界 | 源日期／日期时分字符串闭区间，空字符串不限端点 |
| Save／coverage／empty-scan 的 Unix 边界 | 同一源时间格式的字符串边界 |
| `DayToCalendar(ks, period, loc)` | `DayToCalendar(ks, period)`，按源日期 |
| `MinuteToSessions(ks, n, loc, sessions)` 或 `MinuteToSessions(ks, n, sessions)` | `MinuteToSessions(instrument, ks, n, sessions)`，首参为 `protocol.Instrument`，可由 `code.Instrument()` 获取。按交易顺序传入时段，声明 `MinuteClockWrap` 的品种在同一源日期内按时段起点对齐跨午夜分钟。 |

`KlineDay` / `KlineMinute` 已移除 `TradingDate`。标准、扩展和分笔合成分钟线统一保存 SDK 返回的日期时分，年度文件、增量和聚合均使用该时间。`Kline.Timestamp(loc)`、`KlineMinute.Timestamp(loc)` 和 `protocol.ParseSourceTime` 已移除；存储仅校验合法的源日期时分、年份和范围，不根据来源时区或夏令时解释钟面值。

SQLite 目录标记现为 `source-time-v2`；旧 `source-time-v1` 库不能继续打开，须使用新目录，不自动迁移。源时间字段本身的格式不变。旧分钟表里的额外 `Unix` / `TimeZone` / `TradingDate` / `AmountUnknown` 列不再映射或使用，新表不再创建这些列；不会自动删列或清理旧数据。旧代码须删除这些字段的赋值和转换方法调用；行情 JSON 不再包含 `TimeZone` / `Unix` / `TradingDate`，pull 结果也不再包含 `AmountUnknown`。这不改变内部标准协议 `time.Time`、交易日历及缓存过期检查的既有时间处理。


### 重复逻辑收敛后的兼容边界

- `protocol.DecodeCode` 对已接入市场复用 `ParseInstrument`，原始协议市场也接受不区分大小写的简称，简称和代码之间须加点。
- pull 内置代码解析复用这套规则。`sz.000001` 归深市，`us.BRK.B` 归美股。`ParseCode` 不再将任意 `unknown.code` 静默当成市场；行情市场调用 `protocol.Register` 接入，专有拉取流程注册 Unit。`SplitKey` 已移除，统一使用有错误返回的 `ParseCode`。
- 标准分笔的 `HH:MM` 不做时区转换。合成分钟线时，`Trades.Klines(date)` 依据显式交易日和固定东八区生成 K 线时间。本地日线保持 00:00，协议日线和同花顺日线保持 15:00，同花顺金额按交易日期关联。
- `pull.Trade` 的 5/15/30/60 分钟 CSV 使用 `Merge241`：09:30 竞价单独保留，后续按连续交易分钟聚合，保留 11:30/13:01 午休边界。记录数和总量额不变，首根及各周期终点修正。已有 CSV 如需统一口径，应另行重新导出。
- HTTP 基础行情直接返回统一结果；`StandardResponse()` 仅用于确实需要原始协议记录的复权、指标和存储适配。交易所参数支持混合大小写。
- `GetReportFile` 与 `GetBlockFileRaw` 共享单块校验，超长响应现在返回错误；前者仍按短块/空块结束，后者仍要求达到元数据声明的文件大小。
- `protocol.DecodeKline` 及 `lib/gbbq` 的 `GetStocks/Equity/Equities/Turnover` 旧派生模型已移除。离线文件保留原始 `GBBQ/GBBQs` 解密结果，文件单位未独立核实，不自动转换为网络股本模型。

## 股本查询与日历

股本查询使用 metadata.NewGbbq(events)，数据获取使用 Client.GetGbbq 或 pull.FetchGbbq。复权计算、股本按日生效和量额口径保持原有业务算法；缺失股本的换手率通过 Turnover 的 available=false 表达。metadata.NewWorkday(snapshot) 持有明确市场、来源和历史覆盖，Status 区分已观察交易与来源覆盖，覆盖外为未知，不预测未来节假日。

## 字符转换与均单成交额名称修正

| 旧入口 | 当前入口 |
|---|---|
| `protocol.UTF8ToGBK` | `protocol.GBKToUTF8` |
| `(*protocol.Trade).AvgPrice()` | `(*protocol.Trade).AvgAmount()` |

旧入口已移除，调用方需同步更新名称。`GBKToUTF8` 保持原来的 GBK 解码为 UTF-8、去除 NUL 字节的行为；没有反转转换方向。`AvgAmount()` 保持平均每单成交量乘成交价格、再换算百股单位的公式，返回成交额，现统一为浮点元值。扩展分时记录的均价仍取自 `ExMinuteTick.AvgPrice`。


## 命名一致性整理

以下旧名称已移除，项目外的 Go 调用方、工厂签名、自定义 Unit 和匿名嵌入字段需同步更新：

| 原入口 | 当前入口 |
|---|---|
| `tdx.IPool` | `tdx.ClientPool[T]`，具体实现为 `*tdx.Pool[T]` |
| `tdx.DialExHq` / `DialExHqDefault` / `DialExHqHosts` | `tdx.DialEx` / `DialExDefault` / `DialExHosts` |
| `httpserver.WithExHqHosts` / `httpserver.WithOptions` | `httpserver.WithExHosts` / `httpserver.WithClientOptions` |
| 元数据选项与 manage 选项 | 已移除，使用纯数据构造；pull.Fetch* 获取元数据，应用自行保存 |
| `xorms.NewSqlite` / `xorms.NewSQLite` / `codes.NewSqlite` / `workday.NewSqlite` | SQLite 引擎使用 `storage/sqlite.Open`，通过 storage 读取数据后使用 `metadata.NewCodes` / `metadata.NewWorkday` 构造查询对象 |
| `pull.NewService` | `pull.New` |
| `codes.CodesBase` / `codes.Base` / `codes.Codes` | `metadata.Codes`，构造入口为 `metadata.NewCodes` |
| `update.Updated` / `update.Tracker` / `update.UpdateModel` | 通用标记对象已删除；行情使用 `storage.BarStore`，SQLite 表模型为私有类型 |
| 标记对象的 `Update(key)` / `Updated(key)` / `Mark(key)` / `IsUpdated(key)` | 使用存储的 `SaveUpdate` / `LoadUpdate`，由调用方计算完成边界；定时任务直接传入 func() error 回调 |
| `pull.Config.Updated` / `pull.Config.Tracker` | 已删除，行情完成标记统一使用 `pull.Config.Store` |
| `QueryMin` / `QueryMinCoverage` / `SaveMin` / `SaveMinComplete` / `SaveMinFallbackComplete` / `SaveMinEmptyScan` | `QueryMinute` / `QueryMinuteCoverage` / `SaveMinute` / `SaveMinuteComplete` / `SaveMinuteFallbackComplete` / `SaveMinuteEmptyScan` |
| `MinFile` / `MinExists` / `MinYearComplete` / `MinYearRecentlyEmpty` / `LastMinUnix` | `MinuteFile` / `MinuteExists` / `MinuteYearComplete` / `MinuteYearRecentlyEmpty` / `LastMinuteTime` |
| `pull.Unit.FetchMin` | `pull.Unit.FetchMinute`，自定义 Unit 和调用方须同步改名 |
| `extend.KlinesToCsv` / `extend.TradeToCsv` | `extend.KlinesToCSV` / `extend.TradesToCSV` |
| `extend.UrlSinaFactorHfq` / `UrlSinaFactorQfq` / `UrlTHSDayKline` | `extend.URLSinaFactorHFQ` / `URLSinaFactorQFQ` / `URLTHSDayKline` |
| `extend.Sina_QFQ` / `Sina_HFQ` / `THS_BFQ` / `THS_QFQ` / `THS_HFQ` | `extend.SinaQFQ` / `SinaHFQ` / `THSBFQ` / `THSQFQ` / `THSHFQ` |
| `protocol.Quote.ReversedBytes0..9` | `protocol.Quote.Reserved0..9` |
| `protocol.Trades.Volume2()` | `protocol.Trades.SideVolumes()`，仍返回主动卖出和主动买入的股数 |

`update` 表的名称与 Key/Time 列、行情数据库表列、`updated.db`、`min/` 数据目录均不变。JSON 名称与当前 Go 字段一致：`Reserved0..9`、`Store`、`ClientPool`，不再导出 Tracker，不保留旧拼写。协议原始字段的数值与单位不变。

早期源码统一采用小写下划线命名。拆库后，代码服务和分笔下载分别见 `tdx-pull/httpserver/metadata.go` 和 `tdx-pull/trade.go`。第三方比例因子模型为 `extend/spider/factor.go`；扩展 HTTP handler 为 `tdx-pull/httpserver/handler_ex.go`，传输写入为 `conn_writer.go`。跨市场示例统一使用 [GetKline](../examples/GetKline/main.go) 的证券前缀参数，原 UnifiedClient 独立示例已删除；真实扩展测试名称改为 `TestExLive`，原 `TDX_EXHQ_LIVE` 环境开关保持不变。

## 扩展功能按职责拆包

以下入口从 `extend` 根包迁入 SDK 子包或独立模块。原函数、类型和常量已从根包移除，不提供兼容转发；直接使用子包以缩小依赖范围。

| 旧入口 | 新入口（省略相同的函数或类型名） |
|---|---|
| `extend.ReadDay/ReadMinute1/ReadMinute5`、`WriteDay/WriteMinute1/WriteMinute5` | `extend/local` |
| `extend.KlinesToCSV/TradesToCSV` | `github.com/injoyai/tdx-pull/export` |
| `extend.NewPullTrade/PullTrade` | `pull.NewTrade/Trade` |
| `extend.GetSinaFactor*`、`GetTHSDayKline*`、`Factor/Factors` 及新浪/同花顺常量 | `extend/spider` |
| `extend.ListenCodesHTTP/ListenCodesAndGbbqHTTP` | `httpserver.CodesHandler`；监听由应用管理 |
| `extend.DialCodesHTTP/DialGbbqHTTP`、`CodesHTTP/GbbqHTTP` | `httpclient.New` 和显式 FetchCodes/FetchGbbq |

`extend/local` 与 `extend/spider` 的导入前缀为 `github.com/injoyai/tdx/v2/`。其余入口按[独立模块导入表](#独立模块-tdx-pull)迁移。`extend` 根包不再重复导出这些类型。反射或 `%T` 获得的定义包路径会变为新子包。目录拆分后的进一步接口收敛见本文开头：CSV 直接接收统一业务数据，HTTP 刷新和监听改由应用管理。CSV 表头与 BOM、本地文件的价格/量/时间及占位规则保持不变。第三方比例因子仍不等于 `protocol.Factor` 仿射模型。

`protocol/unit.go` 的实现按职责拆入 `encoding.go`、`code.go`、`format.go`、`math.go` 和 `time.go`，包名、公开名称和算法不变。工具基础设施仍位于 `lib`，私有辅助函数跟随所属功能包，不新增通用 `utils` 包。详见 [扩展功能说明](../extend/README.md)。

## 开发版本接口收敛

当前 v2 仍在开发，不保留旧接口兼容层：

- `pull` 的市场类型、常量与 `ToShares/FromShares` 直接使用 `protocol`；解析统一为 `pull.ParseCode`。完整市场键和简称输入都规范化为同一代码与文件名，例如 `sh.600000` 与 `sh/stock.600000` 均使用 `sh600000.db`，不自动搬迁旧文件。
- 港股股票、基金和指数的 `Exchange.String()` 均返回 `hk`，`model.Code.Key()` 返回 `hk.00700`、`hk.02800`、`hk.HSI` 等点分隔代码。协议市场编号分别为 `31`、`49`、`27`。旧别名 `hi` 已删除。
- `codes.NewSQLite/workday.NewSQLite` 已移除，使用 storage 后端读取快照，再通过 metadata.NewCodes/NewWorkday 构造查询；`DefaultCodes` 已移除。
- `MQuote.Decode` 和 `ParseBlockFile` 直接返回解码错误，不保留忽略错误的包装或 `Checked` 双入口。
- HTTP `/quote`、`/kline/*`、`/minute/*`、`/trade/*` 按证券前缀选择标准或已启用的扩展池，直接返回 Go 统一结果。`/code` 必须传 `count`，`start` 为 uint32；`/count` 返回整数。
- 指数使用 `/kline/*`；移除 `/index/*` 和重复的扩展行情路由。市场发现使用 `/markets`，区间 K 线使用 `/kline/range`。保留 `/ex/count`、`/ex/instruments` 的原始协议全市场发现能力及 `/ex/quote_list` 的批量报价。
- 数据库保留正常建表、原生/合成分钟覆盖语义、时区隔离与事务保护，不承诺旧库字段或数据口径自动迁移。

详见 `tdx-pull/httpserver/README.md`。


## 价格统一为 float64

`protocol.Price`、`protocol.Yuan` 和价格的 `.Float64()` / `.Int64()` / `.Abs()` 方法已移除，无兼容别名。标准 `Kline` 的昨收/OHLC/成交额、`Trade.Price`、`PriceNumber.Price`、五档和集合竞价价格，以及 `Factor.Last` 均改为 `float64`，单位由整数厘改为元。价格差、成交额、均价及 MA/EMA/MACD/BOLL/ATR/VWAP 也返回浮点元值；RSI 保持整数百分比返回值，内部计算使用浮点涨跌额。

```go
// 旧：Close: protocol.Price(12340)，或 protocol.Yuan(12.34)
k := &protocol.Kline{Close: 12.34, Amount: 123400.50}
price := k.Close                // 直接使用元值
adjusted := factor.QFQPrice(price)
difference := math.Abs(k.High - k.Low)
```

- 标准报价的整数分、K 线/实时分时的整数厘和历史分时/分笔的差值仍按协议尺度解码；累计差值先用整数求和，再转换为浮点，避免累计误差。变长整数的校验和尺度转换由对应协议消息的解码器完成，原 `GetPrice`、`CutInt`、`CutInt64` 入口已移除。
- 统一业务接口及 `pull` 数据库已有的价格/金额单位保持不变。`Standard`、`StandardResponse()`、集合竞价及直接返回协议模型的 JSON 价格/金额由整数厘变为浮点元值；已有手写整数厘字面量及序列化快照须主动除以 1000 后迁移，不能按新单位直接读取旧 JSON。
- 扩展分笔 `ExTradeTick.Price` 保留原始 `uint32`。港股主板、香港基金、美股和国内期货合约的业务 `Trade.Price` 按市场配置除以 1,000。港股基金使用港股买卖标记，美股的未确认方向为 0。
- 指标不再截断为整数厘，可能与旧版结果有小幅差异。复权 `QFQPrice/HFQPrice` 仍按现有约定四舍五入到分；`XRXD.Pre` 返回未截断的浮点参考价。
- `.day/.lc1/.lc5` 的磁盘格式不变：日线价格在写入时四舍五入到整数分，分钟价格/金额保留文件原有的 `float32` 精度，读取时不再截断为厘。写入器拒绝 NaN、Inf 和超出格式范围的值；日线价格还必须处于无符号整数分范围。成交量单位和尾盘占位规则保持不变。
- `float64` 仍有二进制表示误差；计算结果比较应按来源精度和业务容差处理，不提供精确十进制结算保证。


### 指标、复权和 CSV 的数量边界

`KlineResp.Klines()` 直接转换统一记录，不再受旧 `protocol.KlineResp.Count uint16` 的 65535 条限制；仍校验标准来源、原始记录和非负整百股。`StandardResponse()` 的旧类型限制和标准行情 16 位偏移上限保留。扩展行情 K 线自动分页改用 32 位偏移，原有 `Client`、`KlineReader` 和 `MEx.FrameBars` 的签名不变。

`pull.Config.EndAt` 留空时仍按增量更新。`Recheck` 允许重跑已完成的任务，单独调早 `StartAt` 仍可能跳过最后一条之前的缺口。例如已有 15:00、缺少 14:59 时，只启用 `Minute`，将 `StartAt` 和 `EndAt` 都设为该交易日，即可重新请求当天的分钟线。回补要求后端实现 `storage.MinuteRangeStore`，能补入的记录取决于行情源实际返回的数据。参见 `tdx-pull/README.md` 的“指定分钟回补区间”。

Client 的 `KlineResp.Klines()` 返回整数手成交量，由统一成交量换算，随后可交给 metadata.Gbbq.QFQ/HFQ、`VWAP()` 和 `local.Write*`。股票原始量已为手，正常输入的结果不变；不能无损换算为整数手时返回错误。直接调用 `QFQ` / `HFQ` 仍保留输入量额，调用方须先归一化输入。CSV 入口改为直接接收统一 Client 的 List（股数）；复权或本地文件数据需要显式转换，不能直接传入协议整数手。

`spider.GetTHSDayKline` 不再舍入成交量：源股数不是非负整数、溢出或不能整除 100 时返回错误；Full 系列的不复权数据也统一为整数手。调用同花顺接口前请确认六位代码能按 `protocol.AddPrefix` 还原请求市场。同花顺组合查询和新浪因子合并要求交易日一一匹配，详见[第三方数据源](../extend/README.md#第三方数据源)。

`workday` 刷新直接使用 Client 的 `Time` 源日期，不再要求 `Standard` 原始记录。非法日期导致本轮插入失败；既有固定东八区 15:00 的 Unix 缓存键、数据库结构和交易日查询方式不变。


### 历史分笔下载并入 pull

`extend/pulltrade` 包已删除，当前使用 `tdx-pull` 根包，不保留兼容转发或类型别名。

| 旧入口 | 当前入口 |
| --- | --- |
| `pulltrade.NewPullTrade(dir)` | `pull.NewTrade(dir)` |
| `pulltrade.PullTrade` | `pull.Trade` |
| `downloader.Pull(ctx, m, code)` / `PullYear(ctx, m, year, code)` | 设置 downloader 的 Pool、Workday、CodeName，调用 `Pull(ctx, startYear, endYear, code)` / `PullYear(ctx, year, code)` |

调用方改用 `import pull "github.com/injoyai/tdx-pull"`，并更新构造函数和类型名。分笔请求、交易日遍历、错误传播、取消检查、CSV 路径、各周期合成及量额口径保持不变；CSV 编码由 `github.com/injoyai/tdx-pull/export` 负责。该下载器直接使用调用方提供的连接池和交易日历，代码表仅用于导出名称，不引入 K 线 Service 的数据库和更新标记初始化。

重导已有年度 CSV 时，交易日历还要提供 `Status(time.Time) (bool, bool)`，第二个返回值表示来源是否覆盖该日。`metadata.Workday` 已实现。仅有 `RangeYear` 的自定义日历仍可首次导出。覆盖不足、没有可替换的数据、旧 CSV 无法核对或分笔及任一周期分钟线的单日记录数减少时，返回错误并保留该证券当年的全部旧文件。详见 `tdx-pull/README.md` 的“历史分笔下载与 CSV 导出”。

### pull 直接接入连接池与存储

Config.Pool／ExPool 提供来源连接，Store 提供行情持久化。元数据获取仅需 Pool，不需要存储或行情市场注册。CodesStore、GbbqStore、WorkdayStore 接口及同名配置字段已删除；SQLite 的具体元数据读写方法保留，由应用显式调用。

标准证券代码发现使用 ListCodes(ctx)，每轮固定一次；行情 Unit 可以继续自定义发现，不被框架按市场名强制替换。指定证券时跳过发现。股本与日历查询对象不传入行情服务。生命周期、错误处理和快照发布见 `tdx-pull/docs/data-architecture.md`。

### 请求取消、市场调度和同步输出

`tdx.Client` 保留 72 个方法。`tdx.WithContext(ctx, client)` 建立共享连接的请求视图，`Pool.DoContext` 自动绑定。取消视图不结束原客户端重连生命周期，回调不得保留或关闭视图，也不得修改共享超时。首次连接总预算现为 30 秒（含重试与握手），查询 context 可以设置更短期限，SetTimeout 仍只配置单次请求。

自定义行情市场需补充 Schedule() pull.Schedule 或 Config.Schedules 对应条目；内置市场的默认更新时点见 `tdx-pull/README.md` 的“收盘后更新”。Schedule.Delay=0 表示不延迟。显式调度变化参与任务去重；原标记保留，不删除历史数据。空发现不写完成标记。自动证券池变化后，可更新 UniverseVersion 并重新构造服务以触发同窗口补拉。

pull 默认不创建终端进度条；需要展示时配置 OnProgress（见 `tdx-pull/examples/pull`）。回调串行执行且 Completed 包含最终失败项，应及时返回且不能同步重入 Update。Retry 是每阶段最大尝试次数，适用于瞬时错误、日线与分钟快照冲突和分钟中间件版本变化。RetryDelay 默认五秒、倍增至最多三十秒。自定义可重试错误实现 Temporary() bool 并返回 true。


## 更新选项、阶段事件与公开验收

`Update(true)` 仍仅表示允许提前执行。新增 `UpdateWithOptions(ctx, pull.UpdateOptions{Recheck: true})`，在收盘允许窗口内忽略完成标记，再次执行原增量检查；提前复查同时设置 `AllowEarly: true`。不会重扫已覆盖历史或清空分钟空扫描缓存。复查失败不删除旧成功标记，再试继续使用 Recheck。

`OnProgress` 和 `Progress` 保留原逐证券通知契约。新增 `Config.OnEvent` 接收阶段／市场终态，状态为 skipped、no_data、success、failed。第三方任务可实现 `ResultUnit`，提供最后一次尝试的记录数及最新源时间。仅实现 `Unit` 的任务无需修改，事件中 `Result.Known=false` 表示计数未知。Config 应使用带字段名的结构字面量。详见 `tdx-pull/docs/public-contracts.md`。

以前未配置 `OnEvent` 时，更新会调用普通拉取方法。现在只要任务实现了 `ResultUnit`，更新就会调用结果方法。若自定义包装器嵌入了 `ResultUnit` 实现，原先只覆写了 `FetchDay` 或 `FetchMinute`，请同步覆写对应的 `FetchDayResult` 或 `FetchMinuteResult`，否则更新时会绕过包装器的自定义逻辑。

其他存储后端导入 `github.com/injoyai/tdx-pull/storage/storagetest`，以独立空测试数据集运行基础契约；设置 Fixture.Fail 可验证实际事务失败回滚，无故障钩子时三个事务用例显示 SKIP。接入说明见 `tdx-pull/storage/storagetest/README.md`。BarStore 及 Unit 原方法集不变。

SQLite 为修复大小写／Unicode 文件名碰撞，目录格式升级到 source-time-v2。路径段保留小写 ASCII、数字及 `-_.`，其他字节编码为 `~hh`（含大写及 `~`）；`cff.IF2609` 的日线路径为 `cff/day/~49~462609.db`。**旧 source-time-v1 目录拒绝打开，使用新目录重新构建数据；不兼容、不自动迁移或清理旧目录。** 曾混写的旧文件无法靠文件名恢复证券身份。
