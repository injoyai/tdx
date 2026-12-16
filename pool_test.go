package tdx

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/injoyai/ios/v2/client"
)

func TestPoolContextCancellation(t *testing.T) {
	var closed atomic.Int32
	p, err := NewPool(func() (StClient, error) { return poolTestClient(&closed), nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	held, err := p.Get()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- p.DoContext(ctx, func(StClient) error { t.Error("canceled waiter called callback"); return nil })
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled waiter did not exit")
	}
	p.Put(held)
	if err := p.DoContext(ctx, func(StClient) error { t.Error("already canceled request borrowed idle connection"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := p.Do(func(StClient) error { return nil }); err != nil {
		t.Fatal("cancellation lost connection", err)
	}
}

func TestPoolRequestViews(t *testing.T) {
	std := func(_, _ []byte) []byte { return testStandardBar(false) }
	ex := func(_, _ []byte) []byte { return testExtendedBar(20261009) }
	checkPoolView[StClient](t, respondingStConn(t, std), "sz.000001")
	checkPoolView[ExClient](t, respondingExConn(t, ex), "hk/stock.00700")
	checkPoolView[CommonClient](t, respondingExConn(t, ex), "hk/stock.00700")
	checkPoolView[Client](t, marketTestClient(t, std, ex), "sz.000001")
	checkPoolView(t, respondingStConn(t, std), "sz.000001")
	checkPoolView(t, respondingExConn(t, ex), "hk/stock.00700")
}

func checkPoolView[T CommonClient](t *testing.T, original T, code string) {
	t.Helper()
	p, err := NewPool(func() (T, error) { return original, nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var pool ClientPool[T] = p
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = pool.DoContext(ctx, func(c T) error {
		cancel()
		_, err := c.GetKlineDay(code, 0, 1)
		return err
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%T ignored request cancellation: %v", original, err)
	}
	wait, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	c, err := p.GetContext(wait)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Put(c)
	if any(c) != any(original) {
		t.Fatalf("pool returned a view instead of the original %T", original)
	}
	if r, err := c.GetKlineDay(code, 0, 1); err != nil || r.Count != 1 {
		t.Fatalf("cannot reuse %T after cancellation: %v, %v", original, r, err)
	}
}

func poolTestClient(closed *atomic.Int32) *StConn {
	c := client.New(nil)
	c.Closer.Reset()
	c.SetCloseFunc(func(error) error { closed.Add(1); return nil })
	return newStConn(&conn{native: c})
}

func TestPoolCloseAndReturn(t *testing.T) {
	for i := 0; i < 100; i++ {
		var closed atomic.Int32
		p, err := NewPool(func() (*StConn, error) { return poolTestClient(&closed), nil }, 2)
		if err != nil {
			t.Fatal(err)
		}
		borrowed, err := p.Get()
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		if closed.Load() != 1 {
			t.Fatal("idle connection was not closed", closed.Load())
		}
		p.Put(borrowed)
		if closed.Load() != 2 {
			t.Fatal("returned connection was not closed", closed.Load())
		}
		if c, err := p.Get(); err == nil || c != nil {
			t.Fatal("closed pool returned a connection")
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPoolConcurrentCloseAndReturn(t *testing.T) {
	var closed atomic.Int32
	const n = 32
	p, err := NewPool(func() (*StConn, error) { return poolTestClient(&closed), nil }, n)
	if err != nil {
		t.Fatal(err)
	}
	var clients []*StConn
	for i := 0; i < n; i++ {
		c, err := p.Get()
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, c)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func(c *StConn) { defer wg.Done(); <-start; p.Put(c) }(c)
	}
	close(start)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if closed.Load() != n {
		t.Fatalf("closed %d/%d connections", closed.Load(), n)
	}
}

func TestPoolCloseDuringDo(t *testing.T) {
	var closed atomic.Int32
	p, err := NewPool(func() (*StConn, error) { return poolTestClient(&closed), nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	entered, finish := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- p.Do(func(*StConn) error { close(entered); <-finish; return nil })
	}()
	<-entered
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if closed.Load() != 0 {
		t.Fatal("borrowed connection closed before callback ended")
	}
	close(finish)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Do did not finish after pool was closed")
	}
	if closed.Load() != 1 {
		t.Fatal("borrowed connection leaked")
	}
}

func TestPoolDialFailureClosesExistingClients(t *testing.T) {
	var closed atomic.Int32
	want := errors.New("dial failed")
	calls := 0
	p, err := NewPool(func() (*StConn, error) {
		calls++
		if calls == 2 {
			return nil, want
		}
		return poolTestClient(&closed), nil
	}, 2)
	if p != nil || !errors.Is(err, want) {
		t.Fatal(p, err)
	}
	if closed.Load() != 1 {
		t.Fatal("successful dial leaked after initialization failed")
	}
}

func TestPoolRejectsNilClientAndClosesExisting(t *testing.T) {
	for _, empty := range []CommonClient{nil, (*StConn)(nil), (*ExConn)(nil), (*MarketClient)(nil)} {
		var closed atomic.Int32
		calls := 0
		p, err := NewPool(func() (CommonClient, error) {
			calls++
			if calls == 2 {
				return empty, nil
			}
			return poolTestClient(&closed), nil
		}, 2)
		if p != nil || err == nil || closed.Load() != 1 {
			t.Fatal("nil factory result was accepted or initialization leaked", p, err, closed.Load())
		}
	}
}
