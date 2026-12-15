package httpserver

import (
	"net/http"
	"strings"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

func respond[T any](s *Server, w http.ResponseWriter, r *http.Request, fetch func(tdx.CommonClient) (T, error)) {
	kind, err := s.requestProtocol(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := queryMarket(s, r, kind, fetch)
	respondResult(w, data, err)
}

func respondStandard[T any](s *Server, w http.ResponseWriter, r *http.Request, fetch func(tdx.StClient) (T, error)) {
	kind, err := s.requestProtocol(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if kind == protocol.ProtocolExtended {
		respondErr(w, http.StatusOK, "此接口仅支持标准行情连接；跨市场使用 NewClient")
		return
	}
	data, err := queryPool(s.pool, r, fetch)
	respondResult(w, data, err)
}

func respondResult(w http.ResponseWriter, data any, err error) {
	if err != nil {
		respondErr(w, http.StatusOK, err.Error())
		return
	}
	respondOK(w, data)
}

// ---- 代码/数量 ----

func (s *Server) handleCount(w http.ResponseWriter, r *http.Request) {
	ex, err := queryExchange(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (int, error) { return c.GetCount(ex) })
}

func (s *Server) handleCode(w http.ResponseWriter, r *http.Request) {
	ex, err := queryExchange(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start, err := queryUint32(r, "start")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := queryUint16(r, "count")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.CodeResp, error) { return c.GetCode(ex, start, count) })
}

func (s *Server) handleCodeAll(w http.ResponseWriter, r *http.Request) {
	ex, err := queryExchange(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.CodeResp, error) { return c.GetCodeAll(ex) })
}

func (s *Server) handleStockCodeAll(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetStockCodeAll)
}

func (s *Server) handleETFCodeAll(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetETFCodeAll)
}

func (s *Server) handleIndexCodeAll(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetIndexCodeAll)
}

// ---- 行情/财务 ----

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	codesStr, err := queryStr(r, "codes")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	codes := strings.Split(codesStr, ",")
	var groups [2][]string
	var positions [2][]int
	for pos, code := range codes {
		kind, err := protocol.QuoteProtocol(code)
		if err != nil {
			respondErr(w, http.StatusBadRequest, err.Error())
			return
		}
		group := 0
		if kind == protocol.ProtocolExtended {
			group = 1
		}
		groups[group] = append(groups[group], code)
		positions[group] = append(positions[group], pos)
	}
	resp := make([]quoteRow, len(codes))
	for group, batch := range groups {
		if len(batch) == 0 {
			continue
		}
		kind := protocol.ProtocolStandard
		if group == 1 {
			kind = protocol.ProtocolExtended
		}
		if !s.enabled(kind) {
			respondErr(w, http.StatusBadRequest, "行情连接池未启用")
			return
		}
		quotes, err := queryMarket(s, r, kind, func(c tdx.CommonClient) ([]tdx.Quote, error) {
			return c.GetQuote(batch...)
		})
		if err != nil {
			respondErr(w, http.StatusOK, err.Error())
			return
		}
		if len(quotes) != len(batch) {
			respondErr(w, http.StatusOK, "报价数量与请求不一致")
			return
		}
		for i := range quotes {
			resp[positions[group][i]] = quoteData(&quotes[i])
		}
	}
	respondOK(w, resp)
}

func (s *Server) handleCallAuction(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("date") {
		respondErr(w, http.StatusBadRequest, "集合竞价快照不支持 date 参数")
		return
	}
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) (*protocol.CallAuctionResp, error) {
		return c.GetCallAuction(code)
	})
}

func (s *Server) handleGbbq(w http.ResponseWriter, r *http.Request) {
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) (*protocol.GbbqResp, error) {
		return c.GetGbbq(code)
	})
}

func (s *Server) handleFinanceInfo(w http.ResponseWriter, r *http.Request) {
	code, err := querySecurityCode(r)
	if err == nil {
		_, err = protocol.MFinance.ParseInstrument(code)
	}
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) (*protocol.FinanceInfo, error) {
		return c.GetFinanceInfo(code)
	})
}

func (s *Server) handleCompanyCategory(w http.ResponseWriter, r *http.Request) {
	code, err := queryStandardCode(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) ([]protocol.CompanyCategory, error) {
		return c.GetCompanyCategory(code)
	})
}

func (s *Server) handleCompanyContent(w http.ResponseWriter, r *http.Request) {
	code, err := queryStandardCode(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	filename, err := queryStr(r, "filename")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start, err := queryUint32(r, "start")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	length, err := queryUint32(r, "length")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) (string, error) {
		return c.GetCompanyContent(code, filename, start, length)
	})
}

// ---- 分时/成交 ----

func (s *Server) handleMinute(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("date") {
		respondErr(w, http.StatusBadRequest, "实时分时不支持 date 参数，请使用 /minute/history")
		return
	}
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.MinuteResp, error) { return c.GetMinute(code) })
}

func (s *Server) handleHistoryMinute(w http.ResponseWriter, r *http.Request) {
	date, err := queryStr(r, "date")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.MinuteResp, error) { return c.GetHistoryMinute(date, code) })
}

func (s *Server) handleTrade(w http.ResponseWriter, r *http.Request) {
	code, err := queryRealtimeTradeCode(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start, err := queryUint16(r, "start")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := queryUint16(r, "count")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.TradeResp, error) { return c.GetTrade(code, start, count) })
}

func (s *Server) handleTradeAll(w http.ResponseWriter, r *http.Request) {
	code, err := queryRealtimeTradeCode(r)
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.TradeResp, error) { return c.GetTradeAll(code) })
}

func (s *Server) handleHistoryTrade(w http.ResponseWriter, r *http.Request) {
	date, err := queryStr(r, "date")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start, err := queryUint16(r, "start")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := queryUint16(r, "count")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.TradeResp, error) { return c.GetHistoryTrade(date, code, start, count) })
}

func (s *Server) handleHistoryTradeDay(w http.ResponseWriter, r *http.Request) {
	date, err := queryStr(r, "date")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code, err := queryStr(r, "code")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respond(s, w, r, func(c tdx.CommonClient) (*tdx.TradeResp, error) { return c.GetHistoryTradeDay(date, code) })
}

func (s *Server) handleKline(w http.ResponseWriter, r *http.Request) {
	typ, err := queryUint8(r, "type")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.klineHandler(typ, false)(w, r)
}

func (s *Server) handleKlineAll(w http.ResponseWriter, r *http.Request) {
	typ, err := queryUint8(r, "type")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.klineHandler(typ, true)(w, r)
}

func (s *Server) klineHandler(typ uint8, all bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, err := queryStr(r, "code")
		if err != nil {
			respondErr(w, http.StatusBadRequest, err.Error())
			return
		}
		var start, count uint16
		if !all {
			start, err = queryUint16(r, "start")
			if err != nil {
				respondErr(w, http.StatusBadRequest, err.Error())
				return
			}
			count, err = queryUint16(r, "count")
			if err != nil {
				respondErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		respond(s, w, r, func(c tdx.CommonClient) (*tdx.KlineResp, error) {
			if all {
				return c.GetKlineAll(typ, code)
			}
			return c.GetKline(typ, code, start, count)
		})
	}
}

// ---- 板块/报表 ----

func (s *Server) handleBlockData(w http.ResponseWriter, r *http.Request) {
	file, err := queryStr(r, "file")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) ([]*protocol.Block, error) {
		return c.GetBlockData(file)
	})
}

func (s *Server) handleBlockDataWithIndex(w http.ResponseWriter, r *http.Request) {
	file, err := queryStr(r, "file")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) ([]*protocol.Block, error) {
		return c.GetBlockDataWithIndex(file)
	})
}

func (s *Server) handleBlockFileRaw(w http.ResponseWriter, r *http.Request) {
	file, err := queryStr(r, "file")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) ([]byte, error) {
		return c.GetBlockFileRaw(file)
	})
}

func (s *Server) handleReportFile(w http.ResponseWriter, r *http.Request) {
	file, err := queryStr(r, "file")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	respondStandard(s, w, r, func(c tdx.StClient) ([]byte, error) {
		return c.GetReportFile(file)
	})
}

func (s *Server) handleZHBFiles(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetZHBFiles)
}

func (s *Server) handleTdxZs(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetTdxZs)
}

func (s *Server) handleTdxBk(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetTdxBk)
}

func (s *Server) handleTdxStat(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetTdxStat)
}

func (s *Server) handleTdxStat2(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetTdxStat2)
}

func (s *Server) handleTdxXgsg(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetXgsg)
}

func (s *Server) handleTdxHy(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetTdxHy)
}

func (s *Server) handleSpBlock(w http.ResponseWriter, r *http.Request) {
	respondStandard(s, w, r, tdx.StClient.GetSpBlock)
}
