package pull

import (
	"fmt"
	"strings"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

func minuteTrades(c tdx.CommonClient, code, date string, loc *time.Location) (*tdx.TradeResp, error) {
	if date == time.Now().In(loc).Format("20060102") {
		return c.GetTradeAll(code)
	}
	return c.GetHistoryTradeDay(date, code)
}

// 两种查询均取原生分钟，裁剪后再逐日执行中间件，避免触发区间外分笔请求。
func fetchMinuteRange[T tdx.CommonClient](s *Service, pool tdx.ClientPool[T], i protocol.Instrument, rules protocol.InstrumentRules, fallback *minuteFallback) ([]*model.KlineMinute, error) {
	query := i.QueryCode()
	from := s.start.Format(protocol.TimeLayout)
	before := s.end.AddDate(0, 0, 1).Format(protocol.TimeLayout)
	auction, err := rules.Auction(i.Exchange)
	if err != nil {
		return nil, err
	}
	var out []*model.KlineMinute
	err = pool.DoContext(s.Context(), func(c T) error {
		var resp *tdx.KlineResp
		var err error
		if rules.Kline(protocol.TypeKlineMinute, protocol.KlineRange).Supported {
			resp, err = c.GetKlineRange(query, s.start.Format("20060102"), s.cfg.EndAt)
		} else {
			// 同一源日期内可能跨午夜，必须读到更早日期才能结束。
			resp, err = c.GetKlineUntil(protocol.TypeKlineMinute, query, func(k tdx.Kline) bool { return k.Time < from })
		}
		if err != nil {
			return err
		}
		if resp == nil {
			return fmt.Errorf("pull: %s 分钟区间响应为空", query)
		}
		for rest := resp.List; len(rest) > 0; {
			if err := s.Context().Err(); err != nil {
				return err
			}
			date, _, _ := strings.Cut(rest[0].Time, " ")
			day := tdx.MinuteDay{Instrument: i, Rules: &rules, Date: date, LoadTrades: func() (*tdx.TradeResp, error) {
				return minuteTrades(c, query, strings.ReplaceAll(date, "-", ""), rules.MinuteLocation(protocol.Location()))
			}}
			for len(rest) > 0 {
				k := &rest[0]
				if err := model.ValidateSourceTime(k.Time, protocol.TimeLayout); err != nil {
					return err
				}
				if k.Time[:10] != date {
					break
				}
				rest = rest[1:]
				if k.Time < from || k.Time >= before {
					continue
				}
				row := minuteRow(*k)
				if auction.Start(k.Time) != k.Time {
					day.First = k
				}
				if fallback != nil || len(rules.MinuteMiddlewares) == 0 {
					out = append(out, row)
				} else {
					day.Bars = append(day.Bars, protocol.MinuteBar(*row))
				}
			}
			if fallback != nil && day.First != nil {
				// 分笔补线与拆竞价共用一次交易日查询，延后到 fill 执行。
				fallback.first[date] = *day.First
			}
			if len(day.Bars) > 0 {
				if err := day.Run(nil); err != nil {
					return err
				}
				for j := range day.Bars {
					out = append(out, (*model.KlineMinute)(&day.Bars[j]))
				}
			}
		}
		return nil
	})
	return out, err
}
