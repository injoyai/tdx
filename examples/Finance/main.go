// 从项目根目录运行 go run ./examples/Finance -h。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"

	"github.com/injoyai/tdx/v2/lib/finance"
)

func main() {
	if err := run(); err != nil {
		slog.Error("读取财务数据失败", "err", err)
		os.Exit(1)
	}
}

func run() error {
	var q finance.Query
	flag.StringVar(&q.Code, "code", "sh.600519", "证券代码，留空遍历全部")
	flag.StringVar(&q.Period, "period", "", "指定报告期 YYYY-MM-DD")
	flag.StringVar(&q.From, "from", "", "起始日期 YYYY-MM-DD")
	flag.StringVar(&q.To, "to", "", "结束日期 YYYY-MM-DD")
	stocks := flag.Bool("stocks", false, "查询股票包，默认查询财务包")
	file := flag.String("file", "", "读取本地 ZIP")
	online := flag.Bool("online", false, "在线按需读取")
	download := flag.Bool("download", false, "完整下载到 output/finance/ 后退出")
	flag.Parse()

	name := finance.Reports
	if *stocks {
		name = finance.Stocks
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var a *finance.Archive
	var err error
	switch {
	case *download && !*online && *file == "":
		path, err := finance.Download(ctx, name, "output/finance")
		if err != nil {
			return err
		}
		fmt.Println(path)
		return nil
	case *online && !*download && *file == "":
		a, err = finance.Open(ctx, name)
	case *file != "" && !*online && !*download:
		a, err = finance.OpenFile(*file)
	default:
		return fmt.Errorf("请选择 -file、-online 或 -download 其中一项")
	}
	if err != nil {
		return err
	}
	defer a.Close()
	if *stocks {
		return a.WalkStocks(q, func(code string, rows []finance.StockRecord) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			for _, r := range rows {
				fmt.Printf("%s %s %s%02d %s %g %g", code, r.Date, r.Series, r.Type, r.GPName(), r.Value1, r.Value2)
				if cap, ok := r.MarketCap(); ok {
					fmt.Printf(" （%g 元）", cap)
				}
				if yield, ok := r.DividendYield(); ok {
					fmt.Printf(" （%.2f%%）", yield)
				}
				fmt.Println()
			}
			return nil
		})
	}
	return a.WalkReports(q, func(period string, rows []finance.Report) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, r := range rows {
			code := r.Code
			if code == "" {
				code = r.Symbol
			}
			fmt.Printf("%s %s 公告日 %s 营业收入 %g 元 归母净利润 %g 元 原始列数 %d\n", code, period, r.Announce, r.Revenue, r.ParentNetProfit, len(r.Values))
		}
		return nil
	})
}
