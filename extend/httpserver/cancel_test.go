package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
)

func TestCanceledRequestsDoNotQueueOrFetch(t *testing.T) {
	canceled := context.Canceled.Error()
	for _, tc := range []struct{ path, want string }{
		{"/code/stocks", canceled},
		{"/quote?codes=sz.000001", canceled},
		{"/quote?codes=us.AAPL", canceled},
		{"/ex/count", canceled},
		{"/count?exchange=us", canceled},
		// 标准专用接口在借用连接前拒绝扩展市场。
		{"/gbbq?code=us.AAPL", "此接口仅支持标准行情连接；跨市场使用 NewClient"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := &dedupClient{}
			s := &Server{pool: handlerPool(t, c), exPool: migrationExPool(t, true)}
			held, err := s.pool.Get()
			if err != nil {
				t.Fatal(err)
			}
			ex, err := s.exPool.Get()
			if err != nil {
				s.pool.Put(held)
				t.Fatal(err)
			}
			defer func() {
				if held != nil {
					s.pool.Put(held)
					s.exPool.Put(ex)
				}
			}()
			mux := http.NewServeMux()
			s.registerRoutes(mux)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			req := httptest.NewRequest("GET", tc.path, nil).WithContext(ctx)
			done := make(chan struct{})
			w := httptest.NewRecorder()
			go func() { defer close(done); mux.ServeHTTP(w, req) }()
			select {
			case <-done:
			case <-time.After(time.Second):
				s.pool.Close()
				s.exPool.Close()
				<-done
				t.Fatal("canceled request remained queued")
			}
			if c.called != "" {
				t.Fatal("canceled request fetched", c.called)
			}
			var result Response
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || result.Code != 1 || result.Msg != tc.want {
				t.Fatal("unexpected response", w.Code, w.Body.String(), err)
			}
			// 等待取消不能使连接丢失。
			s.pool.Put(held)
			s.exPool.Put(ex)
			held = nil
			if err := s.pool.Do(func(tdx.StClient) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if count := httpData[int](t, mux, "/ex/count"); count != 5 {
				t.Fatal(count)
			}
		})
	}
}
