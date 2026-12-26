# 官网历史日线与市场统计

导入 `github.com/injoyai/tdx/v2/lib/history`。两个包均支持 HTTPS 在线读取、完整下载和本地解析，无需行情客户端。

| 数据包 | 官网 | 查询 | 单文件解析 |
|---|---|---|---|
| `history.Days` | [沪深北日线 hsjday.zip](https://www.tdx.com.cn/article/vipdata.html) | `GetDays`、`WalkDays` | `DecodeDay(code, data)` |
| `history.Stats` | [市场统计 ScJyData_zbca.zip](https://www.tdx.com.cn/article/customdown.html) | `GetStats`、`WalkStats` | `DecodeStats(data)` |

## 在线查询

下例查询一只证券的日线，再读取同期市场统计。使用 `Open` 时，传入的上下文在查询期间须保持有效。完成后调用 `Close`。

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/injoyai/tdx/v2/lib/history"
)

func main() {
    if err := run(context.Background()); err != nil {
        log.Fatal(err)
    }
}

func run(ctx context.Context) error {
    a, err := history.Open(ctx, history.Days)
    if err != nil {
        return err
    }
    defer a.Close()
    q := history.Query{Code: "sh.600000", From: "2025-01-02", To: "2025-01-03"}
    days, err := a.GetDays(q)
    if err != nil {
        return err
    }
    for _, d := range days {
        if k := d.Kline; k != nil {
            fmt.Println(d.Code, k.Time.Format("2006-01-02"), k.Close, k.Volume, k.Amount)
        } else {
            fmt.Println(d.Code, "原始记录", *d.Raw)
        }
    }

    s, err := history.Open(ctx, history.Stats)
    if err != nil {
        return err
    }
    defer s.Close()
    return s.WalkStats(history.Query{From: q.From, To: q.To}, func(r history.Stat) error {
        if value, exists := r.Values["UP31_NUM"]; exists && value != "" {
            fmt.Println(r.Date, value)
        }
        return nil
    })
}
```

- `From`、`To` 使用 `YYYY-MM-DD`，包含两端，可单独指定。空条件匹配全部，查不到数据返回空结果。保留目录及文件中的原始顺序。
- 日线支持 SDK 的沪深北代码写法，如 `sh.600000`、`sz000001`、`bj/stock.920001`。裸码按 A 股解析。归档中非六位数字的文件保留在整包中，不进入证券查询。
- 按证券查询只读取 ZIP 目录和目标成员所在分段。日期在成员解压后筛选。查询某一天的全部证券仍需读取每只证券的文件，批量处理建议先下载再遍历。
- 市场统计只接受日期条件。全表在同一个 CSV 中，日期筛选也需要读完整个成员。`Stat.Date` 转为 `YYYY-MM-DD`。`Values` 按列名保留原文，空字符串、`"0"`、列不存在分别处理。未对指标名称及单位做推断。

## 整包下载和本地读取

```go
func readLocal(ctx context.Context, dir string) error {
    path, err := history.Download(ctx, history.Days, dir)
    if err != nil {
        return err
    }
    // 已有 ZIP 时从这里开始，OpenFile 不联网。
    a, err := history.OpenFile(path)
    if err != nil {
        return err
    }
    defer a.Close()
    return a.WalkDays(history.Query{}, func(code string, rows []history.Day) error {
        fmt.Println(code, len(rows))
        return ctx.Err()
    })
}
```

`Download` 以强 ETag 锁定版本，分段下载并验证所有 ZIP 成员的解压长度和 CRC32，成功后替换目录中的同名文件。`Open` 和 `OpenFile` 校验目录及实际读取的成员。遍历回调返回错误即停止，之前已执行的回调不会回滚。`GetDays` 和 `GetStats` 在出错时不返回部分结果。

## 日线单位

`GetDays`、`WalkDays` 和 `DecodeDay` 使用相同的换算规则。单独解析解压后的文件时，按文件名传入代码，例如 `history.DecodeDay("sh.510300", data)`。

每条 `Day` 都有证券代码 `d.Code`。`d.Kline` 和 `d.Raw` 恰有一个非空。同一证券的不同交易日可能返回不同结果，需要逐条判断。

- `d.Kline != nil` 时，用 `d.Kline.Time` 读取交易日，用 `d.Kline.Close`、`d.Kline.Volume`、`d.Kline.Amount` 读取标准行情。各字段单位见下表。
- `d.Raw != nil` 时，`d.Raw.Date` 为 `YYYYMMDD` 整数，四价、成交额、成交量和保留字段均按文件原值返回。适用于 `sh.887xxx`、`sz.1312xx`、`sz.1313xx`、`sz.1314xx` 等没有单位规则的文件，以及无法唯一判定单位的记录。单查和批量查询均保留这些记录。

用 `binary.LittleEndian` 按字段顺序写出 `*d.Raw` 可还原原始 32 字节。要保留所有品种的原始文件，请用 `Download` 保存 ZIP。

| 品种 | 开高低收 | 成交量 | 成交额 |
|---|---|---|---|
| 沪深北 A 股 | 元 | 股 | 元 |
| 沪市 B 股 | 美元 | 股 | 美元 |
| 深市 B 股 | 港元 | 股 | 港元 |
| 沪深基金 | 元 | 份 | 元 |
| 债券 | 元 | 张 | 元 |
| 债券回购 | 每百元资金的年收益，1.5 表示年化 1.5% | 按每张面额 100 元折算 | 元 |
| 交易所指数、板块指数 | 点 | 股 | 元 |

`d.Kline.Time` 为东八区零点。价格不复权，不做汇率换算。成交额保留文件的 float32 精度。

部分深市 B 股和老封闭基金在同一文件内混用两种成交量单位。解析时对每种单位分别检查，在文件的金额精度下，是否存在符合当日高低价和成交额的整数股数或份数。只有一种单位符合时才按该单位换算。两种都符合或都不符合时保留原始记录。量和额均为零时，两种单位换算结果相同，返回零成交的标准行情。

旧文件可能截去不足一组的数量。解析时会考虑这些可能的尾数，但不会把推算的尾数加回成交量。例如，旧单位每组 100 份，文件记录 5 组，判定单位时会检查 500 至 599 份，确定使用旧单位后返回 500 份。

官网文件的编码规则仅适用于本包。不要再套用 TCP 行情的手数倍率或 `local.ReadDay` 的整数分读写规则。
