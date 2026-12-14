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

// requestPool 使用查询的交易所选择连接池；标准专用接口仍由各 handler 校验。
func (s *Server) requestPool(r *http.Request) (*tdx.Pool, error) {
	kind := protocol.ProtocolStandard
	if name := r.URL.Query().Get("exchange"); name != "" {
		ex, err := protocol.ParseExchange(name)
		if err != nil {
			return nil, err
		}
		route, ok := ex.Route()
		if !ok {
			return nil, fmt.Errorf("行情市场 %d 尚未接入统一 Client", ex)
		}
		kind = route.Protocol
	} else if code := r.URL.Query().Get("code"); code != "" {
		var err error
		kind, err = protocol.QuoteProtocol(code)
		if err != nil {
			return nil, err
		}
	}
	pool := s.pool
	if kind == protocol.ProtocolExtended {
		pool = s.exPool
	}
	if pool == nil {
		return nil, fmt.Errorf("行情连接池未启用")
	}
	return pool, nil
}

func (s *Server) handleMarkets(w http.ResponseWriter, r *http.Request) {
	var markets []tdx.Exchange
	for _, pool := range []*tdx.Pool{s.pool, s.exPool} {
		if pool == nil {
			continue
		}
		err := pool.DoContext(r.Context(), func(c tdx.Client) error {
			list, err := c.GetMarkets()
			if err == nil {
				markets = append(markets, list...)
			}
			return err
		})
		if err != nil {
			respondErr(w, http.StatusOK, err.Error())
			return
		}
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
	respond(s, w, r, func(c tdx.Client) (*tdx.KlineResp, error) {
		return c.GetKlineRange(code, start, end)
	})
}
