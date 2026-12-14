package pull

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/injoyai/conv"
	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/extend/export"
	"github.com/injoyai/tdx/v2/protocol"
)

// NewTrade 创建历史分笔下载器，分笔及合成分钟线 CSV 写入 dir。
func NewTrade(dir string) *Trade {
	return &Trade{
		Dir: dir,
	}
}

// Trade 按交易日下载历史分笔并导出 CSV；注入组件由调用方维护和关闭。
type Trade struct {
	Dir     string
	Pool    tdx.ClientPool
	Workday interface {
		RangeYear(int, func(time.Time) bool)
	}
	CodeName func(string) string // 可选，仅用于导出证券名称
}

// Pull 下载明确年份范围（含两端）。
func (p *Trade) Pull(ctx context.Context, startYear, endYear int, code string) error {
	if ctx == nil {
		return fmt.Errorf("pull: nil context")
	}
	if startYear < 1 || endYear > 9999 || startYear > endYear {
		return fmt.Errorf("pull: 无效年份范围 %d..%d", startYear, endYear)
	}
	for i := startYear; i <= endYear; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if err := p.PullYear(ctx, i, code); err != nil {
			return err
		}
	}
	return nil
}

func (p *Trade) PullYear(ctx context.Context, year int, code string) (err error) {
	if ctx == nil {
		return fmt.Errorf("pull: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if year < 1 || year > 9999 {
		return fmt.Errorf("pull: 无效年份 %d", year)
	}
	if isNil(p.Pool) {
		return fmt.Errorf("pull: 历史分笔下载需要配置 Pool")
	}
	if isNil(p.Workday) {
		return fmt.Errorf("pull: 历史分笔下载需要配置 Workday")
	}
	instrument, err := protocol.ParseInstrument(code)
	if err != nil {
		return err
	}
	info, _ := instrument.Rules()

	tss := []tdx.Trade{}
	kss1 := protocol.Klines(nil)

	p.Workday.RangeYear(year, func(t time.Time) bool {

		select {
		case <-ctx.Done():
			err = ctx.Err()
			return false
		default:
		}

		date := t.Format("20060102")

		var resp *tdx.TradeResp
		err = p.Pool.DoContext(ctx, func(c tdx.Client) error {
			c = tdx.WithContext(ctx, c)
			r, err := c.GetHistoryTradeDay(date, code)
			if err != nil {
				return err
			}
			resp = r
			return nil
		})
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			slog.Error("拉取历史分笔失败", "code", code, "date", date, "err", err)
			return false
		}

		// 竞价／午休合成继续复用标准算法，CSV 使用统一业务字段。
		trades, tradeErr := standardDayTrades(resp, date)
		if tradeErr != nil {
			err = tradeErr
			return false
		}
		ks, mergeErr := trades.Klines(date)
		if mergeErr != nil {
			err = mergeErr
			return false
		}

		tss = append(tss, resp.List...)
		kss1 = append(kss1, ks...)

		return true
	})

	if err != nil {
		return
	}

	// 先完成各周期合并，避免日历重复等输入错误导致只更新部分 CSV。
	periods := []int{1, 5, 15, 30, 60}
	bars := map[int]protocol.Klines{1: kss1}
	for _, period := range periods[1:] {
		if err := ctx.Err(); err != nil {
			return err
		}
		bars[period], err = kss1.Merge241(period)
		if err != nil {
			return fmt.Errorf("pull: %s %d 年合并 %d 分钟线: %w", code, year, period, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	filename := instrument.StorageCode() + "-" + conv.String(year) + ".csv"
	if err := export.TradesToCSVForCode(filepath.Join(p.Dir, "分时成交", filename), code, tss); err != nil {
		return err
	}
	name := ""
	if p.CodeName != nil {
		name = p.CodeName(code)
	}
	for _, period := range periods {
		if err := ctx.Err(); err != nil {
			return err
		}
		ks := bars[period]
		rows := make([]tdx.Kline, 0, len(ks))
		for _, k := range ks {
			volume, amount := tradeBarValues(k, info.Trade)
			rows = append(rows, tdx.Kline{Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High,
				Low: k.Low, Close: k.Close, Volume: volume, Amount: &amount})
		}
		if err := export.KlinesToCSV(filepath.Join(p.Dir, conv.String(period)+"分钟", filename), code, name, rows); err != nil {
			return err
		}
	}
	return nil
}

// 标准报文只有时分，提取原始记录前要在统一结果中确认每条记录属于请求日。
func standardDayTrades(resp *tdx.TradeResp, date string) (protocol.Trades, error) {
	if resp == nil || resp.Date != date || date == "" {
		return nil, fmt.Errorf("历史分笔响应与请求交易日 %s 不符", date)
	}
	for i, row := range resp.List {
		if row.Date != date {
			return nil, fmt.Errorf("第 %d 条历史分笔交易日 %q 与请求日 %s 不符", i+1, row.Date, date)
		}
	}
	raw, err := resp.StandardResponse()
	if err != nil {
		return nil, err
	}
	return raw.List, nil
}

// Trades.Klines 保留原始分笔量，金额按每手百股计算。补线和 CSV 按同一分笔规则转换。
func tradeBarValues(k *protocol.Kline, rule protocol.TickRule) (volume int64, amount float64) {
	if rule.Fields.Volume {
		volume = k.Volume * rule.VolumeScale
	}
	if rule.Fields.Amount {
		return volume, float64(k.Volume) * float64(rule.AmountScale)
	}
	return volume, k.Amount * (float64(rule.VolumeScale) / protocol.SharesPerLot)
}
