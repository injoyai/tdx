# 源码目录

本仓提供 `github.com/injoyai/tdx/v2` 行情 SDK。

```text
tdx/
├── *.go                 Client、连接、拨号、连接池与共享查询
├── protocol/            协议帧、编解码及行情计算
│   └── market/          市场接口、注册表及每个市场的定义
├── extend/              扩展子包
│   ├── local/           通达信本地文件读写
│   └── spider/          第三方数据源
├── lib/f10/             通达信 TQLEX 历史财报与股本结构查询
├── lib/finance/         专业财务包与股票数据包的分段下载、校验和离线解析
├── lib/gbbq/            原始股本文件下载、解压和解密
├── lib/history/         官网沪深北日线包及市场统计包的读取和下载
├── internal/route/      Client 与协议入口共用的证券路由解析
├── tests/
│   ├── integration/     SDK 公开契约及跨包一致性测试
│   └── acceptance/      市场规则验收测试
├── examples/            独立可运行示例
├── docs/                接口、架构、迁移和维护文档
│   └── images/          文档图片
└── output/              运行与验证产物，不提交
```

## SDK 与扩展的边界

`tdx` 依赖 `protocol`。仓内的 `extend` 通过 SDK 公开接口接入。`tdx` 和 `protocol` 必须能独立构建和使用，不得为兼容扩展增加或保留字段、方法、序列化规则、默认值或特殊分支。扩展自行负责数据兼容和迁移。

协议解码按市场规则将成交量和盘口量一次换算为股、份或张。标准连接在连接内保存报价 Decimal，用于协议价格校准。`protocol` 合并分钟记录时直接累加成交量和成交额。

## 市场与品类规则

同一市场简称的对象放在一个文件中，每个“市场 + 品类”组合各自实现 [`Market`](../protocol/market/market.go)。例如 `sh` 提供上海市场的公共信息、代码解析和默认规则，实际注册的是 `shBlock{}`、`shFund{}`、`shIndex{}`、`shBond{}`、`shStock{}`、`shBShare{}`。品类键用于校验查询，路由键用于选择协议连接。

| 品类键 | 规则入口 | 协议编号 | 路由键 |
|---|---|---|---|
| `sh/block` | [shBlock.Rules](../protocol/market/sh.go) | 1 | `sh` |
| `sh/index` | [shIndex.Rules](../protocol/market/sh.go) | 1 | `sh` |
| `hk/stock` | [hkStock.Rules](../protocol/market/hk.go) | 31 | `hk/stock` |
| `hk/fund` | [hkFund.Rules](../protocol/market/hk.go) | 49 | `hk/fund` |

- **注册**　`Info()` 返回单个对象的 `MarketSpec`。同一路由的声明必须一致。注册表用只有协议编号的 `Instrument` 调用 `Rules`，获取品类和竞价能力，汇总生成 `MarketID.Info()` 的路由和品类列表。混合名录可以声明 `SecurityOther`，例如美股的 `us/stock` 仅为路由键。
- **解析**　同一路由共用首个对象的 `Resolve`，负责校验代码、规范化并确定协议编号。目标路由按注册顺序调用 `Match`，由首个匹配对象提供规则。港股三个对象共用一张归属表。协议编号已经确定品类时，可以嵌入 `allCodes` 提供通用的 `Match` 方法。
- **查询**　[`Instrument.Rules()`](../protocol/market/instrument.go) 读取具体证券的规则。品类和竞价能力必须与注册时一致。竞价资格由 `SupportsAuction` 根据对象声明、协议、交易时段和一分钟分页能力判断。K 线查询保留原生首分钟。沪深北对象通过 `withLunchFix()` 选择是否修正午休边界的错标时间。

### 市场名称与行情路由

[exchange.go](../protocol/market/exchange.go) 集中定义协议编号、SDK 简称和中文名称。[market.go](../protocol/market/market.go) 集中定义配置和存储用的市场键。两类常量均由 [protocol](../protocol/market.go) 导出。接入已有枚举和市场键的市场时，市场文件直接引用对应常量，从 `exchangeDefs` 取名称和简称，声明路由、代码规则和量价单位。仅在注册成功后，`Exchange.Route()` 和 `Markets()` 才能查到路由。

注册校验全部通过后，注册表同时发布路由和名称索引。[ParseExchange](../protocol/market/exchange.go) 按简称或名称直接查表。共享简称指向首条路由，例如 `hk` 返回港股主板，`港股指数` 返回指数路由。原始协议市场接入统一路由后，以注册的名称替换原名称。

[QuoteProtocol](../protocol/instrument_snapshot.go) 和 Client 共用[证券路由解析](../internal/route/route.go)。已确定市场时直接使用解析出的证券。需要快照时先核对候选路由的协议，协议冲突时要求调用方显式指定市场。扩展连接按需探测归属。

`cff`、`czc`、`dce`、`shf`、`gfe` 各自在市场文件中注册独立的 [future](../protocol/market/extended.go) 对象。合约代码必须同时含字母和数字，批量报价类别由各市场声明。[中金所](../protocol/market/cff.go) 的现货指数和合约共用市场 47，先匹配现货指数，再匹配合约。两种报价入口都按每条记录的 `Quote.VolumeScale` 和 `Quote.NoDepth` 处理数量及盘口。[期货类指数](../protocol/market/qhz.go) 单独处理，允许 `qhz.IMCI` 这样的纯字母代码。

### 查询规则复用

同一次查询从校验、构帧到解码和单位换算，复用已确定的 `Instrument` 和对应规则。K 线和分笔翻页时沿用首次确定的证券与规则。[规则校验](../volume.go) 直接检查已启用字段的除数或倍率，避免用虚拟成交量试算。

[统一报价](../client.go) 在建连前校验已知品种。需要探测归属的港股在[扩展连接](../conn_ex.go)确认证券后再读取并校验规则。同一条报价的精度校准和数量换算沿用已校验的 `QuoteRule`。规则只在本次请求内复用，标准连接可跨请求缓存证券名录中的小数位数。

标准专用查询在公开入口解析一次证券代码。统一 Client 在建连前校验，直连时由 `StConn` 校验。集合竞价、股本变迁、F10 和财务查询共用各自的请求实现，直接传递 `Instrument`，避免转回字符串再解析。财务查询还要在入口校验品类是否支持。

标准分笔用 `MTrade.FrameInstrument` 或 `MHistoryTrade.FrameInstrument` 直接封装已解析的证券。连接将本次查询的 `rules.Trade` 随请求传给 `protocol.DecodeTradePage`，各页使用相同的价格除数与量额倍率。直接调用底层 `Frame` 和 `Decode` 的代码仍可传入字符串代码和 `protocol.TradeCache{Code: code}`。

### 标准行情的当日分时

标准行情的实时分时报文尚无法正确解析，因此 [StConn.minutePage](../conn_st.go) 调用 `MHistoryMinute.FrameInstrument` 请求分时数据。`GetMinute(code)` 用固定东八区的当天日期发包，返回的 `MinuteResp.Date` 仍为空。`GetHistoryMinute(date, code)` 按指定日期发包并原样返回该日期。扩展行情继续分别使用当日和历史分时报文。

### 默认规则与中间件

内置市场在自己的 `init()` 中先调用 `registerMarket` 注册品类，再调用 `Use` 启用默认中间件。[上海](../protocol/market/sh.go)、[深圳](../protocol/market/sz.go)、[北京](../protocol/market/bj.go) 分别在市场键上启用 `CompactCode`，在 `/stock` 上启用 `BareStock`。北京还在 `bj/index` 上通过 `WithCodes` 补充指数名录。

[middleware.go](../protocol/market/middleware.go) 将每种中间件的类型声明、构造函数和注册方法放在一起。[MarketID.Use](../protocol/market/market.go) 接收一个中间件值，校验类型后调用其 `register(ID) error` 方法。各中间件在注册方法中校验作用域并更新状态。

- [code.go](../protocol/market/code.go) 中的 `matchCode` 按已启用的简写规则匹配市场。[domestic](../protocol/market/standard.go) 声明沪深北允许简写。裸码索引在启用时引用股票对象，号段由其 `Match` 判断。应用通过 `Register` 注册的市场须使用带点的代码。
- [middleware.go](../protocol/market/middleware.go) 中的 `codeMiddleware.register` 校验并合并补充指数名录，传入空列表时清空补充项。[Exchange.SupplementalCodes](../protocol/market/exchange.go) 返回补充名录的副本。
- [assignments.go](../protocol/market/assignments.go) 管理证券归属表，文件读写见 [assignment_file.go](../protocol/market/assignment_file.go)。

[tdx.SplitAuction](../minute.go) 接收已有首分钟和分笔，由 [auction.go](../protocol/market/auction.go) 按时段汇总竞价分笔，从原生首分钟扣除竞价量额和单数。

[分笔合成](../protocol/model_trade.go) 由调用方按交易日执行。`Klines` 和 `CheckedMinutes` 共用 [TradingSession.TradeMinute](../protocol/market/session.go) 确定分笔归属。`CheckedMinutes` 用盘中量核对日线业务量，`IsAfterHoursTrade` 识别的盘后成交只参与差异诊断。

### 市场封装检查清单

按[项目规则第 8.4 节](../PROJECT_RULES.md#市场封装与注册规范)检查本次改动涉及的项目。

| 检查项 | 验收示例 |
|---|---|
| 注册失败是否留下部分状态？ | 重复品类或路由冲突时，新市场键和品类键均不可见。见[注册测试](../protocol/market/custom_test.go)。 |
| 不同写法是否保留相同的证券身份？ | `600000`、`SH600000`、`sh.600000`、`sh/stock.600000` 的查询键均为 `sh.600000`，存储键均为 `sh600000`。错误品类键 `sh/index.600000` 必须拒绝。见[解析测试](../protocol/instrument_test.go)。 |
| 是否意外放宽了裸码范围？ | `000001` 归深圳股票，`sh.000001` 归上海指数。`AddPrefix("900901")` 可推断沪市 B 股，但 `ParseInstrument("900901")` 必须拒绝。应用市场即使复用股票规则也不能参与裸码匹配。见[品类边界测试](../protocol/market/boundary_test.go)和[应用市场测试](../protocol/market/market_test.go)。 |
| 未分类证券是否仍保留原有约束？ | `sh.019001` 可解析为 `SecurityOther`，各成交量倍率保持为零。不得套用股票倍率，也不得据此推断其他市场的 `SecurityOther` 缺少倍率。见[未分类规则测试](../protocol/market/boundary_test.go)。 |
| 中间件是否按作用域注册？ | 重复启用简写不改变结果。空值和指针应被拒绝，不支持证券归属的市场不得读写存储。见[中间件测试](../protocol/market_middleware_test.go)。 |

使用隔离目录对照重构前后行为时，先逐文件核对待测差异已应用，再运行测试。记录基线版本、输入和差异，避免把原版的测试结果当作改动后的结果。

### 成交量与成交额审核清单

先查[历史校对记录](market-data-audit.md#后续怎样判断是否重查)，再按 **市场 × 品种 × 接口及周期 × 字段 × 单位** 列出受影响的组合。相同布局下语义不同的品种分行记录。每行写明协议编号、代码样本、原始值及单位、换算规则、预期值、实际值、证据和结论。

- [ ] **范围与基线**　核对暂存、未暂存和新增文件。记录稳定版与本轮修改前的版本、预期变化及应保持不变的字段。查找共享规则、解码器和所有调用入口。
- [ ] **路由与分类**　核对简称、完整品类键、存储键和反向解析。覆盖正反例、未知代码、相似前缀、到期与连续合约、同页不同品类。区分程序可匹配的格式和名录中实际存在的品种。
- [ ] **报文与字段**　从报文偏移、记录步长或报表列号复算。逐项核对总量、现量、内外盘、成交额、昨额、持仓、各档买卖价量和涨跌家数。确认复用槽位的含义，区分无数据、字段不可用和真实零值。
- [ ] **单位与精度**　追踪手、股、份、张、原币种、元、万元和合约乘数，确认只换算一次。对照原始文本和浮点精度，检查空列、科学计数法、舍入边界、大额、溢出和非有限值。
- [ ] **入口与边界**　对照协议解码、连接、统一客户端与原始对象。按影响范围核对单证券与批量、分时、分笔、各周期 K 线、报表及本地读写。检查空页、短页、截断、超量、错市场、跨页顺序和错误时是否泄露部分结果。
- [ ] **同输入回归**　同一批原始数据分别回放稳定版与当前版，逐行比较身份、条数、顺序和全部字段。验证目标品种、同市场其他品类及复用规则的其他市场。构造样本与真实样本分别统计。
- [ ] **独立校对**　按[项目验证约定](../PROJECT_RULES.md#86-独立来源交叉验证与严格限流)匹配标的、交易日、时区、时点、周期、复权、币种和量纲。报表逐行检查数据日期、空日期和前期数据，避免用下载日期代替。逐字段记录一致、差异、不可比或未验证。单证券与批量报价相符、内外盘之和等于总量均不能单独证明买卖方向。
- [ ] **交付与复查**　核对接口注释、使用文档、旧缓存、调用方重复换算及迁移说明。将版本、采集时间与频率、原始响应、来源、逐项结果及测试记录保存在 `output/`。列明新增缺陷、已修复项、已知风险和证据缺口。相同发现引用已有记录，复发、范围扩大或新证据改变判断时说明变化。

### 修改现有品类

1. 从目标对象的 `Rules` 方法找到对应字段。例如 `shBlock.Rules` 的 `rules.Day` 同时声明请求类型 `Category` 和成交量倍率 `VolumeScale`，当前取类型 4，按每手 100 股换算。日内成交量是否可用由 `IntradayFields.Volume` 单独声明。
2. 只有一个组合有差异时，在该对象的方法内取得共享构造函数返回的规则值，覆盖目标字段。例如仅调整 `hk/fund` 分钟量时，在 `hkFund.Rules` 中覆盖 `Minute.VolumeScale`。`standard.go` 和 `extended.go` 承载可复用的协议默认值，改动前须确认所有使用方都应变化。
3. 沿 [`rules.Kline(category, mode)`](../protocol/market/rules.go) 检查请求与换算。用相同输入验证目标周期，并对照其他周期、同市场其他品类和共用构造函数的其他市场。

## 市场与扩展职责

新增复用现有报文的内置市场，在 `protocol/market/` 中用一个文件实现并注册该市场的各个品类对象。`Info` 声明路由、时区和收盘时间。需要品种快照时，由 `Resolve` 返回候选市场，通用层加载快照后继续解析。内置定义和应用的 [`protocol.Register(objects...)`](unified-client.md#实现-protocolmarket) 共用注册校验。

`protocol/market` 提供当前注册的自定义市场定义标识，同一市场的各条路由共享该标识。

`lib/gbbq` 在包内解压并解析股本文件。

`lib/finance` 直接读取官方 ZIP 和 DAT。存储、增量同步、调度和估值计算由下游负责。

`lib/history` 自行解析官网历史数据包，复用 SDK 的证券代码解析、品种分类和 K 线类型。官网日线的文件布局和单位换算仅由 `lib/history` 维护，独立于行情协议及 `extend/local` 的本地读写约定。

单元测试与实现同目录。SDK 公开跨包行为放在 `tests/integration`，市场规则验收放在 `tests/acceptance`。示例独立运行，生成数据写入本仓的 `output` 目录。

## 验证

默认测试使用离线样本，覆盖行情查询、协议解析、指标计算和本地文件读写。

```sh
go test ./...
```

`go test .` 仅运行根包测试，`go test ./...` 也会运行[跨包测试](../tests/integration/README.md)。

爬虫和扩展行情的实连测试需显式启用。运行前请查看[真实数据测试约束](../PROJECT_RULES.md#85-真实数据测试授权与限流)。

```sh
TDX_SPIDER_LIVE=1 go test ./extend/spider -run '^Test(GetSinaFactor.*|NewSpiderTHS)$'
TDX_EXHQ_LIVE=1 go test . -run '^TestExLive$'
```

标准和扩展行情的历史连通性记录见[行情服务器](servers.md#历史测试记录)。

## 参考项目

- [`gotdx`](https://github.com/bensema/gotdx)
- [`mootdx`](https://github.com/mootdx/mootdx)
- [`tdx2db`](https://github.com/jing2uo/tdx2db)
- [`niexq-tdx`](https://github.com/niexqc/niexq-tdx)
