# 扩展功能与包职责

扩展包括本地文件读写和第三方数据源。同步、存储、元数据、导出和 HTTP 服务见 [tdx-pull 迁移说明](../docs/v2-migration.md#独立模块-tdx-pull)。

| 包 | 职责 | 主要入口 |
|---|---|---|
| `extend/local` | 通达信 `.day/.lc1/.lc5` 本地文件编解码 | `ReadDay`、`ReadMinute1/5`、`WriteDay`、`WriteMinute1/5` |
| `extend/spider` | 新浪、同花顺数据源及其比例复权因子 | `GetSinaFactor*`、`GetTHSDayKline*`、`Factor/Factors` |

## 本地文件

`local.Write*` 只返回字节，由调用方负责写入文件。

local.ReadDay／ReadMinute1／ReadMinute5 拒绝非完整 32 字节记录、非法日期／时分和非有限量价值；股票成交量不能整除 100 时返回错误，避免转换为整数手时丢失零股。失败不返回部分数据，截断错误可通过 errors.Is(err, io.ErrUnexpectedEOF) 判断。指数保留原始整数手，分钟价格保留 float32 来源精度。`.lc1` 只区分 14:58、14:59 的零量零额占位，保留 15:00 收盘记录。

本地写入校验日期和成交量位宽。日线年份支持 1 至 9999，分钟线支持 2004 至 2035。成交量必须非负，按文件单位换算后须能写入 32 位无符号整数。

## 第三方数据源

`spider.Factor` 是第三方比例因子，与 `protocol.Factor` 的仿射复权模型不同，不能互换。

`spider.GetTHSDayKline` 及其 Full/FactorFull 组合接口统一返回整数手成交量。同花顺数量必须是可表示的非负整数股数且能整除 100，否则报错。Full 的不复权数据通过 `KlineResp.Klines()` 适配。

同花顺地址只传六位代码。只有 `protocol.AddPrefix` 能还原请求市场的代码才会发送。例如 `000001` 对应 `sz.000001`，传入 `sh.000001` 会在请求前报错。`GetTHSDayKline` 将日期和对应价量一起按交易日升序返回。日期无效、交易日重复或价格非有限时返回错误。

`GetTHSDayKlineFull` 以不复权日线的交易日顺序排列三组数据，在东八区匹配日期并补充成交额。`GetTHSDayKlineFactorFull` 还会拒绝零值或非有限的不复权收盘价，以及溢出的计算结果。同花顺组合查询和 `GetSinaFactorFull` 遇到日期缺失或重复时返回错误，不用 0 填补。

新浪前、后复权响应若声明 `total`，其值必须与该响应的 `data` 条数一致，否则 `GetSinaFactor` 和 `GetSinaFactorFull` 返回错误。未声明 `total` 时按实际条数解析。
