# 示例

主模块保留 5 个典型用法，直接放在 `examples/<示例名>/` 下。每个示例独立运行，客户端或服务在退出时关闭。数据库示例使用主模块内置的 storage/sqlite 包。

| 示例 | 内容 |
| --- | --- |
| [GetQuote](GetQuote/main.go) | 批量实时报价，证券代码作为位置参数传入 |
| [GetCodeAll](GetCodeAll/main.go) | 市场数量、分页或完整代码列表、沪深北股票代码 |
| [GetKline](GetKline/main.go) | 统一客户端查询沪深、港股、美股及期货 K 线，支持分页、全部历史和按日期停止 |
| [GetQFQKline](GetQFQKline/main.go) | 前后复权、复权因子、股本与换手率 |
| [pull](pull/main.go) | 日线/分钟线拉取与落库查询，默认单证券、最近一个月、串行执行 |

## 运行

查询结果写到 stdout，诊断通过 log/slog 默认写到 stderr；参数或执行失败返回非零退出码。结果输出不受日志级别影响，客户端与数据库在执行结束或返回错误时关闭。

使用 Go 1.25+，从项目根目录运行；生成的数据统一写入 `./output/`。

```sh
# 跨市场查询与批量报价
go run ./examples/GetKline -code hk.00700 -count 5
go run ./examples/GetKline -code us.AAPL -count 5
go run ./examples/GetQuote sz.000001 sh.600000

# 北交所完整代码；沪深北股票代码
go run ./examples/GetCodeAll -exchange 2 -all
go run ./examples/GetCodeAll -stocks

# 指数日线；最近 20 根 1 分钟线；向前查询到指定日期
go run ./examples/GetKline -code sh.000001
go run ./examples/GetKline -type 7 -count 20
go run ./examples/GetKline -until 20261001

# 标准股票复权
go run ./examples/GetQFQKline -code sh.600519

# 指定证券，只拉日线并写入 ./output/pull/
go run ./examples/pull -minute=false sz.000001 sh.000001

# 查看参数，不连接服务器
go run ./examples/GetKline -h

# 编译全部示例并执行离线测试，不执行 main
go test ./examples/...
```

`GetKline` 的 `-type` 使用 `protocol.TypeKline*` 数值，默认 9（日线）；`-all` 查询全部可用历史。`-until` 保留首次早于指定日期的停止记录，不能与 `-all` 同用。

一个客户端连续查询多个市场的写法见[统一 Client](../docs/unified-client.md#使用)。原 UnifiedClient 独立示例已合并到 GetKline，使用证券前缀选择市场。

`pull` 默认写入 `./output/pull/`；继续使用原示例数据目录时传入 `-dir ./output/pullv2`，已有数据不会自动搬迁。日线和分钟线至少开启一种；全市场需显式传入 `-all`，`-force` 可提前拉取，但仍按更新边界去重。拉取会更新同名数据库，配置与存储单位见 [pull 文档](../extend/pull/README.md)。

`pull -all` 会使用完整的标准证券名录。沪深北未匹配品种规则的代码仍在名录中，缺少成交量倍率时对应行情任务会报错。可显式指定要拉取的证券，或在应用的 `ListCodes` 中按所需周期和换算规则选择证券。

7727 自定义市场可通过 `go run ./examples/pull -market ./market.json demoex.Aa12` 加载。该文件对应 `protocol.MarketDef`，启动时构造并注册一次。配置字段和 SDK 用法见 [市场接入示例](../extend/pull/README.md#复用-7727-日线和分钟-k-线)。

联网结果取决于证券、交易日和服务器保留范围；真实验证遵循 [项目规则](../PROJECT_RULES.md) 的预算与限流要求。更多接口见 [统一 Client](../docs/unified-client.md)、[项目 README](../README.md) 和 [HTTP 服务](../extend/httpserver/README.md)。
