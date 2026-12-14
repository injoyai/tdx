package pull

import (
	"fmt"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// stdUnit 标准行情(7709)市场的基础实现：直接使用连接池和元数据缓存。
// 负责原始行情适配与增量边界，分页结果通过 Service 存储。
type stdUnit struct {
	name protocol.MarketID // 市场标识（protocol.MarketID 枚举）
}

func (u *stdUnit) Name() string { return u.name.String() }

func (u *stdUnit) Identity() string { return u.name.Identity() }

// Codes 从同一份标准代码元数据筛选新增的国内品种。
func (u *stdUnit) Codes(s *Service) ([]model.Code, error) {
	list, err := s.DiscoverCodes()
	if err != nil {
		return nil, err
	}
	out := []model.Code{}
	for _, code := range list {
		if code.Market == u.name {
			out = append(out, code)
		}
	}
	if u.name.DiscoversBlocks() {
		blocks, err := u.blockCodes(s)
		if err != nil {
			return nil, err
		}
		out = append(out, blocks...)
	}
	return out, nil
}

func (u *stdUnit) pool(s *Service) (tdx.ClientPool, error) {
	p := s.Pool()
	if p == nil {
		return nil, fmt.Errorf("pull: 市场 %s 需要配置 Pool（标准行情7709连接池）", u.name)
	}
	return p, nil
}

func (u *stdUnit) dayUntil(c tdx.Client, code, from string) ([]tdx.Kline, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return nil, err
	}
	info, ok := i.Rules()
	if !ok {
		return nil, fmt.Errorf("pull: 市场 %s 没有 K 线配置", u.name)
	}
	resp, err := c.GetKlineUntil(info.Day.Category, code, func(k tdx.Kline) bool { return k.Time <= from })
	if err != nil {
		return nil, err
	}
	return resp.List, nil
}

func (u *stdUnit) minUntil(c tdx.Client, code string, from string) ([]tdx.Kline, error) {
	resp, err := c.GetKlineMinuteUntil(code, func(k tdx.Kline) bool { return k.Time <= from })
	if err != nil {
		return nil, err
	}
	return resp.List, nil
}

// ---- FetchDay 通用实现：仅保存原始行情 ----

func (u *stdUnit) FetchDay(s *Service, code model.Code) error {
	_, err := u.FetchDayResult(s, code)
	return err
}

func (u *stdUnit) FetchDayResult(s *Service, code model.Code) (FetchResult, error) {
	if code.Market != u.name {
		return FetchResult{Known: true}, fmt.Errorf("pull: 证券 %s 不属于市场 %s", code.Key(), u.name)
	}
	i, err := code.Instrument()
	if err != nil {
		return FetchResult{Known: true}, err
	}
	pool, err := u.pool(s)
	if err != nil {
		return FetchResult{Known: true}, err
	}
	last, err := s.LastDayTime(code)
	if err != nil {
		return FetchResult{Known: true}, err
	}
	from := max(last, s.Start().Format(time.DateOnly))

	query := i.QueryCode()
	var ks []tdx.Kline
	err = pool.DoContext(s.Context(), func(c tdx.Client) error {
		c = tdx.WithContext(s.Context(), c)
		var err error
		ks, err = u.dayUntil(c, query, from)
		return err
	})
	if err != nil {
		return FetchResult{Known: true}, err
	}

	out := make([]*model.KlineDay, 0, len(ks))
	for _, k := range ks {
		d := &model.KlineDay{
			Time:   k.Time,
			Open:   k.Open,
			High:   k.High,
			Low:    k.Low,
			Close:  k.Close,
			Volume: k.Volume,
		}
		d.Amount = k.Amount

		out = append(out, d)
	}
	return saveDaysResult(s, code, from, out)
}

// FetchMinute 将全部待补年份合并为一次分页，股票/ETF 集合竞价也只拆分一次。
func (u *stdUnit) FetchMinute(s *Service, code model.Code) error {
	_, err := u.FetchMinuteResult(s, code)
	return err
}

func (u *stdUnit) FetchMinuteResult(s *Service, code model.Code) (FetchResult, error) {
	if code.Market != u.name {
		return FetchResult{Known: true}, fmt.Errorf("pull: 证券 %s 不属于市场 %s", code.Key(), u.name)
	}
	pool, err := u.pool(s)
	if err != nil {
		return FetchResult{Known: true}, err
	}
	var fallback *minuteFallback
	i, err := code.Instrument()
	if err != nil {
		return FetchResult{Known: true}, err
	}
	info, _ := i.Rules()
	query := i.QueryCode()
	if info.MinuteMiddlewares.Has(protocol.TradeFallback) {
		fallback = &minuteFallback{
			rules: &info,
			first: make(map[string]tdx.Kline),
			days: func(from time.Time) ([]tdx.Kline, error) {
				var days []tdx.Kline
				err := pool.DoContext(s.Context(), func(c tdx.Client) error {
					c = tdx.WithContext(s.Context(), c)
					var err error
					days, err = u.dayUntil(c, query, from.Format(time.DateOnly))
					return err
				})
				return days, err
			},
			trades: func(day time.Time) (*tdx.TradeResp, error) {
				var trades *tdx.TradeResp
				err := pool.DoContext(s.Context(), func(c tdx.Client) error {
					c = tdx.WithContext(s.Context(), c)
					var err error
					if day.Format(time.DateOnly) == time.Now().In(protocol.Location()).Format(time.DateOnly) {
						trades, err = c.GetTradeAll(query)
					} else {
						trades, err = c.GetHistoryTradeDay(day.Format("20060102"), query)
					}
					return err
				})
				return trades, err
			},
		}
	}
	return pullMinutesResult(s, code, time.Now(), func(from string) ([]*model.KlineMinute, error) {
		var ks []tdx.Kline
		err := pool.DoContext(s.Context(), func(c tdx.Client) error {
			c = tdx.WithContext(s.Context(), c)
			var err error
			if fallback != nil {
				// 延后到逐日补线时再拆竞价，避免同一天的分笔请求两次。
				resp, err := c.GetKlineUntil(protocol.TypeKlineMinute, query, func(k tdx.Kline) bool { return k.Time <= from })
				if err != nil {
					return err
				}
				ks = resp.List
				return nil
			}
			ks, err = u.minUntil(c, query, from)
			return err
		})
		if err != nil {
			return nil, err
		}
		auction, err := info.Auction(i.Exchange)
		if err != nil {
			return nil, err
		}
		out := make([]*model.KlineMinute, 0, len(ks))
		for _, k := range ks {
			if fallback != nil && len(k.Time) == len(protocol.TimeLayout) && auction.Start(k.Time) != k.Time {
				fallback.first[k.Time[:10]] = k
			}
			out = append(out, minuteRow(k))
		}
		return out, nil
	}, fallback)
}

func minuteRow(k tdx.Kline) *model.KlineMinute {
	return &model.KlineMinute{Time: k.Time, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, Volume: k.Volume, Amount: k.Amount}
}
