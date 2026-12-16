package protocol

import (
	"fmt"
	"time"
)

type historyTrade struct{}

func parseTradeDay(date string) (time.Time, error) {
	day, err := time.ParseInLocation("20060102", date, Location())
	if err != nil || day.Year() < 1 {
		return time.Time{}, fmt.Errorf("无效分笔交易日 %q，需使用 YYYYMMDD", date)
	}
	return day, nil
}

func (m historyTrade) Frame(date, code string, start, count uint16) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	return m.FrameInstrument(date, Instrument{Exchange: exchange, Code: number}, start, count)
}

// FrameInstrument 使用已解析的标准证券构造指定交易日的历史分笔请求。
func (historyTrade) FrameInstrument(date string, i Instrument, start, count uint16) (*Frame, error) {
	day, err := parseTradeDay(date)
	if err != nil {
		return nil, err
	}
	data := Bytes(uint32(day.Year()*10000 + int(day.Month())*100 + day.Day()))
	return &Frame{
		Control: Control01,
		Type:    TypeHistoryTrade,
		Data:    appendTradePage(data, i, start, count),
	}, nil
}

func (historyTrade) Decode(bs []byte, c TradeCache) (*TradeResp, error) {
	return decodeTrades(bs, true, c.Code, nil)
}
