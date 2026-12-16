# 源码目录

本项目以 tdx 行情 SDK 为主体。根包保留客户端、连接、拨号、连接池及共享查询；基于 SDK 的同步、查询工具、存储与 HTTP 服务集中在 extend。

```text
tdx/
├── *.go                 Client、连接、拨号、连接池与共享查询
├── protocol/            协议帧、编解码及行情计算
│   └── market/          市场接口、注册表及每个市场的定义
├── extend/              基于 tdx SDK 的扩展能力
│   ├── model/           扩展共享业务记录、快照与输入校验
│   ├── metadata/        证券、股本、历史日历的内存查询
│   │   └── httpclient/  可选的元数据 HTTP 获取与刷新
│   ├── pull/            元数据获取与行情同步、历史分笔下载
│   ├── storage/         行情 BarStore 和事务契约
│   │   ├── storagetest/ 可被外部适配器调用的契约测试
│   │   └── sqlite/      SQLite/XORM 实现、表模型及文件布局
│   ├── export/          CSV 导出
│   ├── local/           通达信本地文件读写
│   ├── spider/          第三方数据源
│   └── httpserver/      行情与元数据 HTTP 服务
├── lib/                 文件解密、定时器、ZIP 工具
├── internal/testutil/   仅供测试复用的存储替身
├── tests/integration/   跨包契约和数据一致性测试
├── examples/            独立可运行示例
├── docs/                接口、架构、迁移和维护文档
│   └── images/          文档图片
└── output/              运行与验证产物，不提交
```

## SDK 与扩展的边界

依赖方向为 `extend` → `tdx` → `protocol`，扩展也可以直接使用 `protocol`。移除 `extend` 后，`tdx` 和 `protocol` 必须仍能独立构建和使用。两者都不得为兼容 `extend` 增加或保留字段、方法、序列化规则、默认值或特殊分支。扩展自行适配 SDK 的公开契约，并负责自身数据的兼容和迁移。

协议模型按报文定义字段和单位。标准连接在连接内保存报价 Decimal，用于协议价格校准。HTTP 的 JSON 字段名和空值省略由 `extend/httpserver` 处理。分钟合并时，`protocol` 处理原始数量、成交单数和涨跌家数，`extend/pull` 处理业务数量、可空成交额和来源标识。两层对同一组分钟的开高低收应一致，由跨包测试核对。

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

新增复用现有报文的内置市场，在 `protocol/market/` 中用一个文件实现并注册该市场的各个品类对象。`Info` 声明路由与调度。需要品种快照时，由 `Resolve` 返回候选市场，通用层加载快照后继续解析。内置定义和应用的 [`protocol.Register(objects...)`](unified-client.md#实现-protocolmarket) 共用注册校验。[`pull.Units()`](../extend/pull/unit.go) 按 `protocol.Markets()` 返回的路由自动选择标准或扩展适配器。只有应用自定义拉取流程才需要 `pull.Register`。

`protocol/market` 提供当前注册的自定义市场定义标识，同一市场的各条路由共享该标识。`extend/pull` 据此计算市场定义指纹，按路由核对数据集绑定。协议层不保留旧存储格式所需的字段。

扩展内部，pull 通过标准和扩展连接池分别借用 `tdx.StClient` 和 `tdx.ExClient` 获取数据，元数据直接返回快照，行情通过 storage.BarStore 提交，model 提供共享记录与校验。metadata 直接查询内存数据，不依赖 pull、storage 或 HTTP 客户端。metadata/httpclient 是独立子包，显式请求后返回完整查询快照；调度和快照发布由应用负责，客户端不持有后台任务，不需要 Close。导入 metadata 不会引入该子包。

单元测试与实现同目录；公开跨包行为放在 tests/integration，测试替身放在 internal/testutil。示例独立运行，生成数据统一写入 output。

storage/sqlite 的 bars.go、coverage.go、empty_scan.go 分别负责行情、覆盖和空扫描记录，format.go 校验磁盘源时间格式。源码文件名不定义数据库表名或资源归属；当前磁盘布局为 source-time-v2，旧格式隔离见存储说明。

lib/gbbq 保留原始股本文件下载、解密和解析，与 metadata.Gbbq 的事件查询职责不同。lib/update 只提供定时工具；行情完成标记由 storage.BarStore 定义、pull 使用，不承担统一管理或隐式启动任务。

目录变更后的导入对应关系见 [迁移指南](v2-migration.md)，完整数据职责和生命周期见 [数据架构](data-architecture.md)。
