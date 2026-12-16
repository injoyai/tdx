# SDK 跨包集成测试

这些用例通过公开接口验证客户端、协议模型与本地行情文件之间的约定，运行时不访问真实行情服务器。

| 文件 | 验证内容 |
| --- | --- |
| [api_contract_test.go](api_contract_test.go) | `tdx.Kline` 和 `protocol.Quote` 的 JSON 字段名 |
| [public_api_test.go](public_api_test.go) | 统一、标准及扩展客户端的方法集，连接对外公开的字段与方法，以及 `protocol.Kline` 的涨跌幅及可用性 |
| [consistency_test.go](consistency_test.go) | 指数原始成交量、均价和本地日线文件的单位换算 |

从 `tdx` 项目根目录运行以下命令。

```sh
go test ./tests/integration
go test -race ./tests/integration
```

`go test ./...` 会包含这些用例。`go test .` 只运行根包测试。行情同步、元数据、导出和 SQLite 的跨包测试位于独立项目 `tdx-pull` 的 `tests/integration/` 目录。
