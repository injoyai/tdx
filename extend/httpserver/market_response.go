package httpserver

import (
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

// HTTP 省略报价中缺失的时间，避免将 Go 零值显示为公元 1 年。
type quoteRow struct {
	*tdx.Quote
	Standard *standardQuote
}

type standardQuote struct {
	*protocol.Quote
	Kline *quoteKline
}

type quoteKline struct {
	*protocol.Kline
	Time time.Time `json:",omitzero"`
}

func quoteData(q *tdx.Quote) quoteRow {
	row := quoteRow{Quote: q}
	if s := q.Standard; s != nil {
		row.Standard = &standardQuote{Quote: s}
		if k := s.Kline; k != nil {
			row.Standard.Kline = &quoteKline{Kline: k, Time: k.Time}
		}
	}
	return row
}
