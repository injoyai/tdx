# SDK 示例

使用 Go 1.25 或更高版本，从 `tdx` 项目根目录运行。以下三个示例直接查询行情，复权和 SQLite 同步示例位于独立项目 `tdx-pull` 的 `examples/` 目录。

| 示例 | 用途 |
| --- | --- |
| [GetQuote](GetQuote/main.go) | 批量获取实时报价，证券代码作为位置参数传入 |
| [GetCodeAll](GetCodeAll/main.go) | 查询市场数量、分页或完整代码列表，以及沪深北股票代码 |
| [GetKline](GetKline/main.go) | 查询沪深、港股、美股及期货 K 线，支持分页、全部历史和按日期停止 |

## 离线检查

```sh
go run ./examples/GetKline -h
go test ./examples/...
```

前一条仅显示参数。后一条编译所有示例并运行离线测试，不执行 `main`。

## 查询行情

```sh
# 跨市场查询与批量报价
go run ./examples/GetKline -code hk.00700 -count 5
go run ./examples/GetKline -code us.AAPL -count 5
go run ./examples/GetQuote sz.000001 sh.600000

# 北交所完整代码和沪深北股票代码
go run ./examples/GetCodeAll -exchange 2 -all
go run ./examples/GetCodeAll -stocks

# 指数日线、最近 20 根 1 分钟线和按日期向前查询
go run ./examples/GetKline -code sh.000001
go run ./examples/GetKline -type 7 -count 20
go run ./examples/GetKline -until 20261001
```

`GetKline` 的 `-type` 使用 `protocol.TypeKline*` 数值，默认 9（日线）。`-all` 查询全部可用历史。`-until` 保留首次早于指定日期的停止记录，不能与 `-all` 同用。

查询结果写到标准输出，诊断信息写到标准错误。联网结果取决于证券、交易日和服务器保留范围。用一个客户端查询多个市场的写法见[统一 Client](../docs/unified-client.md#使用)。真实数据验证遵循[项目规则](../PROJECT_RULES.md)的预算与限流要求。
