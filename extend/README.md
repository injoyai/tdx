# 扩展功能与包职责

扩展包括本地文件读写和第三方数据源。

| 包 | 职责 | 主要入口 |
|---|---|---|
| `extend/local` | 通达信 `.day/.lc1/.lc5` 本地文件编解码 | `ReadDay`、`ReadMinute1/5`、`WriteDay`、`WriteMinute1/5` |
| `extend/spider` | 新浪、同花顺数据源及其比例复权因子 | `GetSinaFactor*`、`GetTHSDayKline*`、`Factor/Factors` |

## 本地文件

`local.Write*` 只返回字节，由调用方负责写入文件。

local.ReadDay／ReadMinute1／ReadMinute5 拒绝非完整 32 字节记录、非法日期／时分和非有限量价值。失败不返回部分数据，截断错误可通过 errors.Is(err, io.ErrUnexpectedEOF) 判断。分钟价格保留 float32 来源精度。`.lc1` 只区分 14:58、14:59 的零量零额占位，保留 15:00 收盘记录。

`Read*` 和 `Write*` 的成交量使用股、份或张，股票零股原样保留。指数、板块和中证指数文件按手存储，读取时乘 100，写入时除以 100，无法整除时返回错误。现有文件格式不变。

本地写入校验日期和成交量位宽。日线年份支持 1 至 9999，分钟线支持 2004 至 2035。成交量必须非负，按文件单位换算后须能写入 32 位无符号整数。

## 第三方数据源

`spider.Factor` 是第三方比例因子，与 `protocol.Factor` 的仿射复权模型不同，不能互换。

`spider.GetTHSDayKline` 及其 Full/FactorFull 组合接口保留原始股数。数量必须是 `int64` 范围内的非负整数。Full 的不复权数据通过 `KlineResp.Klines()` 适配。

同花顺地址只传六位代码，调用前请确认数据源返回的市场与请求一致。相同的六位代码可能对应不同证券，例如 `sz.000001` 和 `sh.000001`。

`GetTHSDayKlineFull` 按日期将不复权成交额补到前、后复权日线。`GetSinaFactorFull` 按后复权记录的日期查找前复权因子。日期缺失时对应值可能为零，请核对各组交易日、因子和成交额后再使用。
