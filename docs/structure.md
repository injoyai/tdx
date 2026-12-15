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

## 市场与扩展职责

内置逻辑市场分别在 `protocol/market/` 中实现 `Market`。`Info` 直接返回登记资料、协议路由与调度，`Resolve` 直接处理代码和协议市场归属，`Rules` 直接返回证券规则并复用公共协议默认值。内置定义和应用的 `protocol.Register(m)` 共用注册校验。pull 按每条已注册路由的协议类型选用自身的标准或扩展适配器。通用层按接口读取市场行为，港股三条协议路由在 `hk.go` 中声明。需要品种快照时，由 `Resolve` 返回候选市场，通用层加载快照后继续解析。

`protocol/market` 提供当前注册的自定义市场定义标识，同一市场的各条路由共享该标识。`extend/pull` 据此计算市场定义指纹，按路由核对数据集绑定。协议层不保留旧存储格式所需的字段。

扩展内部，pull 通过标准和扩展连接池分别借用 `tdx.StClient` 和 `tdx.ExClient` 获取数据，元数据直接返回快照，行情通过 storage.BarStore 提交，model 提供共享记录与校验。metadata 直接查询内存数据，不依赖 pull、storage 或 HTTP 客户端。metadata/httpclient 是独立子包，显式请求后返回完整查询快照；调度和快照发布由应用负责，客户端不持有后台任务，不需要 Close。导入 metadata 不会引入该子包。

单元测试与实现同目录；公开跨包行为放在 tests/integration，测试替身放在 internal/testutil。示例独立运行，生成数据统一写入 output。

storage/sqlite 的 bars.go、coverage.go、empty_scan.go 分别负责行情、覆盖和空扫描记录，format.go 校验磁盘源时间格式。源码文件名不定义数据库表名或资源归属；当前磁盘布局为 source-time-v2，旧格式隔离见存储说明。

lib/gbbq 保留原始股本文件下载、解密和解析，与 metadata.Gbbq 的事件查询职责不同。lib/update 只提供定时工具；行情完成标记由 storage.BarStore 定义、pull 使用，不承担统一管理或隐式启动任务。

目录变更后的导入对应关系见 [迁移指南](v2-migration.md)，完整数据职责和生命周期见 [数据架构](data-architecture.md)。
