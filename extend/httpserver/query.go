package httpserver

import (
	"fmt"
	"net/http"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

func queryExchange(r *http.Request) (protocol.Exchange, error) {
	name, err := queryStr(r, "exchange")
	if err != nil {
		return 0, err
	}
	return protocol.ParseExchange(name)
}

func querySecurityCode(r *http.Request) (string, error) {
	if r.URL.Query().Has("exchange") {
		return "", fmt.Errorf("请使用 code=sh.600000 形式指定证券")
	}
	return queryStr(r, "code")
}

func queryRealtimeTradeCode(r *http.Request) (string, error) {
	if r.URL.Query().Has("date") {
		return "", fmt.Errorf("实时分笔不支持 date 参数，请使用 /trade/history 或 /trade/history/day")
	}
	return queryStr(r, "code")
}

func queryStandardCode(r *http.Request) (string, error) {
	code, err := querySecurityCode(r)
	if err != nil {
		return "", err
	}
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return "", err
	}
	if route, ok := i.Exchange.Route(); !ok || route.Protocol != protocol.ProtocolStandard {
		return "", fmt.Errorf("市场 %s 不支持此标准专用接口", i.Exchange)
	}
	return code, nil
}

// requestProtocol 保留 exchange 优先于 code 的路由顺序。
func (s *Server) requestProtocol(r *http.Request) (protocol.MarketProtocol, error) {
	kind := protocol.ProtocolStandard
	q := r.URL.Query()
	if name := q.Get("exchange"); name != "" {
		ex, err := protocol.ParseExchange(name)
		if err != nil {
			return "", err
		}
		route, ok := ex.Route()
		if !ok {
			return "", fmt.Errorf("行情市场 %d 尚未接入统一 Client", ex)
		}
		kind = route.Protocol
	} else if code := q.Get("code"); code != "" {
		var err error
		kind, err = protocol.QuoteProtocol(code)
		if err != nil {
			return "", err
		}
	}
	if !s.enabled(kind) {
		return "", fmt.Errorf("行情连接池未启用")
	}
	return kind, nil
}

func (s *Server) enabled(kind protocol.MarketProtocol) bool {
	if kind == protocol.ProtocolExtended {
		return s.exPool != nil
	}
	return s.pool != nil
}

func queryMarket[T any](s *Server, r *http.Request, kind protocol.MarketProtocol, fetch func(tdx.CommonClient) (T, error)) (T, error) {
	if kind == protocol.ProtocolExtended {
		return queryPool(s.exPool, r, func(c *tdx.ExConn) (T, error) { return fetch(c) })
	}
	return queryPool(s.pool, r, func(c tdx.StClient) (T, error) { return fetch(c) })
}

func queryPool[C tdx.CommonClient, T any](pool *tdx.Pool[C], r *http.Request, fetch func(C) (T, error)) (T, error) {
	var data T
	err := pool.DoContext(r.Context(), func(c C) error {
		var err error
		data, err = fetch(c)
		return err
	})
	return data, err
}

func (s *Server) handleMarkets(w http.ResponseWriter, r *http.Request) {
	var markets []tdx.Exchange
	for _, kind := range []protocol.MarketProtocol{protocol.ProtocolStandard, protocol.ProtocolExtended} {
		if !s.enabled(kind) {
			continue
		}
		list, err := queryMarket(s, r, kind, tdx.CommonClient.GetMarkets)
		if err != nil {
			respondErr(w, http.StatusOK, err.Error())
			return
		}
		markets = append(markets, list...)
	}
	respondOK(w, markets)
}

func (s *Server) handleKlineRange(w http.ResponseWriter, r *http.Request) {
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start, err := queryStr(r, "date")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	end, err := queryStr(r, "date2")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.KlineResp, error) {
		return c.GetKlineRange(code, start, end)
	})
}
