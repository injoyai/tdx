# v2 迁移指南

SDK 模块路径为 `github.com/injoyai/tdx/v2`，根包名为 `tdx`。行情连接、协议与市场规则、`extend/local`、`extend/spider` 和 `lib/gbbq` 继续使用原路径。

新增的 [lib/finance](finance.md) 可独立导入，不改变已有的 `Client.GetFinanceInfo` 和 `lib/f10` 调用。财务包的 FN 编号与 F10 表的列号各自独立。

股票包中仅有年月的记录现在可以正常读取。`StockRecord.Date` 可能为 `YYYY-MM`、`YYYY-MM-DD` 或空字符串。`GetStocks` 和 `WalkStocks` 的查询范围覆盖整月时会返回该月的年月记录。按日处理时请只使用 `YYYY-MM-DD` 格式的记录。

已接入开发版的调用方请用 `StockRecord.Series` 区分 GP、BK、SC，原 `Block` 判断改为 `r.Series == finance.BK`。FN183、FN184 的字段名分别由 `RevenueGrowth`、`NetProfitGrowth` 改为 `TotalRevenueGrowth`、`ParentNetProfitGrowth`，数值保持不变。

## 证券代码格式

香港创业板（`ExchangeKG`，48）已内置。请移除应用对该市场的重复注册。使用 `kg.08017` 或 `kg/stock.08017` 查询，`hk` 简写仍只在主板和基金中确认数字代码的归属。直接解码周、月、季、年线时，`Trade` 已从百股换算为股，K 线 `Amount` 返回港元。

香港金融期货（`ExchangePR`，23）和香港股票期货（`ExchangePH`，25）已内置。请移除应用对这两个市场的重复注册，按名录使用 `pr.HSI2612`、`ph.TCH2612` 等合约代码。直接解码周、月、季、年线时，`Trade` 已换算为张，无需再乘 100。香港金融期货须保留夜盘和日盘的报文顺序。

B股转H股（`ExchangeHB`，43）已内置。请移除重复注册，按该市场名录使用 `hb.299883` 等六位代码。直接解码周线及以上、报价、分时和分笔时，数量已由百股换算为股。日线和分钟线仍以股计。

港股暗盘（`ExchangeAP`，98）已内置。请移除重复注册，按名录保留券商后缀，同一新股的 `ap.03917F` 和 `ap.03917H` 分开存储。直接解码周线及以上时，数量已由百股换算为股。

香港金融期货和港股暗盘的一分钟线请用 `GetKlineMinute` 分页查询。`GetKlineRange` 暂不支持这两个市场。直接调用 `protocol.MEx.DecodeBarsRange` 且不传规则时，旧版对未注册市场保留原始数量，注册后未开放的区间数量 `Trade` 为 0，不能据此认定没有成交。

基本汇率（10）和交叉汇率（11）已内置。请移除重复注册。查询和 `CodeKey()` 使用 `fe.EURUSD`、`fx.EURCHF` 等格式，代码主体统一大写。报价单位以各自名录为准，不统一折算为每一单位外币。分钟线按报文顺序处理，跨午夜仍可沿用同一交易日期。

COMEX（16）、NYMEX（17）和 CBOT（18）已内置。请移除重复注册。使用 `co.GC27G`、`ny.CL27G`、`cb.ZS27H` 等名录代码，保留合约大小写。完整键包含品类，例如 `co/future.GC27G`。直接解码周月季年线时，`Trade` 已从百张换算为张，无需再乘 100。跨午夜请按报文顺序合并分钟线。

新三板（44）、德国股票（73）和新加坡股票（78）已内置，请移除重复注册。直接解码周、月、季、年线时，`Trade` 已换算为股或份，无需再乘 100。

- 新三板的 `DecodeCode` 按[已接入的股票代码段](unified-client.md#数据契约)校验，查询可用 `nq/stock.830899` 或 `nq/bshare.420008`。92 开头的裸码仍归北交所。
- 德国股票使用 `de.ADS` 等代码。日内 `Time` 已转换为柏林当地时间，无需再次换算。读取报文时间请用 `Extended.Datetime`。各周期 `Amount` 均为 nil。
- 新加坡市场的查询和 `CodeKey()` 均使用 `se.D05` 等格式，请勿按市场名称自行补充 `/stock`。日线及以上按原币种返回成交额。分钟线 `Amount` 为 nil。

仅预留编号和简称的市场见[市场码对照表](../README.md#市场码对照表)，包括香港金融期权（24）和香港股票期权（26）。这些市场仍需应用注册才能查询行情。已使用自定义市场的应用请核对简称和编号是否配对，例如香港金融期权 24 使用 `pj`。同一编号使用其他简称或同一简称绑定其他编号时，注册会失败。

`GetMarkets()` 返回的扩展临时股（编号 1）简称已从 `sh` 修正为服务器返回的 `TP`。标准上海市场仍为 `sh`。缓存市场表时，请用 `Protocol` 和 `Market` 共同区分记录。

广期所商品期权（`ExchangeGFEO`，67）已内置。请移除应用对该市场的重复注册。`DecodeCode` 原先接受的六位数字改为名录中的八位编码，例如 `gfeo.LC924ABL`。按合约名 `LC2702-C-100000` 查找名录条目后，使用 `Instrument.QueryCode()` 查询。直接解码周、月、季、年 K 线时，`Trade` 已从百手换算为手，无需再乘 100。

上期所商品期权（`ExchangeSHFO`，6）已内置。请移除应用对该市场的重复注册。`DecodeCode` 原先接受的六位数字改为名录中的八位编码，例如 `shfo.BR920TBL`。可按合约名 `BR2702-C-19000` 查找名录条目，使用 `Instrument.QueryCode()` 查询。直接解码周、月、季、年 K 线时，`Trade` 已从百手换算为手，无需再乘 100。保留分钟线的夜盘、日盘顺序。

中金所股指期权（`ExchangeCFFO`，7）已内置。请移除应用对该市场的重复注册。`DecodeCode` 原先接受的六位数字改为通达信名录中的八位编码，例如 `cffo.IO910669`。可按合约名 `IO2701-C-4000` 在名录中查找对应编码。直接解码周、月、季、年 K 线时，`Trade` 已从百张换算为张，无需再乘 100。

上海个股期权（`ExchangeSHO`，8）和深圳个股期权（`ExchangeSZO`，9）已内置。请移除应用对这两个市场的重复注册。`DecodeCode` 现在要求八位合约编码，上海以 1 开头，例如 `sho.10013027`，深圳使用[深交所期权编码区间](https://www.szse.cn/marketServices/technicalservice/doc/P020240510623040090566.pdf#page=6)，例如 `szo.90008243`。直接解码扩展 K 线时，周线及以上的 `Trade` 已从百张换算为张，无需再乘 100。

上海黄金日结行情（`ExchangeSGE`，46）已内置。请移除应用对该市场的重复注册，保留合约代码的大小写和标点，例如 `sge.Au99.99`、`sge.Au(T+D)`。直接解码扩展 K 线时，`Trade` 和 `Amount` 已按[市场规则](unified-client.md#数据契约)返回千克和人民币元，无需再次换算。

开放式基金净值（`ExchangeOF`，33）已内置。请移除应用对该市场的重复注册。`DecodeCode` 现在要求六位数字基金代码，例如 `of.000001` 或 `of/fund.000001`。

货币型基金（`ExchangeFB`，34）已内置。请移除应用对该市场的重复注册。使用 `fb.005097` 或 `fb/fund.005097` 查询七日年化收益率，单位为百分数。使用万份收益或单位净值的应用需注意[字段口径](unified-client.md#数据契约)。

国内宏观指标（`ExchangeHG`，38）已内置。请移除应用对该市场的重复注册。`DecodeCode` 现在要求代码主体以一位数字和下划线开头，长度上限由 6 字节扩展到 9 字节，字母统一转为大写。使用 `hg.2_CPI`、`hg.9_930994` 等名录代码查询日、周、年线。月度和年度指标通过日线获取原始观测值，详见[字段口径](unified-client.md#数据契约)。

阳光私募基金（`ExchangeTA`，56）已内置。请移除应用对该市场的重复注册。使用 `ta.S20717` 或 `ta/fund.S20717` 查询单位净值。名录仍保留全部代码，符合[代码格式](unified-client.md#代码与市场)的产品可查询日、周、月、季、年线。

券商集合理财（`ExchangeTB`，57）已内置。请移除应用对该市场的重复注册。使用 `tb.880007` 或 `tb/fund.880007` 查询单位净值，需要累计净值的应用请注意[字段口径](unified-client.md#数据契约)。

券商货币理财（`ExchangeTC`，58）已内置。请移除应用对该市场的重复注册。使用 `tc.940018` 或 `tc/fund.940018` 查询七日年化收益率。与券商集合理财的单位净值口径不同，详见[数据契约](unified-client.md#数据契约)。

风控指数使用 `ExchangeTZ`（68）和 `MarketTZ`（`tz`）。请移除与 68 或 `tz` 冲突的自定义注册。`GetMarkets()` 中扩展 68 的 `ShortName` 现为 `tz`，`Extended.ShortName` 保留 `TZ`。名录中的 ETF 期权成交比可用 `tz.UV050` 或 `tz/index.UV050` 查询 K 线。直接解码这类 K 线时，`Trade` 和 `Amount` 已换算为张和元，请移除重复换算。

华证指数现使用扩展行情的 `ExchangeBZ`（69）和 `MarketBZ`（`bz`）。请移除与 69 或 `bz` 冲突的自定义注册，按市场 69 的名录查询。量化枚举的 `SSI`（68）不能直接用于扩展行情。直接解码华证 K 线时，`Trade` 和 `Amount` 已换算为股和元，请移除重复换算。

国证指数（`ExchangeCNI`，102）已内置。原先自行注册该市场的应用应移除重复注册，改用 `cni.980015` 或 `cni/index.980015`。直接解码扩展 K 线时，`Trade` 和 `Amount` 现按[市场规则](unified-client.md#数据契约)返回股数及原币种金额，请移除手动换算。

更多其它指数（`ExchangeMZ`，105）已内置。请移除应用对该市场的重复注册。名录包含多类代码，查询中证商品指数时使用六位数字，例如 `mz.000001` 或 `mz/index.000001`。裸码 `000001` 仍归深圳股票。

SDK 查询中的市场键不区分大小写，规范查询输出使用小写市场键和点分隔符。沪深北默认启用 [`CompactCode` 和 `BareStock`](unified-client.md#市场中间件)，支持简称直拼六位数字，A 股还可省略市场前缀。`600000`、`SH600000`、`SH.600000` 和 `Sh/Stock.600000` 的 `QueryCode()` 均为 `sh.600000`。其他市场和完整市场键必须保留点。

| 旧输入 | 新输入 |
|---|---|
| `600000.sh`、`600000.1`、`上海600000` | `sh600000`、`sh.600000` 或 `sh/stock.600000` |
| `000001` | 默认指向 `sz.000001`，上证指数用 `sh.000001` 或 `sh/index.000001` |
| `00700.31`、`02800.49`、`HSI` | `hk/stock.00700`、`hk/fund.02800`、`hk/index.HSI` |
| `BRK.B.US`、`IF2609.CFF` | `us.BRK.B`、`cff.IF2609` |

- 扩展代码最多 9 字节，美股须含字母，期货合约须同时含字母和数字，期货类指数接受 `qhz.IMCI`。`CodeKey()` 对已注册品种输出完整键，例如 `cff/future.IF2609`、`qhz/index.IMCI`、`csi/index.000300` 和 `wi/index.A_IXIC`。自定义市场保留自己的代码规则。
- `Instrument.CodeKey()` 返回完整市场键形式，例如 `sh/stock.600000`。`QueryCode()` 可用于再次查询，保留已确定的港股路由。`AddPrefix` 仅供主动转换裸数字，返回点分隔代码。独立的交易所参数仍按 `ParseExchange` 解析。
- 沪市 `900xxx` 和深市 `20xxxx` 从 `SecurityOther` 改为 `protocol.SecurityBShare`。`CodeKey()` 返回 `sh/bshare.900901`、`sz/bshare.200012` 等完整键。原有带市场的简写和存储键不变。`IsStock` 和 `GetStockCodeAll` 仍只匹配 A 股。
- 原先归为 `SecurityOther` 的上海 `551xxx` 和深圳 `180101–180999`、`181001–181999` 现归为 `SecurityFund`，上海 `999997`、`999998` 归为 `SecurityIndex`。缓存名录的应用需刷新分类。如果旧版曾按非指数格式写入这两个指数别名的本地文件，读取前请核实成交量单位。
- 品类键由注册表生成。多品类共用路由时，路由 ID 不能占用品类键。多路由须各有独立 ID，不能占用共享简称或其他编号的品类键。

## 自定义市场定义变更

**自行实现 `protocol.Market` 的应用需要改代码。** 使用内置市场查询或单独调用 `protocol.NewMarket(def)` 的应用可保留原接入方式。完整示例见[多个品类共用一条路由](unified-client.md#多个品类共用一条路由)。

1. 每个“市场 + 品类”实现一个对象。将 `Info() protocol.MarketInfo` 改为 `Info() protocol.MarketSpec`，每个对象只填一条 `Route`。同一简称下的对象共用名称、调度和版本，同一协议编号的路由声明必须完全一致。
2. 新增 `Match(code string) bool`，将品类选择从 `Rules` 移到这里。同一路由首个对象的 `Resolve` 负责校验和规范化所有品类的代码。确定协议编号后，按注册顺序匹配规范化代码。
3. 注册时 `Rules` 要接受仅有 `Exchange`、代码为空的 `Instrument`。查询实际代码时，品类和竞价能力须与注册时一致。移除手填的 `RouteInfo.Kinds` 或 `MarketInfo.Products`。`MarketID.Info()` 仍返回汇总的 `(MarketInfo, bool)`。
4. 在启动时调用一次 `protocol.Register(stock, index)` 注册同一简称下的全部对象。单个对象仍可调用 `protocol.Register(m)`。同一编号下品类不能重复。`SecurityOther` 和跨编号重名的品类不生成 `前缀/品类` 键，查询时使用相应路由键。

`protocol.StandardRules(kind)` 已移除。按协议布局选用 `protocol.StockRules()`、`protocol.FundRules()`、`protocol.IndexRules()` 或 `protocol.BondRules()`。扩展行情继续使用 `protocol.ExtendedRules(kind)`。内置证券的实际规则通过 `instrument.Rules()` 读取。

手写 `InstrumentRules` 时，`Security` 仅声明分类。按需设置 `Finance`、`AuctionMinute`、`MinuteClockWrap` 和 `Day9VolumeScale`，见[字段说明](unified-client.md#配置行情规则)。原来依赖 `SecurityFuture` 推断跨午夜的自定义市场，须显式设置 `MinuteClockWrap=true`，通过 `protocol.NewMarket` 构造时也要在 `MarketDef` 中设置。

### 自定义市场的定义标识

`MarketID.Identity()` 返回已注册的自定义市场定义标识，同一市场的所有路由共享该标识。内置市场返回空字符串。自行实现市场时，代码归属或量价规则变更须同步更新同组的 `MarketSpec.Version`。

所有 `protocol.NewMarket` 对象均按匹配顺序计入同一份市场定义，包括单个对象。定义标识包含路由及各对象的代码模式、品类、量价配置和跨午夜设置。单对象市场的标识格式有变化。自定义市场启用日内时间换算时，报文时区和市场时区共同参与标识计算。仅调整收盘时间不改变标识。

从仍有 `MarketInfo.PreferBareSymbol` 和 `RouteInfo.BareSymbols` 的旧版升级时，请删除这两个字段的读写。自定义市场的代码仍须带市场前缀。自行实现的市场即使旧字段均为零值，删除字段也会改变定义标识。该项变化不影响内置市场或单独注册的 `protocol.NewMarket` 对象。

## K 线返回字段与分页

- 删除 `KlineResp.Skipped`，响应不再提供 `Next()`。只取一页仍用 `GetKline`。原先累加 `Count + Skipped` 或调用 `Next()` 的循环改用 [`GetKlineAll` 或 `GetKlineUntil`](unified-client.md#统一返回规范)。两者返回合并后的列表，应用可按需分批处理。不要用 `Count` 推算偏移或用短页判断结束。
- `KlineResp.Category` 改为业务周期。日线按 `protocol.TypeKlineDay`（9）判断，一分钟按 `protocol.TypeKlineMinute`（7）判断。直接解码报文或换算原始量时，使用实际报文的周期编号。当前发包编号可从 `rules.Kline(category, protocol.KlinePage).Category` 或区间模式 `protocol.KlineRange` 查询。
- 删除 `Kline.RangeExtended`。扩展区间结果与普通分页共用 `Kline.Extended`，结算价从 `RangeExtended.SettlementPrice` 改读 `Extended.Price`，其余原始字段同名。同步更新 JSON 消费方。底层 `protocol.MEx.DecodeBarsRange` 仍返回 `[]protocol.ExRangeKline`。

## 行情查询边界

- 普通和区间扩展 K 线的 `Extended.Amount` 已在解码时换算为原币种金额，与 `*Kline.Amount` 一致。读取中证指数、港股指数时移除额外的 ×1,000,000，自定义市场也要移除手动倍率。旧缓存若只保存了未换算的扩展金额，需按旧规则转换一次或重新解码。已保存的外层 `Kline.Amount` 无需转换。
- `protocol.ExKline.Amount` 和新增的 `protocol.ExRangeKline.Amount` 遵循同一规则。按位置初始化 `ExRangeKline` 的调用方请改用具名字段。未声明成交额时两者均为 0，统一查询返回 `Kline.Amount=nil`。期货持仓仍读 `Extended.Position`。
- 扩展区间有成交额时，`KlineRule.AmountField` 从 `AmountInPosition` 改为 `AmountInAmount`。请直接读取 `ExRangeKline.Amount`，无需重新解释 `Position` 或再乘 `AmountScale`。
- 拆分集合竞价时，09:25 之前的分笔不再影响竞价和首分钟的 `Standard.Order`。市场层的 `market.AuctionTrade`和 `market.AuctionBar` 新增 `Order` 字段，表示成交单数，缺失时为 0。按位置初始化这些结构体的代码需改用字段名。
- 自定义市场的分时和分笔启用价格时，`PriceDivisor` 必须为有限正数。无可用价格时声明 `Fields.Price=false`，价格换算溢出时查询返回错误。
- 沪深北历史分时超过 240 条时报错。扩展分时允许跨午夜，首条分钟编号必须小于 1440，后续编号必须小于首条编号加 1440。独立的 09:30 集合竞价分钟不计入历史分时。
- 扩展分笔按具体品种的 `Trade.Nature` 解码。`protocol.ExTradeCache` 新增可选的 `Nature`，按位置初始化的调用方请改用具名字段，如 `protocol.ExTradeCache{Market: 31}`。只传市场号时按市场默认编码解析。
- 港股首次 `GetQuote` 直接复用本次确认归属的有效报价。查询取消时停止等待归属保存，已开始的 `AssignmentStore.Save` 仍会完成。自定义存储须自行控制超时。
- `protocol.Trade.Number <= 0` 时，`AvgVolume()` 和 `AvgAmount()` 均返回 0。需要区分缺少单数与真实零值时，请先检查 `Number`。

## 分钟数据与复权修正

- `ApplyQFQ` 和 `ApplyHFQ` 继续四舍五入到分。需要保留浮点计算结果时，使用相同参数调用 `ApplyQFQFull` 或 `ApplyHFQFull`，用未复权日线重新计算。
- `Gbbq.XRXD()` 保留事件的有效小数位。升级后请用原始股本事件及日线重算缓存的复权因子和复权价，无需重拉仍保留原始精度的事件。`protocol.Factor` 增加了私有精确系数，请将按位置初始化改为具名字段，例如 `protocol.Factor{QFQMul: 1, HFQMul: 1}`。公开 JSON 字段保持原样，精确系数不会随 JSON 保存。详见[复权算法](gbbq_除权除息与复权算法.md)。
- `Trades.Klines(date)` 及分笔补线在当日首次有效成交前以 0 表示未知价格。使用合成线回测时，应跳过这些无成交、无价格的分钟。
- `Klines.Merge` 和 `Merge241` 在计算四价时跳过尚无价格的占位分钟，保留原始零价。首笔成交所在周期的开盘和最低价可能变化。协议合成线的无价标记仅在内存中保留，请先合并再序列化 `protocol.Kline`。
- `ApplyQFQ` 和 `ApplyHFQ` 按上一交易日的因子转换非零昨收，零值继续表示缺失。因子集不含更早交易日时仍按首日因子转换。计算区间起点的除权日收益时，请在生成因子时包含前一交易日，复权后再裁剪输出。
- 北交所代码报表为空、仅有注释或存在损坏行时，`GetCodeAll(protocol.ExchangeBJ)` 返回错误。
- 已移除 `protocol.FixKlineTime` 和 `TradingSession.LunchTimeFix()`。直接构造 `protocol.KlineCache` 时请移除 `Session` 字段。沪深北日内 K 线使用 `All`、`Until` 或标准区间查询即可自动校正午休时间，删除合页后手动修正的调用。单页和 `stop` 仍使用报文时间。
- 自定义分钟处理后，先将业务字段写回 `List` 并同步 `Count`，再为指标和本地文件调用 `KlineResp.Klines()`。它使用处理后的一分钟时间、四价和量额，金额缺失时返回错误。读取原始记录请用 `StandardResponse()`。
- 自行合页时，先按报文时间排序去重，通过 `instrument.Rules()` 取得规则。若 `fix := rules.KlineTimeFix(category)` 非 nil，将相邻三根标准协议时间传给 `fix(prev, current, next)`，用返回值更新中间一根时间。已有 11:30 或上下文不足时保留 13:00。
- 将 `bars := ks.Merge241(n)` 改为 `bars, err := ks.Merge241(n)`，检查错误后再使用结果。周期为正时，空记录、同一天内重复的分钟、标准 241 个时刻以外的分钟都会返回错误和空结果（`nil`）。例如原生 K 线的 13:00 无法直接归入 11:30 或 13:01，请先核实来源。

## 公开接口契约收敛

本轮开发版接口直接调整，不新增旧名称转发：

| 原用法 | 当前用法 |
| --- | --- |
| 直接访问具体连接的 Client／Wait／Logger／Event，调用 Reset／Restart／Read 等上游方法 | 内部字段已私有化；连接仅保留业务接口、SendFrame、Write 系列及 Done／Closed／Err／GetKey。协议与日志配置通过构造选项传入，关闭使用 Close |
| `update.StartTimer` | 已移除。由应用安排定时任务，见[定时任务迁移](#定时任务迁移) |
| protocol.Kline.RiseRate() 返回百分数 | 接收 (ratio, available)，0.01 表示 1%；需要百分数时显式乘 100。区分不可用和真实零涨跌 |
| 同花顺组合接口要求 tdx.Client | 改为 spider.DaySource，只需实现 GetKlineDayAll；完整 Client 仍可直接传入 |
| local.ReadDay／ReadMinute1／ReadMinute5 | 截断、非法日期／时分、非有限值时返回错误，允许股票零股，不返回部分记录；合法量价和占位规则不变 |

## 遗留接口收敛

本轮直接调整开发阶段接口，不保留旧入口转发。

| 原用法 | 当前用法 |
| --- | --- |
| 自定义 ClientPool 只实现 Do | `tdx.ClientPool[T]` 要求 `DoContext(context.Context, func(T) error) error`，池负责取消等待和绑定请求视图 |
| 手动发送扩展品种帧并分页 | 使用 `tdx.ExClient.GetInstruments`，由 SDK 完成全局分页及完整性校验 |
| tdx.DialPoolFunc | 已移除。以标准池为例，应用需要工厂时可声明 `func() (tdx.ClientPool[tdx.StClient], error)` |
| protocol.Message | 已移除；发送协议请求直接使用 *protocol.Frame |
| protocol.KlineReq 及其 Bytes | 使用 protocol.MKline.Frame(category, code, start, count)，code 包含交易所前缀 |
| protocol.GetPrice、CutInt、CutInt64 | 已移除宽松解码入口；协议消息使用对应 M*.Decode，内部统一校验变长整数的边界和结束位 |
| protocol.String、GetHourMinute、tdx.IntegerDay | 已移除孤立工具；通用字节和日期处理由应用按自身输入契约完成 |
| protocol.Kline.Amplitude | 使用 MaxDifference，仍返回 High-Low 的价差，单位不变 |

`Pool[T]` 保留 Get、Put、Do、Go。同步业务通过 DoContext 借用，原生客户端支持取消等待连接、等待响应和后续分页。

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

对端断开时，仍在等待响应且没有收到结果的请求会返回 `net.ErrClosed`。在底层同步写入（包括 `OnWrite`）或构造时注册的连接、消息和断开回调执行期间，`Close()` 发起关闭后即返回。需要确认退出时，在写入和回调结束后等待具体连接的 `Done()` 或再次调用统一客户端的 `Close()`。扩展行情 `GetQuoteList` 会拒绝混入其他市场或超过请求条数的响应。

ios v2.0.16 会忽略 `client.WithWriteWith` 转换函数返回的错误。若要在写入前拒绝发送，请通过 `c.OnWrite(func(write func() error) error { … })` 返回错误，只在允许发送时调用 `write()`。

## 日志改为标准库

tdx 和扩展包使用 log/slog，默认日志跟随应用的 slog.Default。新增 WithLogger(*slog.Logger) 设置独立连接日志；nil 回到默认日志，SDK 不修改全局配置。不新增日志接口或独立日志包。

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

`github.com/injoyai/tdx/v2/lib/update` 已移除。定时任务由应用自行安排。

## 市场默认时区与收盘时间

`protocol.MarketInfo` 新增 `TimeZone string` 和 `CloseTime string`，由 `MarketID.Info()` 返回市场的 IANA 时区和当地收盘时间（`HH:MM`，不含延迟），供调用方调度使用。各市场取值见[统一接口文档](unified-client.md)。

已有的 `MarketID` 常量值保持不变。新增的预留键无需配置。`MarketID.Info()` 返回 `(MarketInfo, bool)`，未注册的市场键返回空资料及 `false`。基本汇率（10）、交叉汇率（11）、国际指数（12）、COMEX（16）、NYMEX（17）、CBOT（18）、开放式基金净值（33）、货币型基金（34）、国内宏观指标（38）、阳光私募基金（56）、券商集合理财（57）、券商货币理财（58）和更多其它指数（105）的 `TimeZone` 和 `CloseTime` 留空。

`MarketSpec`、`MarketInfo` 和 `MarketDef` 增加 `SourceTimeZone`，结构体字面量请使用字段名。该字段声明扩展日内 K 线、历史分时及历史分笔的来源时区，统一结果使用市场的 `TimeZone`。自定义市场的时区与[定义标识](#自定义市场的定义标识)共用同一声明。使用示例见 [统一接口文档](unified-client.md)。

扩展历史分时 `GetHistoryMinute` 保留请求日期。美股返回纽约当地时分，调用方应移除重复换算。实时分时 `GetMinute` 没有日期，仍返回源时区的时分。两者的 `Minute.Time` 均为 `HH:MM`。读取原始 `ExMinuteTick` 时，跨午夜的 `Hour` 可以超过 23。

扩展历史分笔的 `Trade.Date` 保留请求日期，`Trade.Time` 按市场声明换算为当地时分秒。实时分笔缺少日期，保留源时分。分钟编号应在 0–1439，越界时整次查询返回错误。分笔秒数按 `Trade.Nature` 解码，除 `TradeFutures` 外均补 `00`。读取原始成交标记请用 `Extended.Nature`。

处理美股实时分笔时，由调用方确认纽约交易日。已知交易日后，可用 `rules.TradeTime(day, hour, minute, second)` 换算源时分秒。历史分笔已经换算为当地时间。

## 批量报价内外盘与买卖盘修正

`GetQuoteList` 和 `protocol.MEx.DecodeQuoteList` 修正了港股股票及香港基金的 `Inner`、`Outer` 读取位置。旧缓存中的这两个字段需从原始报文重新解码，无法用倍率修复。`ZongLiang` 和 `Amount` 数值不变。

期货合约的旧版 `Ask[0]`、`AskVol[0]` 实际读到买一价量，卖一价量被遗漏。升级后从 `Bid[0]`、`BidVol[0]` 读取买一，从 `Ask[0]`、`AskVol[0]` 读取卖一。旧缓存需要从原始报文重新解码才能恢复卖一。

市场 47 的现货指数改用 `cff/index` 品类。原先显式指定 `cff/future.IF300` 的调用请改为 `cff.IF300` 或 `cff/index.IF300`。存储市场键和代码不变。对这类指数，`GetQuote` 和 `GetQuoteList` 的成交量及内外盘量从手换算为股，盘口价量清零，成交额不变。请刷新旧报价缓存，并移除调用方对这些数量的额外乘 100 操作。合约仍按张计。

## 盘后成交额统一为元

从 v2.2.0 升级时，`GetTdxStat2()` 和 `protocol.ParseTdxStat2()` 返回的 `Amount`、`AmountPrev` 从万元改为元。请移除调用方的额外乘 10,000 操作。旧缓存中按万元保存的金额只需转换一次。`Fields[3]` 和 `Fields[5]` 仍为万元原文。

## 成交量统一为最小单位

### 从 v2.1.0 升级

- `KlineResp.Klines()`、`extend/local` 和同花顺日线统一使用股、份或张。删除写入前的 `FromShares` 和读取后的 `ToShares`。旧缓存如果来自这些接口且保存的是整数手，请按原单位转换一次或从原始数据重建。已有 `List.Volume` 无需转换。
- `Standard`、`Extended` 和 `StandardResponse()` 的成交量、盘口量、集合竞价匹配量与未匹配量均按市场规则解码为 `int64` 股、份或张。分时读 `PriceNumber.Number`，分笔读 `Trade.Volume`，扩展 K 线读 `ExKline.Trade`。不再对解码结果乘倍率。
- `protocol.Trade.Amount()` 改为 `protocol.Trade.Amount` 字段（`float64`）。标准指数分笔的百元金额转为元，成交量为 0。标准分笔未提供金额且量价齐全时，按价格乘数量估算。金额缺失时，`protocol.Trade.Amount` 为 0，统一结果的 `tdx.Trade.Amount` 为 nil。自行构造分笔时须填写量和额，旧分笔缓存应重新解码或重建。
- `AvgVolume()`、`SideVolumes()` 直接使用最小单位，`AvgAmount()` 返回每单成交额。`Trades.Kline(t, last)` 和 `Trades.Klines(date)` 累加解码后的量和额，调用参数不变。
- 直接解码非空标准分笔时，提供正确的 `TradeCache.Code` 或用 `DecodeTradePage` 传入品种规则。标准分时通过 `MinuteCache.Rule` 传入 `rules.TimeShare`，集合竞价可传 `rules.Trade`，两者省略规则时按股票解码。直接解码扩展行情时，缺少品种规则的数量字段保留报文值，不能假定为股、份或张。已注册品种按市场规则换算。将解码方法作为函数值使用时，需同步更新可变参数签名。
- `CheckedMinutes` 的参数不变。返回的 `Volume` 已与日线业务量同单位，移除后续的 `rules.Minute.ToStorageVolume` 调用。成交额直接使用 `Amount`。
- 现有通达信文件格式不变。股票按股存储，指数与板块按手存储。指数写入时，股数不能被 100 整除会返回错误。

### 统一行情与原始协议

`Quote`、`KlineResp`、`MinuteResp`、`TradeResp` 移除 `VolumeUnit`，`VolumeUnknown` 和 `protocol.VolumeUnit` 枚举也移除。分页、区间查询和停止回调使用一致的数量单位。标准 K 线的 `WireVolume()` 只用于核对报文。

`protocol.KlineInfo.VolumeUnit` 改为换算倍率 `VolumeScale`。报价、分时和分笔分别使用 `InstrumentRules` 的 `Quote`、`TimeShare`、`Trade` 规则。标准指数分时数量槽按万元转为元，读 `Amount`。协议分时的 `Number` 和统一分时的 `Volume` 均为 0。

沪深北未匹配品种规则的代码不再默认将成交量乘 100。解析和代码名录保持不变，缺少成交量倍率的报价、K 线、分时及分笔查询会返回错误。批量报价只要包含一项此类代码，整批失败。调用方按所需接口检查 `Fields.Volume` 和 `VolumeScale`，避免仅凭 `SecurityOther` 排除已声明倍率的市场。升级不会改写已存数据，旧记录的实际单位需按品种和接口核实。

市场键类型改为 `protocol.MarketID`。`MarketID.Info()` 读取市场资料及其全部协议路由。单个编号的协议及代码表配置从 `Exchange.Route()` 读取。量价规则从 `Instrument.Rules()` 读取，按周期和报文布局调用 `rules.Kline(category, mode)`。香港主板、香港基金、港股指数共用 `hk` 市场定义，协议市场编号分别为 31、49、27。

内置和应用市场通过同一注册表接入，见[自定义市场定义变更](#自定义市场定义变更)。协议类型由路由声明，`Instrument.Rules()` 会填入该协议。

市场中间件统一通过 `MarketID.Use` 注册。以下旧入口已删除。

| 旧调用 | 新调用 |
| --- | --- |
| `id.UseMinute`、`id.SetMinuteMiddlewares`、`id.ResetMinuteMiddlewares` | 移除分钟注册和重置调用，按需[拆分竞价](unified-client.md#竞价拆分)或[合成分钟](unified-client.md#标准分笔时间与分钟合成) |
| `protocol.LoadInstrumentMarkets(dir)` | `protocol.MarketHK.Use(protocol.FileStore(dir))` |
| `protocol.ImportInstruments(items)` | `protocol.MarketHK.Use(protocol.WithInstruments(items))` |

[`MarketID.Use`](unified-client.md#市场中间件) 改为单参数 `Use(step protocol.MarketMiddleware) error`。原有单参数调用不变。删除空调用 `id.Use()`，如需检查市场键是否存在，使用 `id.Exchange()` 的第二个返回值。多个参数或切片展开调用改为逐个注册并分别检查错误。先加载存储，再按需导入名录。SDK 不再遍历所有注册市场调用 `Import`，自定义市场的导入逻辑由应用自行调用。

SDK 已移除港股内置代码表。`hk` 数字简写的 `ParseInstrument` 和 `DecodeCode` 在缺少协议编号时返回需要品种快照的错误。在线确认和名录导入的归属由港股股票和基金共享，`protocol.ResolveInstrument(code, nil)` 可直接复用。没有归属时，离线调用可传入品种快照或使用 `hk/stock.00700`、`hk/fund.02800`。默认仅使用内存。

启动时注册[文件存储](unified-client.md#港股归属表)可读取 `hk.json`。只有新文件不存在时才合并旧的 `hk-probes.json` 和 `hk-instruments.json`，同一代码以旧导入文件为准。首次成功保存后只读取和更新 `hk.json`。旧文件保留原样，旧版本无法自动读取新文件中的后续更新。

`InstrumentRules` 补充显式行情支持声明。查询报价、分时和分笔前读取各自的 `Supported`，查询 K 线使用 `rules.Kline(category, mode).Supported`。自定义市场填写 `KlinePeriods`、`RangePeriods` 和各类行情的 `Fields`，并为可用数量及价格字段配置换算参数。价格、成交量和成交额分别通过 `Fields.Price`、`Fields.Volume`、`Fields.Amount` 声明。需要从记录序号推导分钟钟面的布局还须在路由声明 `Session`，沪深北共用 `DomesticSession`；未声明时段的市场会报错，普通分钟查询不受影响。港股指数和国际指数的历史分笔会在读取日期范围和日线之前报不支持错误。


扩展一分钟的 `rules.Kline(category, protocol.KlineRange).Category` 现在返回区间报文实际使用的 7。扩展一分钟分页的报文编号仍为 8，两种查询都返回业务周期 7。自定义扩展市场用 `RangePeriods = 1 << protocol.TypeKlineMinute` 声明区间能力，原有的一分钟别名 8 也可识别，零值仍表示禁用。

分钟中间件已移除。自定义市场删除 `InstrumentRules.MinuteMiddlewares` 和 `MinuteRevision` 的使用，调用方移除 `MarketID.MinuteIdentity()`。原先通过 `instrument.Auction()` 或 `rules.Auction(exchange)` 读取启用状态的代码，改用 `rules.SupportsAuction(route.Session)` 判断能力，由调用方决定是否拆分。

沪深北分别使用 `protocol.MarketSH`、`MarketSZ`、`MarketBJ`。A 股、B 股、指数、基金、转债和板块指数由 `Instrument.Kind()` 区分。K 线周期和倍率通过 `Instrument.Rules()` 获取。期货市场键使用各自交易所简称。

`KlineInfo.ToStorageVolume` 现在返回 `(int64, error)`，调用方须处理零/负倍率、负数量和溢出错误，不再对零值配置偷偷采用 ×100。期货、美股的统一成交量分别为张数和股数。香港主板及香港基金分钟 K 线采用 ×100。标准分钟 K 线不再先除 100 再乘倍率，原量槽与倍率一次组合且保留余数（量槽 150 的股票分钟仍为 150 股，旧实现会截断为 100）；受影响的历史数据应按新口径重新拉取或核对。

沪市板块指数日线实际请求类型从 9 改为 4，业务周期仍为 9，`Standard.Volume` 返回股数。统一结果 `List` 中的日线 `Volume` 从低精度手数改为股数，调用方应移除额外的手转股换算。日内 K 线的 `Volume=0` 表示成交量不可用，原量槽不能作为股数。需要统一历史口径时，按受影响日期重新查询板块日线和分钟线。旧日线乘 100 无法找回不足百手的尾数。

沪市板块指数（`sh/block`）的实时和历史分时、分笔均从 `Amount` 读取成交额（元），`Volume=0` 表示缺少成交量。旧版把金额字段当作股数，按点位乘数量估算的金额也不可靠。已缓存的板块分时、分笔及由其合成的分钟线应从原始报文重新解码或重新查询。此次修正不影响原生 K 线和报价。

`extend/local` 读写中证指数（`csi`）的 `.day`、`.lc1`、`.lc5` 时，接口使用股数，文件保留整数手。将统一行情 `List` 中的 14,000,000 股直接传给 `Write*`，文件中写入 140,000 手。中证走扩展行情，不能使用仅支持标准行情的 `KlineResp.Klines()`。旧版（含 `v2.0.4-beta.2`）误按股票写入股数，大额成交量还可能超出文件上限。文件没有单位标记，请从可信数据重新生成受影响的中证文件，避免直接混读新旧文件。

沪深可转债日线实际请求类型从 9 改为 4，业务周期仍为 9。`Standard.Volume` 与 `StandardResponse()` 中的成交量均为张数，精度为 10 张。统一结果 `List` 仍使用张数，调用方不要再次乘倍率。直接解码存档报文时，按实际类型调用 `StandardKlineBusinessVolume`，旧类型 9 仍按千张换算。旧库的成交量已经是张数，缺失的余量只能通过重新拉取对应日期恢复。

可转债的日线、分钟线和报价/分时/分笔按 ×10 归一为张，周月季年线仍按 ×1000 换算。分时和分笔分别按各自编码校准价格。港股指数 K 线返回指数点位和 `Volume=0`，报文金额 ×1,000,000 转为原币种 `Amount`。港股指数报价、分时和分笔的成交数量接口返回错误。香港主板个股日线和分钟线只有百股精度。完整边界见 [数据契约](unified-client.md#数据契约)。以下历史迁移条目的量单位说明以本节为准。

美股日线从周期 9 改为 4：相同 AAPL 日期，旧周期单根返回 1,172,584，多根末条返回 395,396；周期 4 单根、多根均为 39,539,690 股，与独立报价一致。此类旧数据不能整体乘倍数修正，应保留旧库后重新拉取或逐条核对。

行情参数和倍率通过 `Instrument.Rules()` 获取。可转债周月季年线的报文数量按千张解码，日线和日内按十张解码。标准指数日、周、月、季、年线返回股数，日内 K 线、分时和分笔缺少可用的成交量，返回 `Volume=0`，成交额读 `Amount`。香港主板及香港基金日线和分钟线的数量乘 100，周、月、季、年线乘 10,000。香港创业板和美股日线及分钟线的数量为股，周、月、季、年线乘 100。成交额按原币种返回。报价及已确认数量口径的分时、分笔使用各自规则的 `VolumeScale`。港股指数 K 线统一量为 0，金额倍率为 1,000,000。

港股主板日线实际周期为 4。旧周期 9 的首条量异常无法直接按比例恢复，需按受影响日期重新查询。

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
- 工厂、池和回调的类型须一致。`Pool[*tdx.StConn]` 和 `Pool[tdx.Client]` 的回调签名都与 `ClientPool[tdx.StClient]` 不同，不能直接传入。按上例在工厂声明接口返回值即可。
- 需要统一路由的独立池可用 `tdx.NewPool(func() (tdx.Client, error) { return tdx.NewClient(), nil }, 2)`。需要直接发协议帧时，工厂返回具体连接指针。
- `tdx.WithContext(ctx, c)` 保持参数的静态类型。`*MarketClient`、`*StConn`、`*ExConn` 自身的 `WithContext` 方法现在分别返回对应指针。依赖原方法签名的接口或方法值须同步调整。
- 自定义客户端的 `WithContext(context.Context) T` 要与传给泛型函数或池的 `T` 完全一致。旧实现返回 `tdx.Client` 时，直接调用可写成 `tdx.WithContext[tdx.Client](ctx, custom)`。签名不匹配时返回原对象，单次查询依赖其自身超时。自定义池在 `DoContext` 内负责绑定一次，借用方不再重复绑定。

`Client.Close()` 保持关闭已有及晚到连接、停止重连的语义，可重复调用；传输层不再提供 `CloseAll` 兼容入口。财务、F10、集合竞价、除权、板块、报表和标准分类代码列表由 `StConn` 实现。对 `ExConn` 调用这些方法，或对 `StConn` 调用 `GetInstruments`、`GetQuoteList`，均无法编译。门面自动取得标准连接，标准接口的返回类型和单位保持不变。

财务和 F10 的 Go 调用将原 `(exchange, code)` 合并为证券代码字符串，例如 `GetFinanceInfo("sh.600000")` 和 `GetF10Category("sh.600000")`。原 `GetCompanyCategory` 改名为 `GetF10Category`，返回的目录项类型由 `protocol.CompanyCategory` 改为 `protocol.F10Entry`。自行实现客户端时需同步更新方法签名。

自行实现 `Client` 或 `StClient` 的类型（包括测试替身）还需实现 `GetF10(code string, categories ...protocol.F10CategoryName) (*protocol.F10, error)`。使用 SDK 自带客户端可直接[查询结构化 F10 资料](queries.md#结构化-f10)。传入动态分类名时，用 `protocol.F10CategoryName(name)` 转换字符串变量。批量传参时使用 `[]protocol.F10CategoryName`。

已移除 `GetCompanyContent` 原文接口。原先按文件名、偏移和长度读取正文的代码，改为按分类调用 `GetF10`。例如 `c.GetF10(code, protocol.F10CategoryFinance)` 会自动续读，查询成功后从 `f.Finance` 取值。

协议层的目录和详情模型分别从 `MCompanyCat`、`MCompanyContent` 改名为 `MF10Category`、`MF10`，指令常量从 `TypeCompanyCat`、`TypeCompanyContent` 改名为 `TypeF10Category`、`TypeF10`，指令编号不变。

`protocol.MF10.Decode(data, cache)` 现在返回 `(*protocol.F10, error)`，当前分类尚未收齐时返回 `nil, nil`。

直接调用 `StConn.SendFrame` 时，连接会自动执行解码。`SendFrame` 的第一个返回值是 `any`，即使其中的 `*protocol.F10` 指针为 `nil`，接口本身也不为 `nil`。请先检查错误，再通过类型断言取出指针，判断是否需要续读。

```go
func readF10Category(c *tdx.StConn, cache *protocol.F10Cache) (*protocol.F10, error) {
	for {
		frame, err := cache.Frame()
		if err != nil {
			return nil, err
		}
		result, err := c.SendFrame(frame, cache)
		if err != nil {
			return nil, err
		}
		if f := result.(*protocol.F10); f != nil {
			return f, nil
		}
	}
}
```

每次查询用 `cache := &protocol.F10Cache{Instrument: i, Category: cat}` 记录证券和目录项。续读时复用同一缓存。收齐后可更换 `cache.Category` 读取同一证券的下一分类，结果会累积在同一对象中。查询失败后丢弃该缓存。

已移除 `GetGbbqAll()` 和公开常量 `tdx.DefaultRetry`。原先按股票代码读取 `all[code]` 的调用方，改为逐只调用 `resp, err := c.GetGbbq(code)`，成功后读取 `resp.List`。需要沪深北全部股票时先调用 `c.GetStockCodeAll()`。旧方法对每只股票最多尝试三次，任一只最终失败就丢弃整批结果。现在由调用方决定重试次数和失败处理方式，可逐只保存成功结果。

已有的 `Frame` 调用无需修改。持有已校验的标准证券时，可直接使用 `protocol.MCallAuction.FrameInstrument(i)`、`protocol.MGbbq.FrameInstrument(i)` 或 `protocol.MHistoryMinute.FrameInstrument(date, i)`，均返回 `*protocol.Frame`。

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
`GetQuoteList` 仍只支持扩展市场；记录的 `Extended` 原始协议类型保留 `Ex*` 名称，以区分不同的协议结构。

`tdx.NewClient()` 返回业务接口 `tdx.Client`，默认跨市场实现为 `*tdx.MarketClient`，按代码自动选择标准/扩展连接，并通过统一的 `GetQuote/GetKline*/GetMinute/GetTrade/GetCode/GetCodeAll/GetCount/GetMarkets` 返回统一结果。构造不联网，错误由首次查询返回。`Dial*` 和连接池仍可使用；单协议连接的基础行情与代码查询已变更返回类型，须按下表迁移；新结果不是旧 `protocol.Klines`，不能直接用于原指标和复权 API。字段、单位及支持边界见 [统一 Client](unified-client.md)。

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
| `ExBarsRange(market, code, date, date2)` | `GetKlineRange("hk.00700", "20261009", "20261009")`，一分钟区间，原扩展字段在 `Extended` |
| `GetIndex/GetIndexUntil/GetIndexAll` 及指数周期便捷方法 | 对应 `GetKline/GetKlineUntil/GetKlineAll/GetKlineDay…`，自动选择指数解码；`GetIndexCodeAll` 是代码列表入口，仍保留 |
| `ExMarkets()` | `GetMarkets()`，返回 `[]Exchange`，原分类字段在 `Extended.Category` |
| `ExCount()` | `GetCount(exchange)`，返回指定市场的 `int` 数量，语义不再是全局总数 |
| `ExInstruments(start, count)` | `GetCode(exchange, start, count)`，按市场内偏移分页，返回 `*CodeResp` |

原标准 `Client.GetQuote/GetKline/GetMinute/GetHistoryMinute/GetTrade/GetHistoryTrade` 的返回类型也分别改为 `[]Quote`、`*KlineResp`、`*MinuteResp`、`*TradeResp`，与 `MarketClient` 相同。日期统一使用有效 `YYYYMMDD` 字符串；代码包含市场前缀，可用 `protocol.Instrument{Exchange: ex, Code: code}.String()` 构造。

统一价格为原币种/报价单位浮点值，支持的扩展分笔价格按市场规则填充。需要协议特有字段时，从记录的 `Standard/Extended` 获取解码结构。例如旧 `quote.Kline.Close.Float64()` 改为统一 `quote.Price`，期货持仓从 `quote.Extended.ChiCang` 读取。由股票分笔生成指标时可将 `Trade.Standard` 收集为 `protocol.Trades`。标准指数的分笔金额和数量请直接读取统一结果。

`DialDefault/DialExDefault` 仍只连接对应服务，通用 `Get*` 查询其他协议品种会报错；跨市场使用 `NewClient()`。`Client` 与 `MarketClient` 的全部 K线周期、`All/Until` 便捷方法均返回 `KlineResp`；`Until` 的回调参数改为 `Kline`。独立指数 K线查询和 `ExBarsRange` 均已移除，无兼容别名。统一代码路由仍只覆盖已接入的市场；此前直接用任意市场编号调用六组 `Ex*` 的代码，在未接入市场上需使用已有 `SendFrame` 与 `protocol.MEx.Frame*`，不能仅把市场编号替换成未知前缀。

实时分笔保留单页 `GetTrade` 和自动分页 `GetTradeAll`，历史分笔保留单页 `GetHistoryTrade` 和整日自动分页 `GetHistoryTradeDay`。四个方法均支持标准和扩展行情，返回 `*TradeResp`。`Count` 为 `int`，原先使用 `uint16` 的调用方需要显式转换。自动分页保持较早页在前，标准行情保留跨页昨收。偏移超过 65535 或任一页失败时不返回部分结果。

**跨日查询迁移**　删除 `GetHistoryTradeBefore`、`GetHistoryTradeFull` 和 `TradingCalendar`。调用方按对应市场的时区和交易日历确定起止日期及截止日是否包含在内。SDK 不再从最早可用月线推算起点，也不再对失败日期固定尝试三次。下面的调用方示例按顺序处理每个交易日，遇错即停，已处理的日期由业务层记录。

```go
func readTradeDays(c tdx.CommonClient, code string, dates []string, handle func(*tdx.TradeResp) error) error {
    for _, date := range dates {
        day, err := c.GetHistoryTradeDay(date, code)
        if err != nil {
            return err
        }
        if err := handle(day); err != nil {
            return err
        }
    }
    return nil
}
```

历史响应和每条 `Trade.Date` 都保留请求交易日（`YYYYMMDD`）。历史查询先检查同代码、同交易日的日线，缺少对应日线时返回空分笔，检查失败时返回错误。整日分页只检查一次。逐日调用无法共用原跨日查询的日线日期集合，可能增加日线分页请求。实时分笔不受影响。详见[统一 Client](unified-client.md)。

复权和协议数据处理可使用 `resp.StandardResponse()` 获取原 `protocol.KlineResp/MinuteResp/TradeResp`。它只提取保留的标准解码结构，价格和成交额已为浮点元值，不将扩展字段冒充标准数据；扩展结果和超过 uint16 数量上限的结果会报错。它与统一结果的成交量单位一致；VWAP 或本地文件写入器使用新增的 `KlineResp.Klines()`：

```go
r, err := c.GetKlineDayAll("sz.000001")
if err != nil { return err }
ks, err := r.Klines()
if err != nil { return err }
vwap := ks.VWAP()
_ = vwap
```

`Klines()` 返回记录副本，保留统一 `Kline.Volume` 的股数、份数或张数。

`GetKlineRange(code,startDate,endDate)` 固定查询一分钟线，日期使用 YYYYMMDD，包含两端日期。扩展保留原区间协议的固定请求周期 7（与普通扩展一分钟查询的周期映射不同），持仓和结算价分别在 `Extended.Position` 和 `Extended.Price`，金额未确认时保持未知，成交量转换为股/张，无法确认单位时报错；标准通过分页筛选日期区间，超出可读取分页范围时报错。未接入的协议市场仍须使用 `SendFrame`。

`GetKlineMinuteUntil(code, stop)` 与 `GetKlineUntil(protocol.TypeKlineMinute, code, stop)` 行为一致。命中 09:31 时保留原生首分钟，不加载分笔或插入 09:30。单页、全量和区间查询行为不变。

- 移除 `GetKlineMinute241Until` 和 `Use(protocol.SplitAuction)` 的调用。获取原生首分钟和同一证券当日分笔后，调用 [`tdx.SplitAuction`](unified-client.md#竞价拆分)。有有效竞价分笔就拆分，连续分笔不全或与原生分钟量价不一致时也会返回竞价。原先保存了零量占位的历史记录需重新拆分才会更新。
- 移除 `protocol.TradeFallback`。用 `resp.StandardDayTrades(date)` 核对交易日，再用 [`trades.CheckedMinutes(date, dailyVolume, rules)`](unified-client.md#标准分笔时间与分钟合成) 按日线业务量校验并合成。合成结果使用股、份或张，调用方负责合并缺失的分钟。
- `tdx.MinuteDay`、`protocol.MinuteMiddleware`、`protocol.MinuteFunc`、`protocol.MinuteContext`、`protocol.MinuteBar` 和 `protocol.MinuteTrade` 已移除。自定义处理直接按交易日操作 `tdx.Kline` 和 `tdx.Trade`，同一天的分笔可直接复用。

声明 `MinuteClockWrap` 的市场，日内 K 线在 `GetKlineAll`、`GetKlineUntil` 和 `GetKlineRange` 中保留同一源日期内的报文顺序。回调由新到旧检查，命中后保留该记录和后续记录。对应的分周期方法遵循相同规则。其他市场及日线以上周期按 `Time` 升序。同一时间有多个版本时，保留偏移较小的页内最后一根，`stop` 只检查这个版本。标准 `GetKlineRange` 在整页早于起始日时结束分页。扩展 `GetKlineRange` 按日期续查并按分钟去重，单日复核缺少已读分钟或请求失败时通过原有错误返回值报告。扩展区间的默认一分钟预算在连接就绪后开始，显式的请求上下文截止时间也约束统一客户端的首次建连。[统一行情客户端](unified-client.md#查询接口)

代码查询在 `Client` 与 `MarketClient` 上使用相同签名：`GetCount(exchange) (int, error)`、`GetCode(exchange, start uint32, count uint16) (*CodeResp, error)`、`GetCodeAll(exchange) (*CodeResp, error)`。原标准 `GetCode(exchange, start)` 需增加 `count`（旧分页大小为 1000）；`code.Code` 改为 `code.Instrument.Code`，小数位等特有元数据从 `code.Standard` 读取。分页 `count` 为 1..1000；扩展协议需扫描全局列表再按市场过滤，偏移按过滤后的列表计算。北交所数量和分页包含指数名录补充的记录。

`GetMarkets()` 在标准连接上返回内置沪深北，在扩展连接上返回服务器市场表；`NewClient().GetMarkets()` 合并两者，并在扩展发现失败时返回错误。服务器列出的市场不一定已接入统一行情查询。需要旧扩展全局总数或全局分页时，使用既有 `SendFrame(protocol.MEx.FrameCount())` / `SendFrame(protocol.MEx.FrameInstrument(start, count))`，不能用任意单市场查询替代。

扩展日线和一分钟参数按市场周期映射。特殊市场、周期能否取得数据仍以实际服务支持为准。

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
| `extend.GetBjCodes` / `lib/bse.GetCodes` | `Client.GetCodeAll(protocol.ExchangeBJ)` |

另外移除或统一以下入口：

| 已移除的入口 | v2 用法 |
|---|---|
| `protocol.TypeMinuteTrade` / `TypeHistoryMinuteTrade` | `TypeTrade` / `TypeHistoryTrade`，消息数值不变 |
| `protocol.Factor.QFQ` / `HFQ` | `QFQPrice(raw)` / `HFQPrice(raw)`，或使用 `Mul * raw + Add` |
| `PreKline.PreLast` / `Factor.PreLast` / `QFQFactor()` / `HFQFactor()` | `XRXDs.Pre(ks).Factors()` 获取仿射系数；单事件参考价用 `XRXD.Pre(raw)` |
| `extend.Kline` / `extend.Klines` | 指标使用 `protocol.Kline/Klines` |
| `extend.Klines.REF/HHV/LLV` | 调用方检查长度后按切片取值或遍历计算高低值 |
| `extend.Info` | 调用方按需要组合行情、股本和换手率数据 |

`protocol.Klines` 成为唯一指标实现。`VWAP()` 按成交额（元）之和除以成交量之和计算。标准行情直接使用 `KlineResp.Klines()` 的结果。标准指数日内成交量不可用，日线量额之比也不能表示指数点位。

ATR 使用最近 n 个真实波幅，RSI 使用最近 n 次涨跌，纯上涨窗口返回 100，平盘、周期无效或不足 n+1 根时返回 0。RSI/ATR 为已有的简单滚动窗口口径，不改为其他平滑算法。

第三方爬虫使用 `spider.Factor/Factors`，它们是数据源返回的比例模型，不等同于通达信仿射复权模型。

## 请求等待与超时

两种连接均在解码前校验响应命令。`GetGbbq` 拒绝与请求证券不符的响应和混入其他证券的明细。扩展报价、分时和 K 线遇到非有限浮点价格或成交额时返回错误，整数持仓仍按原始位读取。

`SendFrame` 先注册回调再发送，避免快速响应早于等待注册而被丢弃；回调注册与响应处理互斥，超时或写入失败会清理回调与请求缓存，迟到响应会被忽略。标准行情默认请求超时仍为 2 秒，扩展行情仍为 10 秒，覆盖排队、发送和等待响应全过程。发送中途超时或短写会关闭当次连接，避免残缺帧污染后续请求；仅排队或等待响应超时则保留连接。

标准与扩展行情的握手、心跳、业务请求和重连初始化共用写入门控，保护底层连接状态与写入统计；新连接先完整发送握手，再放行业务写入。具体连接的 `Write` 及其字符串等写入方式保持稳定入口。心跳绑定当次连接。`Close()` 取消连接生命周期、关闭传输并等待读取流程退出后释放底层资源，门面还会取消进行中的首次建连和重试。截断或非法的成交、分时、股本和 F10 响应直接返回解码错误；压缩帧最多读取声明解压长度加一字节，超长响应直接报错。

扩展行情响应的头部或声明的记录不足时返回 `io.ErrUnexpectedEOF`，不再返回部分记录或把损坏响应当成空结果；合法的零记录响应仍正常返回。

TCP 传输使用幂等关闭封装，避免重复关闭导致底层库跳过断开回调与缓存清理；`Origin()` 返回值仍支持 `net.Conn` 接口，调用方应依赖接口而非断言具体的 `*net.TCPConn` 类型。

真实只读验证按 `PROJECT_RULES.md` 第 8.5 节执行。标准与扩展行情测试共用每秒一次、最多 1000 次的写入限流，可用 `TDX_STD_LIVE=1 TDX_EXHQ_LIVE=1 go test -race . -run '^(TestStandardLive|TestExLive)$' -count=1 -v -timeout=150s` 启用；分别用 `TDX_STD_HOST` / `TDX_EX_HOST` 指定服务器 IP 或 `IP:端口`。标准测试只做一次受控重连，普通离线测试跳过真实访问。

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

设置请求超时统一使用 `Client.SetTimeout(duration)`；原先直接调用单连接 `Client.Wait.SetTimeout` 的代码需迁移到该方法。具体连接的 `Wait` 保留原类型，用于内部响应关联，直接修改它不会调整 `SendFrame` 的计时器。

`tdx.WithContext(ctx, client)` 建立共享连接的请求视图，`Pool.DoContext` 自动绑定。取消视图不结束原客户端重连生命周期，回调不得保留或关闭视图，也不得修改共享超时。首次连接总预算为 30 秒（含重试与握手），查询 context 可以设置更短期限，`SetTimeout` 只配置单次请求。

### 外部数据请求与本地文件

同花顺、新浪和股本文件下载的 HTTP 请求默认总超时 30 秒。非成功状态、畸形同花顺响应，以及新浪复权因子中的空记录、非法数字、NaN 或无限值均返回错误。

`local.WriteMinute1` 仅在当日包含 15:00 收盘记录时补尾盘占位，盘中或部分日的数据原样编码；已有占位不会重复补入。

## 成交行为

成交接口的参数、返回类型、分页顺序和请求协议保持一致。

标准行情的全部代码、成交、K 线分页使用整数累加偏移；偏移或累计数量超过 `uint16` 上限（65535）会报错，不会回绕或返回错误数量。此时调用方不应将结果视为完整历史。`GetBlockFileRaw` 按元信息校验文件长度，缺块返回 `io.ErrUnexpectedEOF`，过长分块也会报错。

成交查询使用 `GetTrade` / `GetTradeAll` 和 `GetHistoryTrade` / `GetHistoryTradeDay`，支持边界见 [统一 Client](unified-client.md)。

北交所以通达信 `zhb.zip` 中的 `tdxbjmore.cfg` 为主表。由于报表未完整收录指数，[北交所指数名录中间件](unified-client.md#北交所指数名录)默认补入北证50（`bj.899050`）和北证专精特新（`bj.899601`）。报表同码记录优先。`GetIndexCodeAll` 现在按沪、深、北顺序筛选，读取北交所报表失败时返回错误。已有快照需重新获取才会反映名录变化。

需要带 `bj` 前缀的代码时，对 `CodeResp.List` 中的记录调用 `item.Instrument.CodeKey()`。报表可能包含已分配但尚未上市的代码。示例见 [GetCodeAll](../examples/GetCodeAll/main.go)，使用 `-exchange 2 -all`。

## 财务字段迁移

`GetFinanceInfo` 返回的 `protocol.FinanceInfo` 移除下列旧字段。表中按同一报文位置列出新旧名称。部分旧名称误述了数据含义，依赖原含义的计算需要另找对应数据。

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

`CSRCIndustryCode` 保持 `float64`。当前股票报文的 `1966` 对应行业分类 `J66`，旧版会输出 `GuoJiaGu=19660000`。请移除依赖该字段计算国家持股数的逻辑。历史报文的字段含义和行业分类版本需单独核实，不能直接把旧值除以一万当作行业代码。

财务金额按千元转元，每股指标直接读取。股本仍按万股转股，股东户数直接读取。旧快照不会自动迁移。涉及单位或含义变化的字段请用原始报文重新解码，或重新查询最新快照。历史快照须保留原报告期，不能只改列名或用最新值回填。

批量查询时请排除可转债。可转债响应无法按 `FinanceInfo` 解释，`GetFinanceInfo` 和 `protocol.MFinance.Decode` 会返回错误。已保存的转债快照不能作为公司财报使用。

## 协议模型的 JSON 字段

协议模型直接使用 Go 字段名编码。F10 分类和扩展行情原始结构的 JSON 键改为首字母大写，包括统一结果的 `Extended` 字段。例如 `filename` 改为 `Filename`，`avgPrice` 改为 `AvgPrice`。

直接用 `encoding/json` 编码会保留标准报价的零值时间。标准分笔的原始 `Time` 使用 `HH:MM`。

## 源时间、交易日与真实时刻

标准报价的 `Standard.Kline.Time` 原来填入本机解码时刻，现在保留 `time.Time` 零值。Go 调用方可用 `Time.IsZero()` 判断时间缺失。`Standard.ServerTime` 仍为报文原值的十进制字符串。如需记录接收时间，请在调用方单独记录。旧报价中的本机时间不能作为行情更新时间。

`protocol.Kline.String()` 省略零值时间。带时间的历史 K 线保持原格式。

统一 API 的日／周／月／季／年 K 线 `Time` 只返回源日期 `YYYY-MM-DD`；日内 K 线保留 `YYYY-MM-DD HH:MM`。不再为日期标签添加 `15:00`。统一 `Kline` 已移除 `TradingDate`，时间只保留 `Time`。`KlineResp` / `MinuteResp` / `TradeResp` 已移除 `TimeZone`，不再附加来源时区或生成时间戳。

美股 1、5、15、30、60 分钟 K 线的 `Time` 保留交易日期，时分使用纽约当地时间。日线不受影响。应用若已自行转换美股时分，请移除二次转换。

`protocol.CallAuction.Time` 从 `time.Time` 改为 `string`。Go 调用方将 `item.Time.Format("15:04:05")` 改为直接读取 `item.Time`。字段格式为 `HH:MM:SS`，例如 `"09:15:02"`。旧快照中的日期由解码器补入，不能作为交易日使用。读取存量 JSON 时须区分两种格式。

`protocol.Trade.Time` 从 `time.Time` 改为 `string`。实时和历史分笔均直接读取 `item.Standard.Time`（`HH:MM`），移除原有的 `.Format("15:04")`。统一字段 `item.Time` 仍为 `HH:MM:SS`。历史日期使用 `item.Date`，旧实时分笔中的日期来自查询时钟，不能作为交易日。`protocol.TradeCache` 已移除 `Date`，历史请求仍须向 `MHistoryTrade.Frame` 传入日期。

原来的 `bars := trades.Klines()` 改为 `bars, err := trades.Klines(date)`。交易日必须为有效的 `YYYYMMDD`，同一次调用只传入该日的分笔。跨日结果需先按统一记录的 `Date` 分组，详见[标准分笔时间与分钟合成](unified-client.md#标准分笔时间与分钟合成)。

沪深 ETF/LOF 的实时和历史分时已修正 `Minute.Price` 放大 10 倍的问题。使用统一价格的调用方应移除自行除以 10 的处理。已保存的旧分时不会自动改写，核对时请区分统一价格与保留原解码值的 `Standard.Price`。分钟 K 线不受影响。

标准原始协议和本地文件中仍使用 `time.Time` 的字段保留固定东八区约定，协议日线 15:00、本地日线 00:00 为内部日期标签，不代表所有市场的成交或收盘时刻。交易日判断仍使用东八区，不依赖主机 `TZ`。

`Kline.Timestamp(loc)` 和 `protocol.ParseSourceTime` 已移除，调用方按市场规则解释源日期和时分。

### 重复逻辑收敛后的兼容边界

- `protocol.DecodeCode` 对已接入市场复用 `ParseInstrument`，已有代码规则的原始协议市场也接受不区分大小写的简称，简称和代码之间须加点。`uz`（70）、`ib`（90）仅提供市场枚举，可用 `ParseExchange` 解析。应用若已自定义使用这些简称或编号，注册时须按上述对应关系配对。
- 标准分笔的 `HH:MM` 不做时区转换。合成分钟线时，`Trades.Klines(date)` 依据显式交易日和固定东八区生成 K 线时间。本地日线保持 00:00，协议日线和同花顺日线保持 15:00，同花顺金额按交易日期关联。
- `Merge241` 单独保留 09:30 竞价，后续按连续交易分钟聚合，保留 11:30 和 13:01 的午休边界。
- `KlineResp.StandardResponse()` 和 `KlineResp.Klines()` 的成交量单位相同。计算指标或写入本地文件时可用后者取得副本。交易所参数支持混合大小写。
- `GetReportFile` 与 `GetBlockFileRaw` 共享单块校验，超长响应现在返回错误；前者仍按短块/空块结束，后者仍要求达到元数据声明的文件大小。
- `protocol.DecodeKline` 及 `lib/gbbq` 的 `GetStocks/Equity/Equities/Turnover` 旧派生模型已移除。离线文件保留原始 `GBBQ/GBBQs` 解密结果，文件单位未独立核实，不自动转换为网络股本模型。

## 字符转换与均单成交额名称修正

| 旧入口 | 当前入口 |
|---|---|
| `protocol.UTF8ToGBK` | `protocol.GBKToUTF8` |
| `(*protocol.Trade).AvgPrice()` | `(*protocol.Trade).AvgAmount()` |

旧入口已移除，调用方需同步更新名称。`GBKToUTF8` 保持原来的 GBK 解码为 UTF-8、去除 NUL 字节的行为；没有反转转换方向。`AvgAmount()` 使用成交额除以单数，单位为元。扩展分时记录的均价仍取自 `ExMinuteTick.AvgPrice`。


## 命名一致性整理

以下旧名称已移除，项目外的 Go 调用方、工厂签名和匿名嵌入字段需同步更新：

| 原入口 | 当前入口 |
|---|---|
| `tdx.IPool` | `tdx.ClientPool[T]`，具体实现为 `*tdx.Pool[T]` |
| `tdx.DialExHq` / `DialExHqDefault` / `DialExHqHosts` | `tdx.DialEx` / `DialExDefault` / `DialExHosts` |
| `extend.UrlSinaFactorHfq` / `UrlSinaFactorQfq` / `UrlTHSDayKline` | `extend.URLSinaFactorHFQ` / `URLSinaFactorQFQ` / `URLTHSDayKline` |
| `extend.Sina_QFQ` / `Sina_HFQ` / `THS_BFQ` / `THS_QFQ` / `THS_HFQ` | `extend.SinaQFQ` / `SinaHFQ` / `THSBFQ` / `THSQFQ` / `THSHFQ` |
| `protocol.Quote.ReversedBytes0..9` | `protocol.Quote.Reserved0..9` |
| `protocol.Trades.Volume2()` | `protocol.Trades.SideVolumes()`，返回主动卖出和主动买入的股数、份数或张数 |

协议原始字段的数值与单位不变。JSON 字段名与当前 Go 字段名 `Reserved0..9` 一致。

跨市场示例统一使用 [GetKline](../examples/GetKline/main.go) 的证券前缀参数，原 UnifiedClient 独立示例已删除；真实扩展测试名称改为 `TestExLive`，原 `TDX_EXHQ_LIVE` 环境开关保持不变。

## 扩展功能按职责拆包

以下入口从 `extend` 根包迁入 SDK 子包。原函数、类型和常量已从根包移除，不提供兼容转发；直接使用子包以缩小依赖范围。

| 旧入口 | 新入口（省略相同的函数或类型名） |
|---|---|
| `extend.ReadDay/ReadMinute1/ReadMinute5`、`WriteDay/WriteMinute1/WriteMinute5` | `extend/local` |
| `extend.GetSinaFactor*`、`GetTHSDayKline*`、`Factor/Factors` 及新浪/同花顺常量 | `extend/spider` |

`extend/local` 与 `extend/spider` 的导入前缀为 `github.com/injoyai/tdx/v2/`。反射或 `%T` 获得的定义包路径会变为新子包。本地文件的价格、量、时间及占位规则保持不变。第三方比例因子仍不等于 `protocol.Factor` 仿射模型。

`protocol/unit.go` 的实现按职责拆入 `encoding.go`、`code.go`、`format.go`、`math.go` 和 `time.go`，包名、公开名称和算法不变。工具基础设施仍位于 `lib`，私有辅助函数跟随所属功能包，不新增通用 `utils` 包。详见 [扩展功能说明](../extend/README.md)。

## 开发版本接口收敛

当前 v2 仍在开发，不保留旧接口兼容层：

- 香港主板、香港基金和港股指数的 `Exchange.String()` 均返回 `hk`，`Instrument.String()` 返回 `hk.00700`、`hk.02800`、`hk.HSI` 等点分隔代码。协议市场编号分别为 `31`、`49`、`27`。旧别名 `hi` 已删除。
- `MQuote.Decode` 和 `ParseBlockFile` 直接返回解码错误，不保留忽略错误的包装或 `Checked` 双入口。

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
- 统一业务接口的价格/金额单位保持不变。`Standard`、`StandardResponse()`、集合竞价及直接返回协议模型的 JSON 价格/金额由整数厘变为浮点元值；已有手写整数厘字面量及序列化快照须主动除以 1000 后迁移，不能按新单位直接读取旧 JSON。
- 扩展分笔 `ExTradeTick.Price` 保留原始 `uint32`。香港主板、香港创业板、香港基金、美股和国内期货合约的业务 `Trade.Price` 按市场配置除以 1,000。港股基金使用港股买卖标记，美股的未确认方向为 0。
- 指标不再截断为整数厘，可能与旧版结果有小幅差异。复权 `QFQPrice/HFQPrice` 仍按现有约定四舍五入到分；`XRXD.Pre` 返回未截断的浮点参考价。
- `.day/.lc1/.lc5` 的磁盘格式不变：日线价格在写入时四舍五入到整数分，分钟价格/金额保留文件原有的 `float32` 精度，读取时不再截断为厘。写入器拒绝 NaN、Inf 和超出格式范围的值；日线价格还必须处于无符号整数分范围。成交量单位和尾盘占位规则保持不变。
- `float64` 仍有二进制表示误差；计算结果比较应按来源精度和业务容差处理，不提供精确十进制结算保证。


### 指标与复权的数量边界

`KlineResp.Klines()` 直接转换统一记录，不再受旧 `protocol.KlineResp.Count uint16` 的 65535 条限制；仍校验标准来源、原始记录和非负成交量。`StandardResponse()` 的旧类型限制和标准行情 16 位偏移上限保留。扩展行情 K 线自动分页改用 32 位偏移，原有 `Client`、`KlineReader` 和 `MEx.FrameBars` 的签名不变。

`KlineResp.Klines()` 的结果可直接用于 `protocol.ApplyQFQ`、`protocol.ApplyHFQ`、`VWAP()` 和 `local.Write*`。复权保留输入量额。

`spider.GetTHSDayKline` 遇到非整数股数、负数或溢出时返回错误。Full 系列同样保留零股。使用组合查询时请自行核对市场和交易日，详见[第三方数据源](../extend/README.md#第三方数据源)。
