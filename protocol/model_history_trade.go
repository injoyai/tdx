package protocol

import (
	"errors"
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

func (historyTrade) Frame(date, code string, start, count uint16) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	day, err := parseTradeDay(date)
	if err != nil {
		return nil, err
	}
	dataBs := Bytes(uint32(day.Year()*10000 + int(day.Month())*100 + day.Day()))
	dataBs = append(dataBs, exchange.Uint8(), 0x0)
	dataBs = append(dataBs, []byte(number)...)
	dataBs = append(dataBs, Bytes(start)...)
	dataBs = append(dataBs, Bytes(count)...)
	return &Frame{
		Control: Control01,
		Type:    TypeHistoryTrade,
		Data:    dataBs,
	}, nil
}

func (historyTrade) Decode(bs []byte, c TradeCache) (*TradeResp, error) {
	if len(bs) < 6 {
		return nil, errors.New("数据长度不足")
	}

	return decodeTrades(bs[6:], Uint16(bs[:2]), c, true)
}
