# MEMORY.md — 项目记忆文档

> 本文件按 AGENTS.md 第 6 节要求维护，供本仓库开发协作使用，记录长期约定、决策与踩坑。使用本库的用户及其 agent 应从 README.md、docs/unified-client.md 和 examples/README.md 入手；迁移旧代码另看 docs/v2-migration.md。当前源码与正式接口文档优先于历史记录。

## 行情校对前先查

先读[跨源校对记录](docs/market-data-audit.md)，按市场、品种、周期、交易日和来源时点查重。常规复查只报告新增问题、回归或改变原结论的新证据。已知差异保留证据和适用范围，不反复列为待修缺陷。需要重新验证时以当前代码、原始报文和同口径外源为准。

- 沪深北午休自动合页修正、沪深转债类型 4 日线、香港市场默认 16:30 更新已在本地验证。注意区分原始单页、历史存量、显式调度和应用实际调用时间。
- 中证与沪深路由差异、港股快照时差、美股分钟量额与价格范围不一致已有专项记录。跨源或跨周期不等本身不足以认定 SDK 错误，避免套统一倍率或用价格反推金额。

## 项目概况

- 通达信(tdx)协议 Go 实现：标准行情(7709端口) + 盘后数据(report file) + 扩展行情(exhq)。
- 支持沪深北交易所、K线/分时/成交、板块、财务、复权、行业归属、报表配置等。
- **输出数据约定**：所有生成/落盘的数据文件统一写入 `./output/`（已入 `.gitignore`），按场景建子目录；禁止散落写入项目根目录/`examples/` 内或其他任意路径（见 PROJECT_RULES.md 第 8.2 节）。

## 技术栈

- Go 1.25+，类型转换使用 `github.com/injoyai/conv`，日志使用标准库 `log/slog`；ios 的 logs 仅为间接依赖，SDK 不改全局日志配置。
- 参考开源：gotdx / mootdx / pytdx / tdx2db / nieqx-tdx。

## 架构

- `protocol/`：协议帧编解码与数据结构（`model_*.go`、`unit.go`、`frame.go`、`types.go`）。
- `conn.go`：内部传输；`conn_st.go` / `conn_ex.go`：协议业务连接；`query.go` / `conn_query.go`：共享业务算法及校验。
- `extend/`：离线数据读取(`local/`)、行情拉取、爬虫、HTTP server；指标统一由 `protocol.Klines` 提供。
- `lib/`：gbbq、update、zip 工具；SQLite/XORM 集中在 `extend/storage/sqlite`。
- `examples/`：每个典型示例直接放在 `examples/<示例名>/` 下，入口见 `examples/README.md`。

## 关键约定与决策记录

1. **北交所市场编码**：`ExchangeBJ=2`（SZ=0/SH=1/BJ=2，通达信官方文档 + gotdx 交叉验证）。
2. **量化枚举齐全**：`protocol/types.go` 已按通达信量化官方 Dict(https://help.tdx.com.cn/quant/docs/markdown/Dict.html) 补全市场类型(ExchangeNQ=44新三板/SHO=8/SZO=9/HK=31/US=74等)、OrderType、PriceType、Status、DividendType、Period 枚举。Exchange 类型是 uint8，注意 `ExchangeINE` 与 `ExchangeSHF` 同为 30。
3. **标准行情协议不支持 BJ 代码列表请求**：原始标准协议 `MCount/MCode(market=2)` 超时；统一 `GetCount/GetCode(ExchangeBJ)` 使用下述报表来源；但行情/K线正常。
4. **北交所代码获取**：`GetCodeAll(ExchangeBJ)` 走 `GetZHBFiles()` → `tdxbjmore.cfg`（含名称，可能含已分配未上市代码）；不再使用北交所官网爬虫。代码数量随报表更新，不作为固定契约。
5. **tdxstat.cfg**：全市场逐股统计，35字段，无名称字段。名称需另从 `tdxbjmore.cfg`/板块文件等获取。
6. **退市股票历史样本（2026-08）**：原代码在线数据可能已清退，不能假定线上服务器保留退市股历史，也不能由以下样本推断所有退市品种。部分退市品种使用新三板代码(400/420，市场44)。当时实测：标准行情7709 `GetKlineDay("600001"/"sh600001")` 返回0条、`GetQuote(sh600001)` 全零；扩展行情7727 当时的旧接口 `ExQuote/ExBars` 在 market 0/1/2/44 × (原代码/`T600001`) 全部返回全零（对照组 `sz000609` 正常）。这些是历史观测；当前公开业务接口统一为 `Get*`，原始任意市场请求使用 `SendFrame` 与 `protocol.MEx.Frame*`。客户端能显示退市股(如 `T600001`)是通过【功能→定制品种→退市品种管理】绑定"自设市场+原代码"后，其历史日线缓存于本地 `<安装目录>/T0002/ds_cache/`，文件命名 `<市场标识>#<代码>.~~~day`(实测 `100#T600001.~~~day`/`100#T600003.~~~day`，`100#` 为缓存命名空间/市场标识，`~~~day` 为日线缓存后缀)，非实时行情服务器提供、也不在 `vipdoc/lday` 下。**缓存格式与标准 `.day` 不同**：头部14字节(`[0:10]`保留 + `[10:14]` uint32 记录数)，之后每条32字节——`[0:4]`uint32日期YYYYMMDD、`[4:20]`4×float32开/高/低/收(**元**)、`[20:24]`float32成交额(元)、`[24:28]`uint32成交量(股)、`[28:32]`保留。
7. **板块指数(880xxx/881xxx)编码约定**：`protocol.IsIndex/AddPrefix` 已识别板块指数——880xxx(概念/风格/地区)、881xxx(行业)归属上海交易所(ExchangeSH)，`AddPrefix("880741")`→`sh880741`，`IsIndex("sh880741")`=true。板块指数日K线用自动识别指数的 `GetKlineDay`(指数解析, 量×100/涨跌家数)、实时行情用 `GetQuote` 均可直接获取；`GetQuote` 对指数类(含板块指数)跳过元数据价格修正，标准报价不依赖全局 `DefaultCodes` 初始化。板块指数不在 `GetCodeAll`/`DefaultCodes` 股票代码列表内。板块成分查询使用 `GetBlockData` / `GetSpBlock`。
8. **可转债(标准行情7709)**：`protocol.AddPrefix` 已识别可转债前缀——沪市(110/111/113/118)→`sh`、深市(123/125/126/127/128)→`sz`。沪深可转债日线走类型 4（每手 10 张），旧类型 9 报文与周月季年线按千张换算。统一 `List` 保留张数，不能整除 100 时 `Klines()` 拒绝转换。日K线 `GetKlineDay`/分钟线直接可用，统一返回浮点价格，标准模型价格现也为浮点元值，整数厘只存在于线上编码中。实时行情 `GetQuote` 由当前 `StConn` 使用同一连接读取所属交易所代码表，并在该连接内缓存精度元数据，不依赖 `DefaultCodes`、数据库或额外连接。价格按代码的 `Decimal` 校准（`Decimal=4` 时原始价格÷100）；缺少元数据返回错误，不猜测精度。
9. **期货（扩展行情 7727）** 使用 `NewClient()` 或 `DialExDefault()`，合约如 `cff.IF2612`、`shf.RB2701`，不能假定连续或主力代码可用。批量行情按市场路由的 `QuoteListCategory` 请求，协议市场编号为中金所 47、上期所及能源中心 30、郑商所 28、大商所 29、广期所 66。日线请求映射为类型 4。成交量读 `Extended.Trade`，持仓读 `Extended.Position`，已结算日线的结算价对照 `Extended.Price`。持仓与原始 `Extended.Amount` 共用字节，统一 K 线 `Amount=nil`，不可将持仓位模式解作成交额。原始扩展品种协议分页 start 为全局品种序号，统一 `GetCode(exchange,start,count)` 按市场过滤后分页，不能互换偏移语义。
10. **`DecodeCode` 通用代码解析**：已泛化支持多市场——A股(6位数字自动补前缀, 行为不变)、港股(5位纯数字如 `00700`/`hk00700`)、美股(纯字母如 `AAPL`/`usBRK.B`, 最长前缀匹配避免 `SHOP` 被误拆为 `sh`+`OP`)、期货(需显式前缀如 `cffIF2609`/`dceA2609`, 裸合约如 `IF2609` 因无法确定交易所而报错提示用前缀)。另支持带点后缀格式 `000001.SZ`/`600000.SH`/`00700.HK`/`AAPL.US`/`IF2609.CFF`(后缀=交易所缩写, 大小写均可; 美股点代码 `BRK.B` 因后缀 B 非交易所而按美股代码解析)。前缀支持小写缩写/大写/中文名(如 `上海600000`)。注意: 标准行情7709的 Frame(model_quote/model_kline 等)只接受 A股 6 位定长代码；统一业务入口使用 `protocol.ParseInstrument` 解析与路由，港股/美股/期货走扩展行情7727的同名 `Get*`，不使用标准行情帧。代码能解析不代表相应市场已接入行情路由。

- **v2 指标与复权契约**：指标统一由 `protocol.Klines` 实现；VWAP 输入量为手、金额为元，pull 存储与标准行情指数日线的股数须先换算。复权使用仿射 Mul/Add 和 QFQPrice/HFQPrice，不再提供旧纯比例入口；第三方爬虫的比例模型独立保留。
- **数据库支持边界**：行情通过 storage.BarStore 注入，默认后端由应用显式创建；SQLite 文件辅助能力归 storage/sqlite。元数据 Fetch 返回快照，应用自行决定持久化；不内置 MySQL，不自动迁移历史数据。行情数据与分钟覆盖状态必须原子提交，空增量不得删除已有数据。
- **缓存迁移边界**：SQLite 合并后端把元数据写入指定数据集的 metadata.db，旧独立元数据库不自动搬迁；旧 workday 表也不自动改写成带市场和来源覆盖信息的新结构。迁移前保留原库，显式同步或转换。
- **资源归属**：metadata.Codes/Gbbq/Workday 是内存查询对象，不联网、不调度、不需要 Close。pull.Service 不关闭注入的连接池和 Store；应用先取消并等待任务结束，再关闭 Service 和共享资源。sqlite.New 的连接由后端关闭，NewMetadata(db) 借用的引擎由调用方关闭。

- **请求等待依赖约束**：`base/maps/wait` 的等待注册与响应完成不能并发修改同一回调列表。内部 conn 在发送前完整注册异步回调，并由同一互斥锁保护注册/处理/清理；超时通过 `Client.SetTimeout` 配置，直接修改具体连接的 `Wait` 不调整请求计时器。

- **统一行情 API 与连接边界**：单页行情消费者可依赖 KlineReader。NewClient 按市场懒建标准／扩展连接，Dial* 返回 StConn，DialEx* 返回 ExConn；具体连接不暴露可修改的 ios 协议回调。单协议连接不额外建立另一种协议连接。统一结果保留 Standard/Extended 原始字段；未知单位不推测换算，发现市场不代表行情路由已支持。接口与迁移以 docs/unified-client.md 和 docs/v2-migration.md 为准。

- **市场差异集中在市场实现**：市场源码通过 `init` 内置注册，应用可在启动时调用 `protocol.Register`；`pull.Register` 只注册拉取任务。路由新增 `RouteInfo.Session`（`TradingSession`）声明从记录序号推导钟面的交易时段，沪深北共用 `DomesticSession`；历史分时解码按该声明推导时间，未声明时段报错。按市场查询分钟线与增量写入共用 `Instrument.Auction()` 的起点规则，分页停止条件仍检查拆分前的时间。`CodeSource` 之外由 `RouteInfo.Report` 选择报表成员与解析器，未知来源不回退普通分页；板块补录用目标路由生成代码。内置市场的 `MinuteMiddlewares` 默认为空。`MarketID.UseMinute` 追加，`SetMinuteMiddlewares` 替换或清空，`ResetMinuteMiddlewares` 撤销当前键配置。注册表进程内共享，按市场、品种顺序应用。pull 是否补线只看该证券生效的中间件列表中是否包含 `protocol.TradeFallback`。按先拆竞价再补线的顺序注册时两步共用当日分笔，重试重新获取。标准分钟量按原量槽与倍率一次组合换算并保留余数。

- **跨包验收夹具**：zzq（标准协议 200，六位数字）通过 `go test -overlay` 将 `tests/acceptance/_fixtures/zzq.go` 挂载为 `protocol/market/zzq.go`，pull 注册表按 `protocol.Markets()` 自动包含；香港基金倍率隔离用临时 overlay 只替换 `hk.go`。下划线目录与运行时 `t.Skip` 保证正常 `go test ./...` 不受影响。

- **连接生命周期依赖约束**：`ios` 的完整写入流程（包括写入统计）和重连初始化须共用门控；初始化在连接回调之前，故门控从 Dial 成功返回前开始，必须保持到握手完整发送后，不能在发布写入快照时提前释放。握手在已持有门控时直接写当次连接，不能再次经过普通加锁入口。对外使用稳定的 `MoreWriter` 入口，心跳只持有当次连接及其关闭信号。生命周期上下文须从首次拨号贯通到读取/重连，否则门面关闭时无法取消默认的首次重试。请求超时覆盖排队、发送、等待；发送被中断时关闭当次连接，防止半帧污染。底层关闭会立即归还读缓存，故协议分包使用每条连接独立的读取缓存；`Close` 取消生命周期并关闭传输，等待读取流程退出后释放底层资源，避免与读取初始化或重连状态重置竞争。

- **TCP 关闭依赖约束**：真实 TCP 重复 `Close` 返回错误，`ios` 遇到关闭错误会提前跳过断开回调和缓存清理；传输须用幂等关闭封装，`Origin()` 继续实现 `net.Conn`，但不保证具体类型为 `*net.TCPConn`。

## 本地数据文件解析（extend/local.go，参考 pytdx TdxDailyBarReader/TdxLCMinBarReader 官方协议）

- 目录结构：`vipdoc/<sh|sz|bj>/lday|minline|fzline`
- **`.day` 日线**：32字节/条
  - `00~03` uint32 日期(YYYYMMDD)
  - `04~19` 4×uint32 开/高/低/收(价格×100 整数)
  - `20~23` float32 成交额(元)，`24~27` uint32 成交量(股票为股、指数为手)，`28~31` 保留
- **`.lc1`(1分钟)/`fzline/*.lc5`(5分钟)**：32字节/条
  - `00~01` uint16 日期(year=num/2048+2004, month=(num%2048)/100, day=num%2048%100)
  - `02~03` uint16 当日分钟数(0点起)
  - `04~19` 4×float32 开/高/低/收(元)，`20~23` float32 额(元)，`24~27` uint32 量(股票为股、指数为手)，`28~31` 保留
- 本地文件读写约定：`protocol` 模型价格及成交额为 `float64` 元值；`ReadDay/ReadMinute1/ReadMinute5` 返回及 `WriteDay/WriteMinute1/WriteMinute5` 输入的 `protocol.Kline.Volume` 为协议百股单位（手）。统一业务结果的成交量及五档量使用最小单位（股票为股、期货为张），不再有单位字段；原始 `Standard/Extended/RangeExtended` 与 `StandardResponse()` 保留协议单位。交给 VWAP 或本地编码器前使用 `KlineResp.Klines()`，它将统一股数转为整数手并拒绝截断零股。期货与美股 pull 旧数据可能采用 ×100 默认倍率，新数据为张/股，不能直接混用，也不会自动修改旧库。
- **成交量单位差异（指数 vs 股票）**：`.day/.lc1/.lc5` 的 `24~27` 字段，**指数(如 sh000001/sz399001/bj899050)单位是"手"，原值即手**；**股票单位是"股"**，需 ÷100 转手。`ReadDay/ReadMinute1/ReadMinute5/WriteDay/WriteMinute1/WriteMinute5` 已按 `protocol.IsIndex(c)` 区分处理（指数不÷100；写入时股票×100转股、指数原样写手）。判断时用 decodeCode 已带前缀的 c 直接 `IsIndex(c)`，勿再拼前缀。
- API：`ReadDay(dir, code)`、`ReadMinute1(dir, code)`、`ReadMinute5(dir, code)`；code 需带交易所前缀(如 `sz000001`)，本地文件名为 `sz000001.day` 格式。
- **写入**：`WriteDay(code, ks) ([]byte, error)`、`WriteMinute1(code, ks)`、`WriteMinute5(code, ks)`（均 `([]byte, error)`），与读取格式对称，**只返回通达信格式字节流、不落盘**，由调用方自由决定如何写入/使用（如自行 `os.WriteFile` 到 `./output/lc1/vipdoc/...`）。code 需带交易所前缀用于判断指数/股票。均在 `extend/local.go`。

## 同步、调度与数据契约

- **分层边界**：pull 负责获取快照与同步行情；metadata 查询内存数据；storage 只定义 BarStore，SQLite 负责具体事务、表与路径。应用负责组件组装、定时执行、快照发布及关闭；不恢复 Manage，也不把应用专用数据库适配放入 SDK。
- **请求与生命周期分离**：tdx.WithContext 创建共享连接的独立请求视图，不能把请求 context 当作连接重连生命周期。Pool.DoContext 提供视图、归还原连接；借用方不得 Close。等待响应时取消清理请求并忽略迟到帧，发送中断可能留下半帧时必须关闭当次传输。自定义 Client 若不实现 WithContext，须有有限单次请求超时。
- **任务去重**：按市场和数据任务配置保存已处理的更新窗口边界；只有非空证券范围的任务全部成功才标记。窗口在本轮开始时选定，不能用结束时间认证跨界后才出现的窗口。自动证券池变化时应用更新 UniverseVersion 并重建 Service，以允许同一更新窗口补拉；仅改名称不需要更新版本。显式 Codes 自带范围身份。Update(true) 仍保留市场级去重，收盘前拉取不阻止当天收盘后更新。
- **自定义市场**：必须通过 Config.Schedules 或 Unit.Schedule() 明确当地更新时区、收盘边界和延迟；不能让未知市场隐式套用国内时间。调度时间不解释行情源时间。并发数、重试和进度展示不应改变数据任务身份。
- **错误与输出**：pull 默认不打印终端进度，应用通过 OnProgress 展示。回调串行且不能同步重入 Update；Completed 包括最终失败项。确定性错误不重试；自定义瞬时错误可实现 Temporary() bool。退避可取消，市场失败不得记为成功。
- **源时间与单位**：日线与分钟线保存来源日期／钟面字符串，不转换成未知时区的 Unix 时间，不推断夜盘交易日。价格、金额为浮点原币种值。未知金额保持 Amount=nil，真实零使用非 nil 的 0；不能把缺失金额当作真实零成交额。
- **删尾重插**：SaveDay/SaveMinute 在事务中删除 Time>=from 再插入；拉取必须包含边界记录以修复未完成 K 线。空结果跳过写入；内置适配器按实际返回最早时间覆盖，保留服务器滚动窗口之外的本地前缀。分笔补分钟须先合并已有记录，只补缺少源时间，原生结果可替换合成值。
- **历史分钟覆盖**：行情与覆盖状态原子提交；完成仅表示已处理服务器当前可提供的历史，不证明上市以来无缺失。空历史扫描有期限，不作永久完成；分笔兜底不能复用原生空扫描认证。
- **存储实现约束**：按 Code.Market/Code.Code 隔离；SQLite 引擎缓存以引用计数保护在用查询，空闲引擎按最近使用顺序淘汰。库不存在的 Last/Query 不建空库。批量插入须遵守占位符预算并保持整个事务原子性。
- **历史计算限制**：缺失历史股本应返回不可用，不能用当前股本回填历史。当前代码快照不能证明历史证券池完整，也不能消除幸存者偏差。详细数据与复权契约见 docs/data-architecture.md。

## 踩坑记录

- **分钟线午休边界**　标准 K 线报文带日期和时分。单页缺少 11:30 不能证明 13:00 错标，另一页可能存在真正的 11:30。解码时改写时间会导致合页按时间去重丢行。单页和停止回调保留报文时间。合页去重、裁剪后通过市场规则 `KlineTimeFix` 校正沪深北午休错标，须同日两侧记录恰好匹配周期，并同步更新 `Time` 和 `Standard.Time`。沪深北历史分时按序号推导钟面，分笔合成 `Trades.Klines(date)` 将 11:30 的成交归入 11:30、13:00 的成交归入 13:01，两者均独立于标准 K 线解码。
- **无日线仍返回分笔**：用户遇到过无日线但分笔接口非空且内容异常的情况；不能以分笔非空判断历史数据可用。历史分笔统一先查同代码、同交易日期的日线；缺少对应日线即跳过，检查失败必须报错，不能当作无数据。只查最近一根不足以判断历史日期，需分页定位请求日；整日分笔分页只检查一次。离线模拟确认旧路径缺少此检查；原异常证券/日期尚无真实样本核验。当天实时分笔不套用该历史检查，日线存在也不能证明分笔准确。
- **`.day` 价格是 uint32×(100)** 而非 float32——旧实现用 bytesToFloat 解析价格/成交量完全错误，日期解析也有误（现已修复）。
- **分钟线价格/成交额是 float32**，必须用 `math.Float32frombits` 转，直接 `Uint32` 得位模式会得到天文数字价格。
- **float32 精度限制**：分钟线价格以 float32(元) 存，读取直接转 float64、不再截断为厘（如 11.2 元读为 11.199999809265137）；与十进制原价比较须考虑来源精度。
- **`.lc1` 占位记录（与 `.lc5` 的差异，重要）**：真实 `.lc1` 样本的占位记录在 14:59，偶见 14:58。占位量额全零，四价为当日最后成交价。样本的 09:31 首条为真实数据。盘中有量额全零的真实无成交分钟（实测 sz000001 有 101 条）；15:00 零量零额收盘记录也应保留。`ReadMinute1` 仅在 14:58 或 14:59 识别零量零额占位，`WriteMinute1` 在有 15:00 收盘且尚无占位时补 14:59 占位。`.lc5` 无此占位。
- **踩坑（用被覆盖文件误判格式）**：曾用 `sz000001.lc1` 分析真实格式，但它已被本项目 `WriteMinute1` 生成的旧文件覆盖，导致误判「占位在当日首条前、9:31 有重复」。真实格式必须用未被覆盖的文件（如 `sz000002.lc1`）验证。教训：**分析真实格式前先确认样本文件非本工具生成**。
- **1分钟线文件巨大**（如 sz000001.lc1 超 120 万条 / 35MB），读取时注意内存；通达信 1 分钟数据可能较旧（取决于客户端下载范围）。
- `minline/` 目录只有 `.lc1`(1分钟)；5分钟 `.lc5` 实际存放在 `fzline/` 目录。
- zhb.zip 盘后包包含 tdxstat/tdxstat2/tdxbjmore/tdxhy/tdxzs/tdxbk/gbbq 等文件，数量随来源更新；文本通常为 GBK，gbbq 等二进制文件须使用各自解码器。现有 `UTF8ToGBK` 名称与方向相反，实际调用 GBK 解码器，转换为 UTF-8 并去除 NUL；不要按函数名误判转换方向。
- **扩展 `GetCode` 会全量扫描品种表**：无跨查询缓存，每次调用重新分页读取约 11 万条品种（约 141 次请求、2.5 分钟）。需要多市场代码时应在应用层缓存一次 `GetInstruments` 结果；服务端报告总数略高于可读条数（2026-11-20 为 110,953/110,895）属已知现象。
- **美股日线与分时**　开盘前可能返回盘前临时日线或单点分时。跨源核对选已收盘交易日。样本中同一源日期的分钟钟面会从 23:59 回到 00:00，自动合页按源时间字符串排序。检查交易时段首尾时保留报文顺序，不能用市场调度时区改写源日期。已收盘样本也存在量额差异，见[美股专项](docs/market-data-audit.md#美股分钟量额)。
- **复权事件按交易日生效**：gbbq 事件时间为 15:00，本地 `.day` 日线为 00:00，同一交易日必须视为同一阶段。`Factors` 用东八区交易日期比较（`tradeDay`），不能用完整时刻，也不能用 `Truncate(24*time.Hour)`。
- **SQLite 查询错误传播**：内部文件检查只把 `os.ErrNotExist` 当作缺数据，其余 `os.Stat`/`os.ReadDir` 错误必须沿查询链返回；分钟文件枚举用 `os.ReadDir` 而非 `filepath.Glob`，以免吞掉目录读取错误。公开 `MinuteExists` 保持 bool 签名。
- **241 竞价金额**：拆分金额必须基于统一业务量（`Price × Volume`）或契约明确的 `Trade.Amount`，不能再套用 `Standard.Amount()` 的固定每手百股算法，否则非 100 倍市场（如验收市场 10 倍）金额放大。
