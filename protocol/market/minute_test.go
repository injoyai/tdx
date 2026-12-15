package market

import (
	"errors"
	"testing"
)

func TestMinuteMiddleware(t *testing.T) {
	for _, tc := range []struct {
		steps MinuteMiddlewares
		want  string
	}{
		{nil, ""}, {MinuteMiddlewares{SplitAuction}, "split"}, {MinuteMiddlewares{TradeFallback}, "fill"},
		{MinuteMiddlewares{SplitAuction, TradeFallback}, "splitfill"},
		{MinuteMiddlewares{TradeFallback, SplitAuction}, "fillsplit"},
	} {
		var got string
		err := tc.steps.Run(&MinuteContext{}, func() error { got += "split"; return nil }, func() error { got += "fill"; return nil })
		if err != nil || got != tc.want {
			t.Fatalf("got %q want %q err=%v", got, tc.want, err)
		}
	}
	failed := errors.New("split failed")
	steps := MinuteMiddlewares{SplitAuction, TradeFallback}
	err := steps.Run(&MinuteContext{}, func() error { return failed }, func() error { t.Fatal("补线不应掩盖拆竞价失败"); return nil })
	if !errors.Is(err, failed) {
		t.Fatal(err)
	}
}

func TestMinuteFunctionOrderAndIsolation(t *testing.T) {
	enableTestMinutes(t, SplitAuction)
	i := Instrument{Exchange: ExchangeSH, Code: "600000"}
	a, _ := i.Rules()
	a.MinuteMiddlewares[0] = nil
	b, _ := i.Rules()
	if !b.MinuteMiddlewares.Has(SplitAuction) {
		t.Fatal("修改返回值影响了市场规则")
	}
	amount := 1.0
	ctx := &MinuteContext{Date: "2025-01-06", Bars: []MinuteBar{{Time: "2025-01-06 13:00", Amount: &amount}}}
	adjust := MinuteFunc(func(c *MinuteContext) error {
		c.Bars[0].Time = c.Date + " 11:30"
		*c.Bars[0].Amount += 2
		return nil
	})
	steps := MinuteMiddlewares{adjust, SplitAuction, adjust}
	err := steps.Run(ctx, func() error {
		if *ctx.Bars[0].Amount != 3 || ctx.Bars[0].Time != "2025-01-06 11:30" {
			t.Fatal(ctx.Bars)
		}
		return nil
	}, nil)
	if err != nil || *ctx.Bars[0].Amount != 5 || amount != 1 {
		t.Fatal(ctx.Bars, amount, err)
	}
}

func TestMinuteMiddlewareErrors(t *testing.T) {
	for _, steps := range []MinuteMiddlewares{
		{nil}, {MinuteFunc(nil)}, {(*MinuteFunc)(nil)}, {new(MinuteFunc)},
		{SplitAuction, SplitAuction}, {TradeFallback, TradeFallback},
		{MinuteFunc(func(c *MinuteContext) error { c.Bars = nil; return nil })},
		{MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Time = "2025-01-07 09:31"; return nil })},
		{MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Time = c.Bars[1].Time; return nil })},
		{MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Source = "trade"; return nil })},
		{TradeFallback, MinuteFunc(func(c *MinuteContext) error { c.Bars[0].Volume++; return nil })},
	} {
		ctx := &MinuteContext{Date: "2025-01-06", Bars: []MinuteBar{{Time: "2025-01-06 09:31"}, {Time: "2025-01-06 09:32"}}}
		if err := steps.Run(ctx, nil, func() error { return nil }); err == nil {
			t.Fatal("无效中间件未被拒绝", steps)
		}
	}
}
