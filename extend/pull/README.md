# 🔄 行情数据拉取服务 (pull)

将通达信行情数据**增量拉取并持久化**（必须显式传入 `Store`）：编排多市场（`Unit` 可插拔）、并发、重试、增量去重、周期合并。

只存**日线 + 1分钟线**原始数据，其余周期（5/15/30/60 分钟、N 日等）由查询侧纯内存派生，不落盘。周期合并保留原始浮点精度，不转换成整数厘。

v2 的 K 线及历史分笔拉取统一放在本包。`Service` 负责 K 线拉取编排及存储调用，`Trade` 负责历史分笔及合成分钟线 CSV 下载导出。原 `extend.PullKline` 已移除，调用方式与旧数据库处理见 [v2 迁移指南](../../docs/v2-migration.md)。

---

## 历史分笔下载与 CSV 导出

```go
downloader := pull.NewTrade("./output/trade")
downloader.Pool = pool
downloader.Workday = calendar
downloader.CodeName = codeCache.GetName // 可选，用于导出名称
err := downloader.PullYear(ctx, 2025, "sz.000001")
```

`ctx` 为 `context.Context`，`Pool` 为标准行情连接池，`Workday` 为提供 RangeYear 的历史交易日历接口；缺少其中任意组件会返回错误。`CodeName` 为可选的 `func(string) string`，未提供时导出名称为空。组件由调用方维护和关闭。`PullYear` 按指定年份下载，`Pull(ctx, startYear, endYear, code)` 只执行明确年份范围（含两端）；使用标准行情分笔及沪深 241 分钟合成规则。

首次导出按 `RangeYear` 实际给出的日期下载，无分笔时不创建空文件。若任一目标 CSV 已存在，日历需提供 `Status(time.Time) (bool, bool)`。第二个返回值须确认覆盖目标年每一天，当年截至北京时间今天，交易所成立前的日期除外。`metadata.Workday` 已实现该方法。覆盖不足、全年没有分笔或没有可替换旧分钟文件的盘中数据时返回错误。

重导时分别核对已有分笔和各周期分钟 CSV 的每日记录数。任一交易日记录减少（包括整日缺失），或旧文件无法读取、表头缺少开头的日期和时间列、CSV 解析失败时，返回错误并保留该证券该年全部旧文件。其他日期新增的记录不能抵消缺失。记录数相同的行情更正可以正常写入，此检查不核对逐笔内容。

同一目录、同一证券和年份由调用方串行导出。六份 CSV 先在导出目录下的临时目录中写完并关闭，再逐文件替换。下载、编码、写入失败或替换前取消都会保留旧文件。多文件替换不具备整体事务保证，若替换途中出现文件系统错误，修复后需重导该年。

输出仍按 `分时成交/1分钟/5分钟/15分钟/30分钟/60分钟/{代码}-{年份}.csv` 保存，保留原表头、UTF-8 BOM、竞价和午休边界。该入口复用 `extend/export` 编码，不创建 `Service` 或 SQLite 行情库；无需导入 `market` 注册市场。旧分笔下载包已移除，调用迁移见 [v2 迁移指南](../../docs/v2-migration.md#历史分笔下载并入-pull)。

`Trade.PullYear` 在写入该年 CSV 前完成各周期合并。若自定义日历重复返回同一交易日并产生重复分钟，合并会报错，该年的文件保持原样。


## 🧩 架构

```
pull.Service ──编排──> Unit(拉取任务) ──拉取──> 通达信服务器
     │                    │
     │                    ├── sh、sz、bj 等 (7709, 走 Pool)
     │                    └── hk/stock、hk/fund、cff 等 (7727, 走 ExPool)
     │
     └──存储──> Store（调用方提供）
```

- **`Unit`** 表示一个拉取任务。协议市场按路由自动创建任务。例如 `sh/stock`、`sh/index` 和 `sh/block` 共用 `sh` 任务，各自读取对应的[品类规则](../../docs/structure.md#市场与品类规则)。应用通过 `protocol.Register` 注册市场后，无需再调用 `pull.Register`。后者仅用于[自定义拉取流程](#实现自己的拉取流程)。
- **`Service`**：负责并发调度（有界并发 + 可选进度回调）、单条重试、按市场粒度的增量去重。市场间顺序执行，市场内代码并发；`Update` 只执行一次，定时调度由调用方安排。

---

## 🚀 快速开始

标准池的工厂声明为 `func() (tdx.StClient, error)`，返回 `tdx.DialDefault()` 的结果。扩展池对应 `tdx.ExClient` 和 `tdx.DialExDefault()`。两种池都由创建者关闭，完整示例见 [examples/pull](../../examples/pull/main.go)。

```go
import (
    "context"
    "github.com/injoyai/tdx/v2"
    "github.com/injoyai/tdx/v2/extend/pull"
    "github.com/injoyai/tdx/v2/extend/storage/sqlite"
)

func syncExample(ctx context.Context, pool tdx.ClientPool[tdx.StClient]) error {
    backend, err := sqlite.New("./output/pull")
    if err != nil { return err }
    defer backend.Close()
    service, err := pull.New(&pull.Config{
        Store: backend,
        Pool: pool,
        Codes: []string{"sz.000001"},
        Day: true,
        StartAt: "20260101",
    })
    if err != nil { return err }
    defer service.Close()
    return service.UpdateContext(ctx, true)
}
```

### 两种拉取模式

- **全量模式**（`Codes` 为空，上例）：已启用的市场各自自动发现代码。协议市场在对应连接池可用且市场定义有调度时自动启用。也可通过 `Schedules` 显式启用路由，例如国际指数。
- **白名单模式**（`Codes` 非空）：只拉列出的代码，市场由服务构造时解析；未涉及的市场不拉。

---

## 🗺 内置市场

| 枚举常量 | 值（即存储目录） | 市场 | 连接 | 说明 |
|---|---|---|---|---|
| `protocol.MarketSH` | `sh` | 上海 | 7709 | 含股票、指数、基金、转债和板块指数 |
| `protocol.MarketSZ` | `sz` | 深圳 | 7709 | 含股票、指数、基金和转债 |
| `protocol.MarketBJ` | `bj` | 北京 | 7709 | 按证券代码选择品种规则 |
| `protocol.MarketCFF`、`MarketCZC`、`MarketDCE`、`MarketSHF`、`MarketGFE`、`MarketQHZ` | `cff`、`czc`、`dce`、`shf`、`gfe`、`qhz` | 各期货交易所及期货类指数 | 7727 | 合约代码保留大小写 |
| `protocol.MarketHK` | `hk/stock` | 港股主板 | 7727 | `GetKline` |
| `protocol.MarketHKFund` | `hk/fund` | 香港基金（含 ETF） | 7727 | 市场编码 49，由通达信品种快照确认 |
| `protocol.MarketHKIndex` | `hk/index` | 港股指数（恒生系/中华系） | 7727 | `GetKline`，市场编码27，含 HSI/VHSI/CES100 等 |
| `protocol.MarketUS` | `us/stock` | 美股 | 7727 | `GetKline`，股票/ETF/指数混合（协议层无法区分） |
| `protocol.MarketCSI` | `csi` | 中证指数 | 7727 | 市场编码 62，如 `csi.000300`，通过 `ExPool` 同步日线和 1 分钟 K 线，量为股、额为元 |
| `protocol.MarketInternationalIndex` | `global/index` | 国际指数 | 7727 | 市场编码 12，如 `wi.A_IXIC`。通过 `Config.Schedules` 配置调度 |

市场键由 `protocol.MarketID` 常量表示，也是 SQLite 的市场目录。通过 `pull.ParseCode` 构造已明确归属的 `Code`。例如 `sh.510300` 存为 `{Market: "sh", Code: "sh510300"}`，`cff.IF2609` 存为 `{Market: "cff", Code: "IF2609"}`。

每个“市场 + 品类”组合由独立的 `protocol.Market` 对象声明。多个品类可以共用一个协议编号、代码表和存储目录。`pull` 按路由选用标准或扩展适配器，按具体证券读取规则。

### 市场 K 线配置

`info, ok := id.Info()` 返回该简称下的全部路由、品类键和默认调度。`Instrument.Kind()` 返回证券品类，`Instrument.Rules()` 返回当前证券的行情类型、周期和量价换算。调用方通过 `rules.Kline(category, mode).Supported` 和各类行情的 `Supported` 检查 SDK 支持范围，读取 `Fields` 确认价格、成交量和成交额的可用性。

日线拉取需要支持日线分页。分钟拉取需要支持一分钟分页，指定 `EndAt` 时也可使用一分钟区间查询。周期编号 `0` 表示五分钟线。未配置所需周期时，pull 在请求该周期前返回错误，不写入该周期的数据或完成标记。

市场时区由 `info.TimeZone` 提供。国内市场和当前国内期货为 `Asia/Shanghai`，港股、香港基金及港股指数为 `Asia/Hong_Kong`，美股为 `America/New_York`。国际指数跨多个地区，`Info()` 中没有统一时区和收盘边界。显式选择国际指数代码时，须为 `protocol.MarketInternationalIndex` 配置对应代码范围的更新边界。查证来源、用法及夏令时说明见 [统一接口文档](../../docs/unified-client.md)。`CloseTime` 另存当地收盘边界（`HH:MM`），不含更新延迟。pull 按下面的规则判断是否需要更新，不改变行情源时间字符串。

```go
code, err := pull.ParseCode("hk/stock.00700")
if err != nil {
    panic(err)
}
instrument, err := code.Instrument()
if err != nil {
    panic(err)
}
info, ok := instrument.Rules()
if !ok {
    panic("没有内置市场配置")
}
// extended、4、20422500（股）
volume, err := info.Day.ToStorageVolume(204225)
if err != nil { panic(err) }
fmt.Println(info.Protocol, info.Day.Category, volume)
```

| 市场 | 日线类型 / 解码量单位 | 1 分钟类型 / 解码量单位 |
|---|---|---|
| 股票、ETF/LOF | 9 / 百股 | 7 / 百股 |
| 可转债 | 4 / ×10 转张 | 7 / ×10 转张 |
| 沪深北未匹配品种规则的代码 | 9 / 缺少倍率时返回错误 | 7 / 缺少倍率时返回错误 |
| 标准指数 | 9 / 解码量 ×100，与统一报价口径一致 | 7 / 成交量不可用，统一 Volume 为 0 |
| 板块指数 | 4 / 手，×100 转股 | 7 / 成交量不可用，统一 Volume 为 0 |
| 港股主板、香港基金 | 4 / 解码量 ×100 | 8 / 解码量 ×100 |
| 期货 | 4 / 张（×1） | 8 / 张（×1） |
| 美股 | 4 / 股（×1） | 8 / 股（×1） |
| 港股指数 | 4 / 成交量不可用，统一 Volume 为 0 | 8 / 成交量不可用，统一 Volume 为 0 |
| 中证指数（62） | 4 / 百万股 | 8 / 百万股 |

`Fields.Volume=false` 表示不提供成交量。需要换算数量时，`VolumeScale` 必须大于 0，倍率 1 保留解码量，倍率 100 将百股换算为股。`ToStorageVolume` 返回 `(int64,error)`，拒绝零/负倍率、负数量和溢出。港股指数 K 线保留点位，报文金额 ×1,000,000 转为原币种。注册市场的品种通过 `Instrument.Rules()` 获得量额规则。

沪深北及期货按新的交易所目录写入。旧 `cn/*` 数据目录不参与当前读写。可转债历史分笔和合成分钟线 CSV 的数量列为张。可转债日线改用类型 4 后，存储单位仍为张。增量拉取只更新拉取窗口内的记录，旧类型 9 的历史数量不能通过乘除倍率恢复到十张精度。

标准行情由 `GetKline*` 按代码选择解码类型。默认通过 `GetKlineMinuteUntil` 拉取一分钟线。内置市场的分钟中间件默认空，注册 `protocol.SplitAuction` 后才拆分沪深北 A 股、沪深 ETF/LOF 的集合竞价。K 线与报价/分时/分笔使用各自声明的倍率，本地文件仍遵循自身协议单位。

标准指数的日、周、月、季、年统一量均为解码量 ×100。港股主板、香港基金和美股周、月、季、年线由统一 Client 支持，香港市场量按 ×10000、美股量按 ×100，成交额使用原币种。拉取层仍只保存日线与 1 分钟线。港股日线类型 4 已用腾讯控股单根、五根请求及独立来源核对；整数百股精度无法恢复零股。类型 9 的该样本首条量字段为 43977，其他量近似万股，不能直接沿用手转股的换算。未知项需取得对应市场及周期的样本后调整配置。

---

## 自定义存储

行情同步必须通过 `Config.Store` 注入 `storage.BarStore`；服务只依赖存储契约，不选择数据库、不创建文件。原 Dir 和 MaxCachedEngines 配置已移入具体存储实现。共享模型位于 model，接口契约、生命周期和原文件辅助方法的迁移见 [存储接口说明](../../docs/storage.md)。

## ⚙️ 配置项

| 字段 | 说明 | 默认值 |
|---|---|---|
| `Store` | 行情同步必填；仅获取元数据时可省略 | 无 |
| `Codes` | 拉取代码列表（构造服务时解析市场）；空时自动发现已启用的市场 | 自动发现 |
| `Day` / `Minute` | 是否拉日线 / 1分钟线 | 均未启用时默认拉两种，设置 `EndAt` 时只拉分钟 |
| `Goroutines` | 并发数 | `8` |
| `StartAt` | 起始日期 `YYYYMMDD` | 最近两年 |
| `EndAt` | 分钟回补截止日 `YYYYMMDD`，包含当日 | 空，按原增量模式更新 |
| `Retry` | 每个阶段最大尝试次数，适用于瞬时错误、行情快照冲突和分钟规则变更 | `tdx.DefaultRetry` |
| `RetryDelay` | 初始退避，指数递增、最多 30 秒；等待可取消 | `5s` |
| `OnProgress` | 串行逐证券完成回调 | 无，默认不打印进度 |
| `OnEvent` | 串行日线／分钟阶段及市场终态回调 | 无 |
| `UniverseVersion` | 自动证券池版本，变化后允许同窗口补拉 | 空 |
| `Schedules` | 按路由键或自定义 `Unit.Name()` 覆盖 TimeZone、CloseTime 和 Delay | 使用市场时区和收盘时间，香港市场默认延迟 20 分钟，其他市场默认延迟 5 分钟。未声明调度的市场须显式配置 |
| `Pool` | 标准行情(7709)连接池 `tdx.ClientPool[tdx.StClient]` | 无（std 行情拉取需要） |
| `ExPool` | 扩展行情(7727)连接池 `tdx.ClientPool[tdx.ExClient]` | 无（ex 市场需要） |
| `ListCodes` | 标准证券自动发现回调，每轮只调用一次；指定 Codes 时跳过 | 无 |

配置全部通过代码参数传入（本库作为第三方引用，不写配置文件）。`New` 会保存配置快照，后续修改原始 `Config` 不影响已创建的服务。

行情按 SDK 返回的日期时分保存。日线 `Time="YYYY-MM-DD"`，分钟线 `Time="YYYY-MM-DD HH:MM"`，均为主键。查询、增量边界和年度分库使用同一时间，不依赖主机 `TZ`。不额外保存 `TradingDate`，也不推断期货夜盘交易日。

日线和分钟线均只保存源时间字符串与已确认的交易日；分钟线的 `Unix`、`TimeZone` 字段和 `Timestamp()` 已移除。存储只校验源日期时分格式、年份和范围，不应用夏令时或来源时区规则。SQLite 使用 `source-time-v2` 目录；旧 `source-time-v1` 布局不兼容，须使用新目录，详见[存储说明](../../docs/storage.md#文件与旧库)。

`StartAt` 为空时，默认从东八区当前日期往前推两年。设置 `EndAt` 后改从截止日往前推两年。日期必须是合法的 `YYYYMMDD`，开始日期不能晚于截止日。

### 指定分钟回补区间

以下示例使用调用方提供的 SQLite 行情存储和扩展连接池，按报文源日期回补 2025 年 3 月的分钟线。

```go
s, err := pull.New(&pull.Config{
    Store: store, ExPool: exPool, Codes: []string{"us.AAPL"},
    Minute: true, StartAt: "20250301", EndAt: "20250331",
})
if err != nil { return err }
defer s.Close()
return s.UpdateWithOptions(ctx, pull.UpdateOptions{AllowEarly: true, Recheck: true})
```

两端日期均包含。回补忽略库内最新分钟、年度完成标记和空扫描缓存。`EndAt` 参与任务去重，留空时原任务键不变。常规 `Update()` 仍受收盘调度和同窗口去重约束。示例中的 `AllowEarly` 允许提前执行，`Recheck` 允许同窗口再次回补。

标准行情通过一分钟分页筛选日期，仍受 16 位偏移限制。支持区间查询的扩展品种直接使用 `GetKlineRange`，其余使用 32 位偏移分页后裁剪。区间请求失败时返回错误。扩展区间默认共用一分钟超时，大区间可通过 `ctx` 指定更长的截止时间。只对区间内的分钟执行已注册的中间件。

沪深北原生分钟跨快照合并时，若一份仅含午休前的 11:30、另一份仅含 13:00，会用 11:30 所在快照的前后原生记录复核市场时间规则。只有四价、成交量、成交额一致且相邻时刻完整时，才保留一根 11:30。证据不足时返回冲突并保留该年原数据。同一快照同时给出两个时间时，两根都保留。分笔补线仍按整日成交量核验。

回补需要 `storage.MinuteRangeStore`，支持内置标准和扩展拉取实现，包括复用这些实现的注册市场。设置 `Day: true` 或选中自定义 `pull.Unit` 时，`New` 返回错误。写入逐年核对快照并替换指定范围，保留区间外和原生响应遗漏的本地分钟。原生回补不新增年度完成或空扫描标记，分笔补线只记录实际核验范围。跨年回补按年提交，后续年份失败时已成功的年份仍保留。

### 显式获取与内存查询

仅获取元数据时，使用 `pull.New(&pull.Config{Pool: pool})` 即可，无需存储或市场注册，构造服务时不联网。行情同步需要 `Store`，构造时可能为[指定代码](#代码自动路由)查询品种表。两种模式都不启动定时任务。下例显式获取三类元数据快照。

```go
codeSnapshot, err := s.FetchCodes(ctx) // 默认沪深北；可明确传入交易所范围
if err != nil { return err }
codeIndex, err := metadata.NewCodes(codeSnapshot.Rows)
if err != nil { return err }
events, err := s.FetchGbbq(ctx, []string{"sh.600000"})
if err != nil { return err }
equity, err := metadata.NewGbbq(events.Rows)
if err != nil { return err }
calendarSnapshot, err := s.FetchWorkdays(ctx) // 当前仅从上证指数提取中国历史日期
if err != nil { return err }
calendar, err := metadata.NewWorkday(calendarSnapshot)
if err != nil { return err }
_ = codeIndex
_ = equity
_ = calendar
```

行情同步默认不输出进度条。Config.OnProgress 接收串行的逐证券完成事件；Completed 包括最终失败项，Err 表示该证券的执行错误。回调应及时返回，不能同步再次调用本 Service.Update。examples/pull 演示把进度写到 stderr。

需要区分日线、分钟线和市场跳过时，可配置 `OnEvent`。它只控制事件通知，不影响拉取方法的选择或 `OnProgress` 的频率和计数。实现了 `ResultUnit` 的任务始终使用 `FetchDayResult` 和 `FetchMinuteResult`。

```go
cfg.OnEvent = func(e pull.Event) {
    // Stage 为空为市场结果，否则为 day 或 minute 阶段结果。
    // Result.Known=false 的第三方旧 Unit 没有记录数，不应当作返回零条。
    fmt.Fprintf(os.Stderr, "%s %s %s %s fetched=%d saved=%d latest=%s reason=%s err=%v\n",
        e.Market, e.Code.Code, e.Stage, e.Status,
        e.Result.Fetched, e.Result.Saved, e.Result.LatestTime, e.Reason, e.Err)
}
```

事件是终态结果，状态为 `skipped/no_data/success/failed`；Fetched 是最后一次尝试主扫描返回给保存流程的行数，Saved 是该尝试成功保存的行数（含覆盖），不是净新增。最新源时间保持原字符串；重试次数由 Attempts 单独提供。所有回调串行且不得同步重入更新方法。完整字段、跳过原因和自定义 `ResultUnit` 约定见[公开契约](../../docs/public-contracts.md#更新与事件)。

三个 Fetch 方法只获取并校验快照，不写数据库；失败返回零值快照，成功返回的 FetchedAt 表示获取完成时间。应用可直接构造查询对象，也可先显式调用 SQLite 的 ReplaceCodes、ReplaceGbbq、SaveWorkdays 保存，再发布结果。保存失败时继续保留旧查询对象。

行情同步使用 UpdateContext(ctx, must...)，Update 是 Background 的便捷入口。标准证券自动发现必须提供 ListCodes(ctx)，每轮只调用一次并固定结果；回调可从应用内存、数据库或 FetchCodes 的结果生成 model.Code 列表。板块从板块文件发现，扩展市场从 ExPool 发现。指定 Codes 时跳过代码发现。

日线不再回填 FloatStock、TotalStock、Turnover。历史股本与换手率由 gbbq 查询／计算，缺失股本返回不可用，不从当前数据回填历史。manage、CodeCache、Config.Gbbq 已删除，应用直接组装组件。详见[架构说明](../../docs/data-architecture.md)。

### 代码自动路由

配置 `Store` 后，`pull.New` 和 `pull.NewContext` 在构造时解析 `Codes` 中的每个代码。`hk/stock.00700`、`hk/fund.02800` 等完整市场键可直接确定归属。

遇到 `hk.00823` 等使用共享简称的五位数字港股代码时，优先使用已加载的 `Config.InstrumentSnapshot`。没有快照且已配置 `ExPool` 时，构造函数通过 `GetInstruments` 查询品种表，其余代码复用同一份快照。可用 `pull.NewContext` 限制查询时间。查询失败、快照缺少该代码或同时匹配市场 31 和 49 时，构造函数返回错误。没有快照和 `ExPool` 时，构造函数尝试使用进程内已知的港股归属，无法确定时返回错误。

```go
Codes: []string{
    "sz.000001",
    "sh/stock.600000",
    "sh/fund.510300",
    "sz/index.399001",
    "sh/block.880001",
    "hk.00700", // 由品种清单确认协议市场
    "hk/fund.02800",
    "hk/index.HSI",
    "us.AAPL",
    "cff.IF2609", // 期货（带交易所前缀）
}
```

内置市场统一使用 `protocol.ParseInstrument` 校验：扩展代码最多 9 字节，美股须含字母，期货合约须同时含字母和数字，期货类指数接受纯字母代码；`hk/index` 等完整市场键必须与实际市场匹配，非法输入在创建数据库前返回错误。同一证券的合法输入统一规范化为同一代码和存储文件名，自定义市场保留自身代码规则。

服务建好后使用 `s.ParseCode` 复用同一快照得到查询存储所需的 `model.Code`。`pull.ParseCode` 离线解析 `hk.00700` 等五位数字简写时，可以复用行情连接已确认或批量导入的归属。调用 `protocol.MarketHK.Use(protocol.FileStore(dir))` 可从 `hk.json` 恢复归属。未找到归属时可使用完整键 `hk/stock.00700`、`hk/fund.02800`，或通过 `ParseCodeWithSnapshot` 传入由 `protocol.NewInstrumentSnapshot` 建立的索引。传入快照时，以快照中的归属为准。

`model.Code.Key()` 对港股股票、基金和指数统一使用 `hk` 前缀，例如 `hk.00700`、`hk.02800`、`hk.HSI`。存储接口仍使用市场类别和代码主体来标识证券，如 `{hk/stock, 00700}` 和 `{hk/index, HSI}`。

> 沪深北 A 股可直接输入六位数字。B 股使用带市场的代码，例如 `sh/bshare.900901` 和 `sh.900901` 都存入 `sh900901.db`。平安银行用 `000001` 或 `sz.000001`，上证指数用 `sh.000001`。
> 其余港股指数（HZ50xx/CESxxx 等）用完整键指定，如 `hk/index.CES120`。香港基金的存储目录为 `hk/fund`。

---

## 数据与存储边界

文件布局、建表、连接缓存和事务实现由具体 Store 负责；内置 SQLite 在主模块的 [storage/sqlite](../storage/sqlite/README.md) 单独包。MySQL 由用户实现 Store。本包负责同步编排；model 提供共享数据，storage 定义持久化契约。

### 单位约定

| 字段 | 单位 |
|---|---|
| 价格（Open/High/Low/Close） | 证券原币种或报价单位（float64） |
| Volume | 直接使用统一 Client 的最小单位：股票为股，可转债和期货为张；缺少必要倍率时查询失败 |
| Amount | *float64 原币种成交额；nil 表示未知，非 nil 的 0 表示真实零 |
| Source（分钟线） | 空字符串=原生数据；`trade`=分笔合成，聚合结果含合成输入时保留该标记 |

> 与本地 `.day/.lc1/.lc5` 文件的单位不同。港股指数不作为成交数量输出。

`FetchCodes` 保留未细分品种。使用内置客户端时，若 `ListCodes` 直接返回整份代码表，缺少成交量倍率的证券会导致对应行情任务报错。按周期选择拉取范围时，检查 `rules.Kline(category, protocol.KlinePage)`。当 `Fields.Volume` 为真时需要正倍率。分笔合成分钟线也需要有效的分笔换算规则，缺少倍率时年度 CSV 导出会在写文件前报错。

拉取层直接保存统一 `tdx.Kline` 的时间、价格、成交量和成交额。港股主板和美股日线、分钟线随新拉取或重拉写入原币种成交额。Client 的 `Amount=nil` 在 SQLite 写入 SQL NULL。历史空值需要重拉对应日期或分钟区间。

周期合并仅在全部组成记录的 Amount 都已知时求和，任一记录为 nil 则合计为 nil；真实零仍是有效金额。聚合不修改输入金额，价格和金额都不做汇率换算。SQLite 使用新 `source-time-v2` 目录，旧 `source-time-v1` 不兼容；通过显式导入保留的旧数据中，多余的旧 `TradingDate` / `AmountUnknown` 列不再映射，新库不创建它们，不自动删列或修改历史值。旧库中既有 0 仍读为非 nil 的 0，不从历史值猜测其有效性；曾自行写入非零未知金额的旧库需由调用方核对后重拉。

### 增量写入

默认从库内最后源时间增量拉取。空数据不删除已有行情。

SQLite 和实现 `storage.DayTailStore` 的自定义存储在请求前读取最后一根日线，提交时在事务内核对完整记录。另一任务追加记录或更正同一天的量价后，旧请求提交会收到 `storage.ErrDayTailChanged`。

SDK 按市场的 `SourceTimeZone` 和 `TimeZone` 返回当地分钟时间。美股使用纽约时间，从最后一分钟续拉。

期货、期货类指数和国际指数使用 `InstrumentRules.MinuteClockWraps()` 声明同一日期内可以跨午夜。普通增量复用最后源日期的本地分钟快照，从新到旧按报文顺序检查。遇到第一根已存分钟时停止翻页，保留该根以接收更正。没有重叠记录时继续到更早日期或历史末尾。协议仍按页传输。

SDK 返回交易顺序，`LatestTime` 对应本次返回的末根。存储查询按时间键升序，库内最大的时分可能早于交易末根。写入会保留本次未返回的本地记录。普通增量不会检查命中点之前的历史缺口，指定日期回补和未完成的历史年度扫描不受这一停止条件影响。

SQLite 和实现 `storage.MinuteRangeStore` 的自定义存储按源年份核对所有市场的分钟快照。拉取前读取计划范围内的分钟和覆盖标记，扩展市场还会预读可能跨年的下一源年份。提交时在同一事务中核对并替换到年末，保留响应首根之前的本地分钟。若期间发生追加、更正或覆盖标记变化，该年写入返回 `storage.ErrMinuteRangeChanged`。

上述冲突会在 `Retry` 预算内重新读库、重新请求行情。超出预算后该任务报错。仅实现 `BarStore` 的后端沿用原有删尾写入，同一品种的日线、同一年分钟线需分别由调用方协调写入。直接调用 `SaveDay`、`SaveMinute` 也需要调用方协调。详见[存储契约](../../docs/storage.md#行情契约)。

分钟线对所有待补年份共用一次从新到旧的分页，股票/ETF 的集合竞价逐笔查询也不再按年份重复。
增量写入按市场规则 `AuctionRule.Start` 确定保存起点。对拆竞价的沪深北品种，原生分页停在 09:31 时，同一根原始分钟拆出的 09:30 和 09:31 通过一次 `SaveMinute` 原子写入。已经更新到更晚时间的历史记录不会自动回溯修正。
历史年份的 `minuteCoverage` 表与 K 线在同一事务中提交。开启 `TradeFallback` 时，股票/ETF 的兜底检查完成后，当年再按最后源时间增量；未完成时仍补查早期历史。
没有完成标记的历史年份会重新扫描。关闭分笔补线时，按该年请求起点至年末检查本地分钟。若某日含合成分钟，原生响应必须覆盖该日所有旧时间点才能替换。即使该日早于首条返回记录，也会保留未覆盖的整日，暂不标记该年完成，下个更新窗口继续扫描。请求起点之前的合成记录不影响判定。普通删尾写入仅从允许替换的首条原生记录开始，保留本次未返回的本地分钟。

例如从 12 月 29 日起补查，服务器只返回 31 日，仍会写入 31 日的修订。若 30 日有合成分钟，该年会继续复查。若早期原生分钟已退出服务器历史窗口，后续非空扫描可能重复。可对支持的品种开启 `TradeFallback`，通过日线和分笔复核。
空结果、拉取失败以及扩展行情偏移超限均不会写成功标记。`LastDayTime/LastMinuteTime` 不再为不存在的文件建库。
完成标记表示成功处理了服务器当前可提供的数据，不保证其保留了所请求区间的全部历史；空年份会在后续执行中重新检查。

部分扩展行情的源时区未知。北京时间 1 月 1 日 20:00 前，上一年仍按进行中的年份增量更新，跳过历史完成判定；新一年的记录仍按返回年份保存。旧覆盖标记没有扫描时间，升级后常规复查仍会沿用已经过去的年份的覆盖标记。若怀疑这些年度缺少年末分钟线，可在服务端仍提供数据时用 `GetKlineRange` 查询对应日期，核对后通过应用合并或重建受影响的范围。

### 历史分笔兜底（股票、ETF/LOF）

内置市场默认没有分钟中间件。`SplitAuction` 和 `TradeFallback` 都要求品类声明 `AuctionMinute=true`，使用标准协议和 `protocol.DomesticSession`，并支持一分钟分页。按路由注册时仅对满足条件的品类生效。实际补线还需取得当日分笔。下面为沪市注册先拆竞价、再补线的处理顺序。

```go
if err := protocol.MarketSH.Use(protocol.SplitAuction, protocol.TradeFallback); err != nil {
    return err
}
```

分钟步骤由进程内各客户端和 pull 服务共享，启动时选择需要的步骤并注册一次。例如沪市只需拆竞价时，改用 `protocol.MarketSH.Use(protocol.SplitAuction)`。仅沪市股票需要补线时，再调用 `protocol.MarketID("sh/stock").Use(protocol.TradeFallback)`。步骤只能追加，缩小范围时修改启动配置后重启。

补线时同一证券的各交易日共用本轮规则。未启用补线时，若写入前发现该证券的分钟中间件版本发生变化，本次结果会丢弃。更新任务在 `Config.Retry` 规定的次数内重新读取规则并重拉分钟线，耗尽后返回错误。变更中间件不会重写已入库的历史数据或重置覆盖标记。

**切换集合竞价拆分配置**时，若本地已保存独立竞价，新批次只带同日连续交易首分钟，合并可能重复计算成交量和金额。遇到这种冲突会报错并保留旧记录。量额均为零的竞价占位不触发冲突。请沿用原拆分配置重试，或备份后按统一口径重建受影响日期并核对总量、总额。

重复回补历史日时，若 09:30 由分笔合成且本次 09:31 与本地原生记录完全一致，可以保留这对记录。整日已核验且分钟齐全时直接复用，缺少核验标记时仍须重新核对日线与分笔。原生首分钟的价格、量或金额变化时仍会报告竞价冲突。

启用补线后，pull 先用 `GetKlineUntil(protocol.TypeKlineMinute, ...)` 分页获取原生分钟，再通过 `tdx.MinuteDay.Run` 按声明顺序执行[分钟中间件](../../docs/unified-client.md#分钟中间件)。按上述顺序注册时先拆竞价，再结合本地快照和原生记录检查缺口，按需用历史分笔补线。自定义函数的 `day.Trades()` 与两个内置步骤共用同一证券当日的一次分笔查询（可能有多页），不跨日或重试缓存。原生查询或拆竞价请求失败时返回错误。自定义函数报错时停止后续步骤，不提交该年度批次。放在补线之后的函数可检查合并结果，成交量和时间已锁定。历史日线还能发现整日缺失的日期。合并后仍保留的未核验合成日也会复核。

交易日来自同一品种可获取的日线，成交量为零的日期不会为补线请求分笔，因此不依赖调用方一定开启日线落库或配置交易日历。通过 `GetHistoryTradeDay` 获取分笔，先核对响应和每条统一分笔的 `Date` 与请求日一致，再由 `protocol.Trades.CheckedMinutes` 校验盘中量并调用 `Trades.Klines(date)` 合成盘中 241 根。标准分笔的原始 `Time` 只含 `HH:MM`，补线按原始时分稳定排序，不做时区转换。历史分笔 CSV 通过 `TradeResp.StandardDayTrades(date)` 核对日期后逐日合成。自定义标准市场须声明兼容该钟面的交易时段和有效量价规则。补线与分笔 CSV 使用同一分笔倍率换算成交量与成交额，日线核对则按日线倍率还原数量槽位。集合竞价标为 09:30，09:30 的成交归入 09:31，13:00 归入 13:01。当日首笔有效成交之前的空分钟四价为 0，表示尚无已知价格。此后的空分钟沿用上一根收盘价。两种空分钟的成交量和成交额均为零。15:05–15:30 的分笔保留在原始分笔和分笔 CSV 中。盘中分笔合计须与日线成交量相符，比较采用日线协议 float32 手数精度，分钟记录保留实际股数。只有加上盘后量才能对上日线时，保留缺口并报告该日。

这些是近似分钟线，不能保证高低价、成交额与原生分钟线一致，也无法从数据本身证明服务器未漏分笔。数据写入 `KlineMinute.Source="trade"`，原生来源为空字符串。合并时保留已有原生记录，本次返回的原生数据可覆盖合成值，重查成功的分笔可更新旧合成值。普通写入改变已核验的分钟记录时，在删尾重插的同一事务内截短分笔覆盖。

分笔为空、无有效成交、盘中合计量与日线不符、合并原生分钟后盘中合计量变化或请求失败时，返回带代码与日期的错误。启用分笔兜底时，新收到的钟面外分钟不会进入分钟库，异常日不补线也不推进覆盖。旧库已有钟面异常的交易日，在上游返回完整、无重复的 241 根原生分钟且整日量与日线一致后，可在正常同步中原子替换该日。证据不足时保留原记录并报告源时间。续跑从起点所在交易日的零点扫描。其他完整的全原生分钟可直接采用。复核已有交易日失败时，保留该日原记录和仍有效的标记。即使旧记录缺少核验标记，也不会把本轮的新原生行混入失败日。其他可用结果继续按年落库。失败日期所在年份不推进兜底覆盖，市场也不会记为完成。

`MinuteCoverage` 用 `TradeFallback`、`Through`（右开端点）和 `IntradayVolumeChecked` 表示已核对的兜底范围。旧分笔标记覆盖完整历史请求区间时，关闭补线仍可复用其原生扫描结果，避免重扫删尾。旧标记保留未核验状态，重新开启补线后仍须复核。合成分钟在钟面齐全、标记覆盖 09:30 至 15:00 时可直接复用。缺少这个标记的合成日会重新拉取分笔，即使 241 根分钟的总量恰好等于日线。缺少可核对的日线时保留已有数据，并报出交易日。当日只有部分分钟时照常入库，覆盖最远到当日零点，后续将其作为历史交易日复查。年末缺口跨年后继续补查。可用 `QueryMinuteCoverage` 查询覆盖。内置兜底在远端请求前读取本地快照，通过 `storage.MinuteRangeStore` 核对快照并原子替换该区间；使用自定义存储开启兜底时也须实现该接口。快照冲突时保留已提交的数据，分钟同步按 Retry 配置重读并重新拉取。若当天市场已标记完成，仍在下一更新窗口执行。

### 收盘后更新

市场定义保存当地收盘边界。港股日线和末根分钟线在收盘后仍可能更新，pull 默认预留 20 分钟，其他有默认调度的市场预留 5 分钟。

| 市场 | `CloseTime` | 允许更新的当地时间 |
|---|---|---|
| 国内市场（含当前国内期货） | `15:30` | `15:35` 起 |
| 港股股票、基金及指数 | `16:10` | `16:30` 起 |
| 美股（包含盘后时段） | `20:00` | `20:05` 起，按纽约时区处理夏令时 |

上述时间是本项目约定的市场分组边界，不是逐品种交易时段表。普通 `Update()` 在市场当地当天的允许时间之前跳过该市场，之后首次调用才发起拉取；调用方应在相应时间之后、当地午夜之前安排调用。服务不会自行等待、休眠或启动定时任务。非交易日仍允许请求一次，不用中国交易日历过滤其他市场。

每个市场独立记录完成状态。例如沪深两市已在同一窗口完成，修改深市的代码列表或收盘时间后重新构造服务，只有深市需要重新检查。增删其他市场也不会重置沪市标记。数据集、起止日期、日线与分钟开关、`UniverseVersion` 等服务级配置仍作用于所有选中的市场。

只有该市场全部任务成功，才通过 `Config.Store.SaveUpdate` 保存本轮开始时选定的更新窗口边界（Unix 秒）。`LoadUpdate` 读到的标记达到该市场当前窗口边界（含）才算完成。读取失败时不拉取该市场，写入失败时返回错误，下次调用可重试。

`Update(true)` 允许提前拉取，但仍按最近一次已到达的更新边界去重；提前拉取只认证前一窗口，即使任务跨过当天更新边界才结束，也不会阻止当天收盘后的更新。收盘后只拉一次，并不保证行情服务器已提供所有盘后记录；这些时间不会扩展数据源本身的覆盖范围。

分钟任务的完成标记包含该市场及其品种注册的中间件顺序。同一更新窗口内首次注册补线后，再次更新会按新配置检查，其他市场和纯日线任务不受影响。自定义函数仅记录位置，替换同一位置的函数实现时，如需同窗口复查请设置 `Recheck`。

需要同窗口再次检查迟到数据时，使用 `s.UpdateWithOptions(ctx, pull.UpdateOptions{Recheck: true})`。Recheck 不放宽收盘限制；需要提前复查时同时设置 AllowEarly。它仍按原增量边界拉取，保留历史分钟覆盖和空扫描缓存，不重扫全部历史。零选项等价于普通更新；并发排队和取消行为与 UpdateContext 相同。复查失败保留旧成功标记，再试须继续设置 Recheck。

自动发现返回空代码列表时不写完成标记，下次允许重新发现。应用在同一天发布不同证券池时，应更新 UniverseVersion 并重新构造 Service；相同版本继续按原规则去重。版本表示证券范围，名称变化无需更新。

### 执行与资源释放

同一个 `Service.Update` 中，港股、港股指数、美股和期货共享 `ExClient.GetInstruments()` 返回的可读品种列表，再各自过滤市场代码。SDK 负责协议分页和[报告总数与实读数的尾部核验](../../docs/unified-client.md#扩展品种发现)。成功的空列表也仅缓存到本轮结束，失败不缓存。下一轮更新重新查询，不跨 Service 或连接池共享。同一轮并发发现共用在途结果，等待可响应本轮 context 取消；发现失败后后续调用可重试。状态锁不覆盖连接池等待或协议请求；独立查询捕获自己的 context，其迟到结果不会发布到后来的更新轮次。在 `Update` 之外调用 `Service.GetInstruments()` 时重新查询；返回切片可修改，不影响其他市场的快照。同一个 Service 的并发 `Update` 调用顺序执行，仍按市场完成标记去重。

`Update(must ...bool)` 同步执行一次拉取，等待所有已调度任务结束后返回；不再接受 `context.Context`。
超时、连接中断等瞬时错误，以及日线尾记录、分钟范围快照或分钟中间件版本冲突，按 `Retry` 配置重试。自定义错误可实现 `Temporary() bool` 并返回 true。配置、数据校验等其他错误直接返回。退避初始为 RetryDelay，默认五秒，倍增至最多三十秒；等待可取消。耗尽后返回错误，该市场不会标记完成。
标准行情直接复用根包 `GetKlineUntil`、`GetKlineMinuteUntil`，保存统一结果中的量价和源时间；行情、元数据和分笔统一通过 `ClientPool.DoContext` 借用连接。`UpdateContext(ctx, must...)` 支持取消连接等待；原生 SDK 的请求视图也会取消响应等待和后续分页、逐日查询。自定义池须在 `DoContext` 内为回调绑定请求上下文，pull 不重复绑定。使用 `tdx.Pool[T]` 时，自定义客户端可实现 `WithContext(context.Context) T`，其中 `T` 与池的类型参数一致。没有匹配方法时，单次请求仍须有超时。取消后不继续提交行情或完成标记。

同一 Service 的更新仍串行执行。等待前一轮 Update 的 UpdateContext 也可被 context 取消或超时，不必等活动任务结束，且不会替换活动任务的 context。

迁移调用方式：`s.Update(ctx)` → `s.UpdateContext(ctx)`，`s.Update(ctx, true)` → `s.UpdateContext(ctx, true)`；无需取消时使用 `s.Update()`。
自定义 `Unit` 的 `Codes/FetchDay/FetchMinute` 方法也需移除首个 `context.Context` 参数，见下方接口示例。

调用方应在更新结束后 `defer s.Close()`；SQLite 后端的行情引擎按最近使用顺序淘汰，使用中的查询/事务由引用计数保护。
外部传入的连接池和各类 Store 均由调用方管理，构造失败或 `Service.Close()` 时也不会关闭它们。先等待拉取结束并关闭 Service，再关闭共享组件；Service 不持有任何自建存储。

---

## 🔍 数据查询

```go
// 日线：源日期闭区间；空字符串表示不限制该端。
ks, err := s.QueryDay(code, "2026-01-01", "2026-01-31")

// 分钟线：源日期时分闭区间，按源年份定位文件。
ms, err := s.QueryMinute(code, "2026-01-05 09:30", "2026-01-05 15:00")

// 最后一条源日期／日期时分；空库返回空字符串。
lastDay, err := s.LastDayTime(code)
lastMinute, err := s.LastMinuteTime(code, 2026)

// 直接使用源日期时分，不转换为时间戳。
sourceTime := ms[0].Time

```

---

## 📊 周期合并

从 SQLite 查询跨午夜品种后，请用 `MinuteToSessions` 聚合。`QueryMinute` 按时间键升序返回，同一源日期的 00:00 会排在 23:59 前面。查询时应覆盖所需时段，例如用同一源日期的 00:00 至 23:59 取全天分钟，再按交易顺序传入夜盘和日盘时段。

```go
// 日线 → 近似 N 日周期（固定 N 根分块，非日历对齐；5≈周、20≈月、60≈季、250≈年）
weekly := pull.DayToPeriod(ks, 5)

// 日历对齐：ISO 周（周一开始）、月、季、年
weeklyCalendar, err := pull.DayToCalendar(ks, pull.CalendarWeek)

// 按源日期时分和交易时段对齐，A 股集合竞价 09:30 独立保留，午休与跨日不混合
instrument, err := code.Instrument()
if err != nil {
    return err
}
m5Aligned, err := pull.MinuteToSessions(instrument, ms, 5, []pull.TradingSession{
    {StartMinute: 9*60+30, EndMinute: 11*60+30},
    {StartMinute: 13*60, EndMinute: 15*60},
})
```

`DayToPeriod(ks, n)` 与 `MinuteToPeriod(ms, n)` 适合输入已按交易顺序排列、只需每 N 根合并一次的场景。它们不排序，也不在交易时段边界重新分组。`n<=1` 时原样返回。
日线合并只处理原始量价字段。日历和时段合并会对输入副本排序，不填造缺失记录。
`MinuteToSessions` 使用收盘时刻 `(start,end]` 分桶，时段开始时刻的独立记录单独保留；时段外数据或重叠时段报错。

请按交易顺序传入与分钟线钟面一致的时段。对 `MinuteClockWraps()` 为真的品种，同一源日期内按传入的时段顺序排列，各时段从起点计算经过的分钟数。例如夜盘 21:00 至次日 02:30 应作为一个时段 `{StartMinute: 21*60, EndMinute: 2*60+30}` 放在日盘之前。聚合 240 分钟线时，21:01 至 01:00 合为一根，01:01 至 02:30 合为另一根。其他品种按自然日期和时分排序，跨午夜时段归入开始日。每根结果都保留组内最后一条记录的原始时间。

`MinuteToPeriod` 和 `MinuteToSessions` 对同一组分钟使用相同的量价规则。分笔合成（`Source=trade`）在首笔成交前的零量、四价全零分钟保留时间位置，计算开高低收时跳过。整组无价时四价为零。原生零价和负价照常参与。成交量按原单位累加，任一金额未知则合计为 `nil`，来源取组内最后一个非空值。

聚合接口不再接收 `loc`：日历聚合直接使用 `Time` 源日期；分钟聚合按源钟面时段分桶，不进行时区转换。跨午夜时段如 `{StartMinute: 21*60, EndMinute: 2*60+30}` 按时段开始日对齐，但不把它当成期货交易日。跨市场真实时刻比较需先确认来源时区。


---

## 🔌 自定义市场

### 复用 7727 日线和分钟 K 线

单个扩展品类可用 `protocol.NewMarket` 创建。多个品类共用简称时，在启动时通过 `protocol.Register(markets...)` 一次注册，见[共享路由示例](../../docs/unified-client.md#多个品类共用一条路由)。下面的市场号、代码规则和倍率用于演示，接入时填入已确认的市场参数。

```go
m, err := protocol.NewMarket(protocol.MarketDef{
    Key: "demoex", Exchange: 252, CodePattern: `[A-Z][a-z][0-9]{2}`,
    DayVolumeScale: 10, MinuteVolumeScale: 2,
    DayAmountScale: 100, MinuteAmountScale: 20,
    TimeZone: "Asia/Shanghai", CloseTime: "15:00",
})
if err != nil {
    return err
}
if err := protocol.Register(m); err != nil {
    return err
}

// client 由应用创建，例如 tdx.NewClient() 或对应来源的 tdx.DialEx。
if _, err := client.GetKlineDay("demoex.Aa12", 0, 1); err != nil {
    return err
}
s, err := pull.New(&pull.Config{
    Store: store,
    ExPool: exPool,
    Codes: []string{"demoex.Aa12"},
})
if err != nil {
    return err
}
defer s.Close()
return s.UpdateContext(ctx)
```

省略 `Codes` 时，`pull` 从扩展品种表按协议市场号发现代码。同一逻辑市场的多条路由分别使用各自的 `MarketID` 查询 Unit、配置调度及存储。例如港股 31、49、27 分别使用 `hk/stock`、`hk/fund`、`hk/index`。显式代码可用共享前缀 `hk.02800` 或路由键 `hk/fund.02800`。用 `pull.Get` 按路由键查询，用 `pull.Units` 枚举全部路由及应用 Unit。

每个市场默认使用对象声明的时区、收盘时间和 [pull 默认延迟](#收盘后更新)。`Config.Schedules` 的键必须与实际拉取任务的 `Unit.Name()` 完全一致。深圳股票使用 `sz`，传 `sz/stock` 会在构造时返回错误。港股基金有独立路由，使用 `hk/fund`。跨时区市场可省略默认调度，由应用提供覆盖项。

`CodePattern` 匹配完整代码，代码保留大小写且最多 9 字节。量或额倍率为 0 时该字段不可用。也可用 `AmountScale` 同时声明日线和分钟线的成交额倍率。同一源日期内的分钟记录可能跨午夜时，设置 `MarketDef.MinuteClockWrap=true`。更复杂的路由和数据规则见 [统一 Client](../../docs/unified-client.md#注册行情市场)。

市场定义绑定数据集的历史行情和覆盖记录。SQLite 每条路由只接受一个绑定。首次绑定写入失败可重试，已有绑定须与当前定义指纹一致。[定义标识](../../docs/v2-migration.md#自定义市场的数据绑定)按匹配顺序记录各对象的代码模式、量价配置和跨午夜规则。参与行情时间换算的时区由市场统一声明。

自行实现 `protocol.Market` 时，`Rules` 在注册时接收空代码，在查询时接收实际代码，两次返回的品类和竞价能力须一致。改变代码归属或量价口径须同步更新同一简称下各对象的 `MarketSpec.Version`。绑定不符时先核对受影响的数据，再选择独立数据集或显式重建，见[自定义市场定义变更](../../docs/v2-migration.md#自定义市场定义变更)。

### 实现自己的拉取流程

启动时先注册协议市场，应用专有流程再调用 `pull.Register(Unit)`。Unit 名称可用 `/` 分段，每段以英文字母开头，其后仅允许英文字母、数字、下划线和短横线。`hi` 和 `unknown` 为保留字。首个点分隔市场名和代码，后续的点保留在代码中，如 `us.BRK.B`。名称无效或与已注册协议路由键、市场别名、其他 Unit 重名时会 panic，名称匹配忽略大小写。应用若晚于 Unit 注册同名协议市场，随后的查找和新服务会以协议市场为准。


```go
type MyUnit struct{}

func (u *MyUnit) Name() string { return "my" }
func (u *MyUnit) Schedule() pull.Schedule {
    return pull.Schedule{TimeZone: "America/New_York", CloseTime: "20:00", Delay: 5*time.Minute}
}
func (u *MyUnit) Codes(s *pull.Service) ([]model.Code, error) { /* ... */ }
func (u *MyUnit) FetchDay(s *pull.Service, code model.Code) error { /* ... */ }
func (u *MyUnit) FetchMinute(s *pull.Service, code model.Code) error { /* ... */ }

func init() { pull.Register(&MyUnit{}) }
```

自定义市场必须通过 Config.Schedules 或可选 Schedule() pull.Schedule 方法声明调度；缺失时 New 返回错误。Config.Schedules 优先于内置默认值及 Unit 方法。显式 Schedule.Delay=0 表示不延迟；非法时区、时间、负延迟或延迟跨入次日的配置在构造时拒绝。

`Service` 提供调度、去重、查询和存储能力；Unit 负责调用协议、确定增量边界并调用 Save。
自定义历史分钟补全可使用 `MinuteYearComplete`/`SaveMinuteComplete`，只能在完整扫描成功后写完成标记。
内置适配器可参考[扩展行情](adapter_extended.go)和[标准行情](adapter_standard.go)。

---

## 🧪 测试

```bash
go test ./extend/pull/... -count=1
```

> 存储/合并/单位换算均有单测（离线）；全市场拉取需联网，见 `examples/pull`。

协议市场与 `protocol.ParseInstrument` 共用解析规则。查询时，市场简称、完整市场键和应用专有 Unit 名称均不区分大小写。自定义 Unit 保留注册名称和代码主体的大小写。品种键不增加 Unit 或调度配置。仅 `sh`、`sz`、`bj` 支持简称直接拼接六位数字。`600000`、`SH600000`、`sh.600000`、`Sh/Stock.600000` 均使用 `sh` 的调度及 `sh/day/sh600000.db`。通过 `pull.ParseCode` 获取存储标识，跨市场再次查询时用 `Instrument.QueryCode()`。
