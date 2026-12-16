# 源码目录

本仓提供 `github.com/injoyai/tdx/v2` 行情 SDK。行情同步、元数据、存储、CSV 导出与 HTTP 服务已迁入[独立模块 tdx-pull](v2-migration.md#独立模块-tdx-pull)。

```text
tdx/
├── *.go                 Client、连接、拨号、连接池与共享查询
├── protocol/            协议帧、编解码及行情计算
│   └── market/          市场接口、注册表及每个市场的定义
├── extend/              扩展子包
│   ├── local/           通达信本地文件读写
│   └── spider/          第三方数据源
├── lib/gbbq/            原始股本文件下载、解压和解密
├── internal/markettest/ 市场分钟规则的测试隔离
├── tests/
│   ├── integration/     SDK 公开契约及跨包一致性测试
│   └── acceptance/      市场规则验收测试
├── examples/            独立可运行示例
├── docs/                接口、架构、迁移和维护文档
│   └── images/          文档图片
└── output/              运行与验证产物，不提交
```

## SDK 与扩展的边界

`tdx` 依赖 `protocol`。仓内的 `extend` 和独立模块 `github.com/injoyai/tdx-pull` 均通过 SDK 公开接口接入。`tdx` 和 `protocol` 必须能独立构建和使用，不得为兼容扩展增加或保留字段、方法、序列化规则、默认值或特殊分支。扩展自行负责数据兼容和迁移。

协议模型按报文定义字段和单位。标准连接在连接内保存报价 Decimal，用于协议价格校准。`protocol` 按协议口径合并分钟记录，处理原始数量、成交单数和涨跌家数。`tdx-pull` 按业务单位处理可空成交额和来源标识，并在自己的跨包测试中核对两种合并结果的四价。HTTP JSON 字段名和空值省略由 `tdx-pull/httpserver` 处理。

## 市场与品类规则

同一市场简称的对象放在一个文件中，每个“市场 + 品类”组合各自实现 [`Market`](../protocol/market/market.go)。例如 `sh` 只提供上海市场的公共信息和代码解析，实际注册的是 `shBlock{}`、`shFund{}`、`shIndex{}`、`shBond{}`、`shStock{}`、`shBShare{}`。品类键用于校验查询，路由键用于选择连接、拉取任务和存储目录。

| 品类键 | 规则入口 | 协议编号 | 拉取与存储键 |
|---|---|---|---|
| `sh/block` | [shBlock.Rules](../protocol/market/sh.go) | 1 | `sh` |
| `sh/index` | [shIndex.Rules](../protocol/market/sh.go) | 1 | `sh` |
| `hk/stock` | [hkStock.Rules](../protocol/market/hk.go) | 31 | `hk/stock` |
| `hk/fund` | [hkFund.Rules](../protocol/market/hk.go) | 49 | `hk/fund` |

- **注册**　`Info()` 返回单个对象的 `MarketSpec`。同一路由的声明必须一致。注册表用只有协议编号的 `Instrument` 调用 `Rules`，获取品类和竞价能力，汇总生成 `MarketID.Info()` 的路由和品类列表。混合名录可以声明 `SecurityOther`，例如美股的 `us/stock` 仅为路由键。
- **解析**　同一路由共用首个对象的 `Resolve`，负责校验代码、规范化并确定协议编号。目标路由按注册顺序调用 `Match`，由首个匹配对象提供规则。港股三个对象共用一张归属表。协议编号已经确定品类时，可以嵌入 `allCodes` 提供通用的 `Match` 方法。
- **查询**　[`Instrument.Rules()`](../protocol/market/instrument.go) 读取具体证券的规则。品类和竞价能力必须与注册时一致。竞价资格由 `SupportsAuction` 根据对象声明、协议、交易时段和一分钟分页能力判断，启用拆分还需配置 `SplitAuction`。沪深北对象通过 `withLunchFix()` 选择是否修正午休边界的错标时间。

### 修改现有品类

1. 从目标对象的 `Rules` 方法找到对应字段。例如 `shBlock.Rules` 的 `rules.Day` 同时声明请求类型 `Category` 和成交量倍率 `VolumeScale`，当前取类型 4，按每手 100 股换算。日内成交量是否可用由 `IntradayFields.Volume` 单独声明。
2. 只有一个组合有差异时，在该对象的方法内取得共享构造函数返回的规则值，覆盖目标字段。例如仅调整 `hk/fund` 分钟量时，在 `hkFund.Rules` 中覆盖 `Minute.VolumeScale`。`standard.go` 和 `extended.go` 承载可复用的协议默认值，改动前须确认所有使用方都应变化。
3. 沿 [`rules.Kline(category, mode)`](../protocol/market/rules.go) 检查请求与换算。用相同输入验证目标周期，并对照其他周期、同市场其他品类和共用构造函数的其他市场。

## 市场与扩展职责

新增复用现有报文的内置市场，在 `protocol/market/` 中用一个文件实现并注册该市场的各个品类对象。`Info` 声明路由与调度。需要品种快照时，由 `Resolve` 返回候选市场，通用层加载快照后继续解析。内置定义和应用的 [`protocol.Register(objects...)`](unified-client.md#实现-protocolmarket) 共用注册校验。独立模块的 `pull.Units()` 按 `protocol.Markets()` 返回的路由自动选择标准或扩展适配器。只有应用自定义拉取流程才需要 `pull.Register`。

`protocol/market` 提供当前注册的自定义市场定义标识，同一市场的各条路由共享该标识。`tdx-pull` 据此计算市场定义指纹，按路由核对数据集绑定。协议层不保留旧存储格式所需的字段。

`lib/gbbq` 在包内解压并解析股本文件。股本事件查询、行情完成标记和存储事务由独立模块实现。应用创建连接池并决定何时同步、发布快照和关闭资源。完整职责和数据契约见[独立模块文档索引](v2-migration.md#独立模块-tdx-pull)。

单元测试与实现同目录。SDK 公开跨包行为放在 `tests/integration`，市场规则验收放在 `tests/acceptance`。涉及数据库、HTTP 和拉取服务的测试在 `tdx-pull` 仓库运行。各仓示例独立运行，生成数据写入对应仓库的 `output` 目录。
