package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

func main() {
	if err := run(); err != nil {
		slog.Error("示例执行失败", "err", err)
		os.Exit(1)
	}
}

func run() error {
	code := flag.String("code", "sz.000001", "证券代码；指数如 sh.000001")
	category := flag.Uint("type", uint(protocol.TypeKlineDay), "周期：0=5分，1=15分，2=30分，3=60分，5=周，6=月，7=1分，9=日，10=季，11=年")
	start := flag.Uint("start", 0, "从最新端的偏移，0..65535")
	count := flag.Uint("count", 20, "单页数量，1..800")
	all := flag.Bool("all", false, "查询全部可用历史")
	until := flag.String("until", "", "向前查询到 YYYYMMDD，包含首次命中停止条件的记录")
	flag.Parse()
	if *category > 11 || *start > 65535 || *count == 0 || *count > 800 {
		return fmt.Errorf("周期或分页参数超出范围")
	}
	if *all && *until != "" {
		return fmt.Errorf("-all 与 -until 不能同时使用")
	}
	var before time.Time
	if *until != "" {
		var err error
		before, err = time.Parse("20060102", *until)
		if err != nil {
			return err
		}
	}
	c := tdx.NewClient(tdx.WithRedial(false))
	defer c.Close()

	resp, err := query(c, uint8(*category), *code, uint16(*start), uint16(*count), *all, before)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d 根，成交量使用最小单位（股票为股，期货为张）\n", resp.Instrument, resp.Count)
	for _, k := range resp.List {
		fmt.Println(k)
	}
	return nil
}

func query(c tdx.CommonClient, category uint8, code string, start, count uint16, all bool, before time.Time) (*tdx.KlineResp, error) {
	if !before.IsZero() {
		boundary := before.Format(protocol.TimeLayout)
		if !protocol.IsIntraday(category) {
			boundary = before.Format(time.DateOnly)
		}
		return c.GetKlineUntil(category, code, func(k tdx.Kline) bool { return k.Time < boundary })
	}
	if all {
		return c.GetKlineAll(category, code)
	}
	return c.GetKline(category, code, start, count)
}
