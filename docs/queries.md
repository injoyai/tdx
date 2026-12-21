# 行情与盘后数据查询示例

以下函数复用[快速开始](../README.md#快速开始)中的客户端 `c`。按需导入 `fmt`、`github.com/injoyai/tdx/v2` 和 `github.com/injoyai/tdx/v2/protocol`。例如，在 `main` 中用 `if err := printCompany(c, "sh.600000"); err != nil { panic(err) }` 查询公司资料。

## 扩展行情

查询港股、美股和期货时，可以继续使用 `tdx.NewClient()`。只使用扩展行情时，也可以用 `tdx.DialExDefault()` 建连，检查错误后用 `defer ex.Close()` 释放连接。以下函数两种客户端都能使用。

```go
func printHongKong(c tdx.CommonClient) error {
	const code = "hk.00700"
	quotes, err := c.GetQuote(code)
	if err != nil {
		return err
	}
	for _, q := range quotes {
		fmt.Println(q.Instrument, q.Price, q.Bid, q.Ask)
	}
	bars, err := c.GetKline(protocol.TypeKlineDay, code, 0, 20)
	if err != nil {
		return err
	}
	for _, k := range bars.List {
		fmt.Println(k.Time, k.Close)
	}
	return nil
}
```

| 需求 | 调用 |
|---|---|
| 市场列表 | `c.GetMarkets()` |
| 港股主板品种数量、代码分页 | `c.GetCount(protocol.ExchangeHK)`、`c.GetCode(protocol.ExchangeHK, 0, 100)` |
| 最近 30 笔成交 | `c.GetTrade("hk.00700", 0, 30)` |
| 指定日期范围的一分钟线，含首尾两日 | `c.GetKlineRange("hk.00700", "20261008", "20261009")` |

扩展市场的数量和代码查询每次都要扫描完整品种表。需要多个市场的代码时，可以调用一次 [GetInstruments](unified-client.md#扩展品种发现)，在应用中筛选和复用结果。

## 板块与指数成分

| 需求 | 调用 |
|---|---|
| 概念板块成分 | `c.GetBlockData(protocol.BlockFileGN)` |
| 地域和风格板块成分 | `c.GetBlockData(protocol.BlockFileFG)` |
| 沪深 300 等指数成分 | `c.GetBlockData(protocol.BlockFileZS)` |
| 中证 2000、中证 1000、中证 500、中证 A500、国证 2000 等大型指数成分 | `c.GetSpBlock()` |

普通板块文件 `block_*.dat` 每个板块最多存放 400 个成分，较大的指数另存于 `spblock.dat`。两种结果的 `Codes` 都是七位字符串，首位标识市场（0 深、1 沪、2 京），后六位是证券代码。

```go
func printBlocks(c tdx.StClient) error {
	blocks, err := c.GetBlockDataWithIndex(protocol.BlockFileGN)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		fmt.Println(b.Name, b.Index, b.Type, len(b.Codes))
	}

	sp, err := c.GetSpBlock()
	if err != nil {
		return err
	}
	if b := protocol.SpBlockByName(sp, "中证2000"); b != nil {
		fmt.Println(b.Name, len(b.Codes))
	}
	return nil
}
```

成分文件不含板块指数代码。`GetBlockDataWithIndex` 额外下载 `zhb.zip`，按名称匹配 `tdxzs.cfg`，必要时通过 `tdxbk.cfg` 把简称转换为全称。匹配不到时 `Index` 为空。只需成分时用 `GetBlockData`。

## 股本变迁与复权

用同一只股票的除权除息事件和未复权日线计算因子。前复权和后复权都会生成新切片，价格四舍五入到分，成交量和成交额保持不变。计算公式和样本对照见[复权算法](gbbq_除权除息与复权算法.md)。

```go
func adjustedDays(c tdx.StClient, code string) (protocol.Klines, protocol.Klines, error) {
	gb, err := c.GetGbbq(code)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.GetKlineDayAll(code)
	if err != nil {
		return nil, nil, err
	}
	ks, err := resp.Klines()
	if err != nil {
		return nil, nil, err
	}

	var events protocol.XRXDs
	for _, row := range gb.List {
		if row.IsXRXD() {
			events = append(events, row.XRXD())
		}
	}
	fs := events.Pre(ks).Factors()
	return protocol.ApplyQFQ(ks, fs), protocol.ApplyHFQ(ks, fs), nil
}
```

`resp.Klines()` 将标准行情的成交量转换为整数手。股数不能被 100 整除时会返回错误，详见[数量换算](unified-client.md#指标与本地文件的量单位适配)。

### 原始股本文件

处理原始股本文件时，导入 `github.com/injoyai/tdx/v2/lib/gbbq`，调用 `gbbq.DownloadAndDecode(dir)` 下载、解压并解密。已有解压后的文件时，将文件内容传给 `gbbq.Decode`。查询证券股本事件请用 `Client.GetGbbq`。

`gbbq.Download(dir)` 和 `gbbq.DownloadAndDecode(dir)` 在替换缓存前检查 ZIP 根目录的 `gbbq` 文件和所有目标路径。解压、解码失败或目标路径冲突时保留原缓存。替换已有普通文件时沿用其权限。替换中途失败时会尝试恢复已改动的文件，若恢复也失败则保留备份并返回错误。

## 财务与公司资料

`GetFinanceInfo` 可查流通股本、总股本、股东户数和净利润等字段。读取 F10 资料时，先获取目录，再用所选条目的文件名、起始位置和长度读取正文。

```go
func printCompany(c tdx.StClient, code string) error {
	fi, err := c.GetFinanceInfo(code)
	if err != nil {
		return err
	}
	fmt.Println(fi.LiuTongGuBen, fi.ZongGuBen, fi.GuDongRenShu, fi.JingLiRun)

	cats, err := c.GetCompanyCategory(code)
	if err != nil {
		return err
	}
	if len(cats) == 0 {
		return nil
	}
	cat := cats[0]
	content, err := c.GetCompanyContent(code, cat.Filename, cat.Start, cat.Length)
	if err != nil {
		return err
	}
	fmt.Println(content)
	return nil
}
```

查询全市场行业归属用 `c.GetTdxHy()`。返回记录的 `TdxHy` 和 `SwHy` 分别表示通达信行业和申万行业。

## 盘后报表与个股统计

| 需求 | 调用 |
|---|---|
| 下载原始报表包 | `c.GetReportFile("zhb.zip")` |
| 下载并解压，按文件名读取原始字节 | `c.GetZHBFiles()` |
| 板块名称与指数代码、概念简称与全称 | `c.GetTdxZs()`、`c.GetTdxBk()` |
| 个股统计、资金流向与板块归属 | `c.GetTdxStat()`、`c.GetTdxStat2()` |
| 新股申购 | `c.GetXgsg()` |

报表包通过报表文件协议（`0x06B9`）分块下载，文件数量随数据源更新。个股统计的 `Fields` 保留原始列。部分字段仅在 10 只大市值股票上做过对照，具体范围和偏差见[字段说明](../protocol/model_stat.go)。

```go
func printStats(c tdx.StClient) error {
	stats, err := c.GetTdxStat()
	if err != nil {
		return err
	}
	flows, err := c.GetTdxStat2()
	if err != nil {
		return err
	}
	blocks := protocol.StockBlockIndex(flows)
	for _, s := range stats {
		fmt.Println(s.Code, blocks[s.Code], s.PETTM, s.PEStatic, s.DivYield,
			s.TrendDays, s.Chg5, s.Chg20, s.ChgYTD)
	}

	issues, err := c.GetXgsg()
	if err != nil {
		return err
	}
	for _, x := range issues {
		fmt.Println(x.Code, x.Name, x.Date, x.IssuePrice)
	}
	return nil
}
```
