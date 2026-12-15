package pull

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

type contextStClient struct {
	metadataClient
	ctx   context.Context
	views []*contextStClient
}

func (c *contextStClient) WithContext(ctx context.Context) tdx.StClient {
	view := &contextStClient{ctx: ctx}
	c.views = append(c.views, view)
	return view
}

type contextExClient struct {
	discoveryClient
	ctx   context.Context
	views []*contextExClient
	calls int
}

func (c *contextExClient) WithContext(ctx context.Context) tdx.ExClient {
	view := &contextExClient{ctx: ctx}
	c.views = append(c.views, view)
	return view
}

func (c *contextExClient) GetInstruments() ([]protocol.ExInstrument, error) {
	c.calls++
	return c.discoveryClient.GetInstruments()
}

func TestPoolBindsEachRequestOnce(t *testing.T) {
	st, ex := &contextStClient{}, &contextExClient{}
	s, err := New(&Config{Pool: testPool[tdx.StClient](t, st), ExPool: testPool[tdx.ExClient](t, ex)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	if _, err := s.FetchWorkdays(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchInstruments(ctx, s.ExPool()); err != nil {
		t.Fatal(err)
	}
	if len(st.views) != 1 || len(ex.views) != 1 {
		t.Fatalf("unexpected view counts: standard=%d extended=%d", len(st.views), len(ex.views))
	}
	if v := st.views[0]; st.ctx != nil || st.calls != 0 || v.ctx != ctx || v.calls != 1 || len(v.views) != 0 {
		t.Fatalf("expected one calendar query on the request view: original=%+v view=%+v", st, v)
	}
	if v := ex.views[0]; ex.ctx != nil || ex.calls != 0 || v.ctx != ctx || v.calls != 1 || len(v.views) != 0 {
		t.Fatalf("expected one instrument query on the request view: original=%+v view=%+v", ex, v)
	}
}

type cancelAfterFetchClient struct {
	*unifiedClient
	cancel context.CancelFunc
}

func (c *cancelAfterFetchClient) GetKlineUntil(category uint8, code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	rows, err := c.unifiedClient.GetKlineUntil(category, code, stop)
	c.cancel()
	return rows, err
}

func (c *cancelAfterFetchClient) GetKlineMinuteUntil(code string, stop func(tdx.Kline) bool) (*tdx.KlineResp, error) {
	return c.GetKlineUntil(protocol.TypeKlineMinute, code, stop)
}

func TestCanceledFetchDoesNotSaveBarsOrCompletion(t *testing.T) {
	for _, minute := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		c := &cancelAfterFetchClient{unifiedClient: &unifiedClient{}, cancel: cancel}
		pool, err := tdx.NewPool(func() (tdx.StClient, error) { return c, nil }, 1)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		store := testStore(t.TempDir())
		s, err := New(&Config{Store: store, Codes: []string{"sz.000001"}, StartAt: "20260101",
			Day: !minute, Minute: minute, Pool: pool, Retry: 1})
		if err != nil {
			cancel()
			pool.Close()
			t.Fatal(err)
		}
		err = s.UpdateContext(ctx, true)
		cancel()
		s.Close()
		pool.Close()
		if !errors.Is(err, context.Canceled) {
			t.Fatal("canceled fetch reported success", minute, err)
		}
		code := model.Code{Market: protocol.MarketSZ, Code: "sz000001"}
		days, err := store.QueryDay(code, "", "")
		if err != nil || len(days) != 0 {
			t.Fatal("canceled fetch saved days", days, err)
		}
		minutes, err := store.QueryMinute(code, "", "")
		if err != nil || len(minutes) != 0 {
			t.Fatal("canceled fetch saved minutes", minutes, err)
		}
		if len(store.Marks.Marks) != 0 {
			t.Fatal("canceled fetch marked complete")
		}
	}
}

type waitingPool[T tdx.CommonClient] struct {
	*tdx.Pool[T]
	entered chan struct{}
	once    sync.Once
}

func (p *waitingPool[T]) DoContext(ctx context.Context, fn func(T) error) error {
	p.once.Do(func() { close(p.entered) })
	return p.Pool.DoContext(ctx, fn)
}

func occupiedPool[T tdx.CommonClient](t *testing.T, c T, entered chan struct{}) (*waitingPool[T], func()) {
	t.Helper()
	pool := testPool(t, c)
	held, err := pool.Get()
	if err != nil {
		t.Fatal(err)
	}
	return &waitingPool[T]{Pool: pool, entered: entered}, sync.OnceFunc(func() { pool.Put(held) })
}

func TestUpdateCancellationWhileWaitingForPool(t *testing.T) {
	for _, code := range []string{"sz.000001", "us.AAPL", "sh.880001"} {
		t.Run(code, func(t *testing.T) {
			cfg := Config{Store: testStore(t.TempDir()), Codes: []string{code}, Day: true, Retry: 1}
			entered := make(chan struct{})
			var unblock func()
			kind, err := protocol.QuoteProtocol(code)
			if err != nil {
				t.Fatal(err)
			}
			if kind == protocol.ProtocolExtended {
				cfg.ExPool, unblock = occupiedPool[tdx.ExClient](t, &unifiedClient{}, entered)
			} else {
				cfg.Pool, unblock = occupiedPool[tdx.StClient](t, &unifiedClient{}, entered)
			}
			defer unblock()
			s, err := New(&cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- s.UpdateContext(ctx, true) }()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("update did not wait for a connection")
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatal("cancellation was not returned", err)
				}
			case <-time.After(100 * time.Millisecond):
				unblock()
				<-done
				t.Fatal("canceled update remained blocked waiting for a connection")
			}
		})
	}
}
