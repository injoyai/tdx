package httpserver

import (
	"net/http"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

// ---- 扩展行情 ----

func (s *Server) handleExCount(w http.ResponseWriter, r *http.Request) {
	data, err := queryPool(s.exPool, r, func(c *tdx.ExConn) (any, error) {
		// 保留扩展协议全市场总数。
		return c.SendFrame(protocol.MEx.FrameCount())
	})
	respondResult(w, data, err)
}

func (s *Server) handleExInstruments(w http.ResponseWriter, r *http.Request) {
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
	data, err := queryPool(s.exPool, r, func(c *tdx.ExConn) (any, error) {
		// 保留此路由的全局分页偏移。
		return c.SendFrame(protocol.MEx.FrameInstrument(start, count))
	})
	respondResult(w, data, err)
}

func (s *Server) handleExQuoteList(w http.ResponseWriter, r *http.Request) {
	market, err := queryUint8(r, "market")
	if err != nil {
		respondErr(w, http.StatusBadRequest, err.Error())
		return
	}
	category, err := queryUint8(r, "category")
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
	data, err := queryPool(s.exPool, r, func(c *tdx.ExConn) ([]protocol.QuoteListItem, error) {
		return c.GetQuoteList(market, category, start, count)
	})
	respondResult(w, data, err)
}
