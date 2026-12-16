package spider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/injoyai/conv"
	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

const (
	URLTHSDayKline       = "http://d.10jqka.com.cn/v6/line/hs_%s/0%d/all.js"
	THSBFQ         uint8 = 0 //不复权
	THSQFQ         uint8 = 1 //前复权
	THSHFQ         uint8 = 2 //后复权
)

// DaySource 是同花顺组合查询所需的未复权日线来源。
type DaySource interface {
	GetKlineDayAll(code string) (*tdx.KlineResp, error)
}

// GetTHSDayKlineFactorFull 按交易日计算前、后复权比例因子。
func GetTHSDayKlineFactorFull(code string, c DaySource) ([3]protocol.Klines, []*Factor, error) {
	ks, err := GetTHSDayKlineFull(code, c)
	if err != nil {
		return [3]protocol.Klines{}, nil, err
	}
	fs := make([]*Factor, len(ks[0]))
	for i, v := range ks[0] {
		if v.Close == 0 || math.IsNaN(v.Close) || math.IsInf(v.Close, 0) {
			return [3]protocol.Klines{}, nil, fmt.Errorf("%s %s 不复权收盘价无效", code, v.Time.In(protocol.Location()).Format(time.DateOnly))
		}
		q, h := ks[1][i].Close/v.Close, ks[2][i].Close/v.Close
		if math.IsInf(q, 0) || math.IsInf(h, 0) {
			return [3]protocol.Klines{}, nil, fmt.Errorf("%s %s 复权因子溢出", code, v.Time.In(protocol.Location()).Format(time.DateOnly))
		}
		fs[i] = &Factor{Date: v.Time.Unix(), QFactor: q, HFactor: h}
	}
	return ks, fs, nil
}

// GetTHSDayKlineFull 返回不复权、前复权和后复权日线，按不复权交易日对齐并补充成交额。
func GetTHSDayKlineFull(code string, c DaySource) ([3]protocol.Klines, error) {
	inst, err := thsInstrument(code)
	if err != nil {
		return [3]protocol.Klines{}, err
	}
	resp, err := c.GetKlineDayAll(code)
	if err != nil {
		return [3]protocol.Klines{}, err
	}
	if resp.Instrument.Code != "" && resp.Instrument != inst {
		return [3]protocol.Klines{}, fmt.Errorf("不复权日线品种不符，预期 %s，收到 %s", inst, resp.Instrument)
	}
	bfq, err := resp.Klines()
	if err != nil {
		return [3]protocol.Klines{}, err
	}
	index := make(map[string]int, len(bfq))
	for i, k := range bfq {
		date := k.Time.In(protocol.Location()).Format(time.DateOnly)
		if _, ok := index[date]; ok {
			return [3]protocol.Klines{}, fmt.Errorf("%s 不复权日线交易日重复 %s", inst, date)
		}
		index[date] = i
	}
	out := [3]protocol.Klines{bfq}
	for _, adjustment := range []uint8{THSQFQ, THSHFQ} {
		bars, err := getTHSDayKline(inst, adjustment)
		if err != nil {
			return [3]protocol.Klines{}, err
		}
		if len(bars) != len(bfq) {
			return [3]protocol.Klines{}, fmt.Errorf("%s 复权类型 %d 有 %d 条日线，不复权 %d 条", inst, adjustment, len(bars), len(bfq))
		}
		aligned := make(protocol.Klines, len(bfq))
		for _, k := range bars {
			date := k.Time.Format(time.DateOnly)
			i, ok := index[date]
			if !ok || aligned[i] != nil {
				return [3]protocol.Klines{}, fmt.Errorf("%s 复权类型 %d 交易日不匹配或重复 %s", inst, adjustment, date)
			}
			k.Amount = bfq[i].Amount
			aligned[i] = k
		}
		out[adjustment] = aligned
	}
	return out, nil
}

// 同花顺地址只包含六位代码，去掉前缀后必须能按 SDK 现有规则还原原市场。
func thsInstrument(code string) (protocol.Instrument, error) {
	inst, err := domesticInstrument(code)
	if err != nil {
		return protocol.Instrument{}, err
	}
	if protocol.AddPrefix(inst.Code) != inst.String() {
		return protocol.Instrument{}, fmt.Errorf("同花顺裸码 %s 无法标识 %s", inst.Code, inst)
	}
	return inst, nil
}

// GetTHSDayKline 获取同花顺不复权、前复权或后复权日线。
func GetTHSDayKline(code string, adjustment uint8) (protocol.Klines, error) {
	if adjustment != THSBFQ && adjustment != THSQFQ && adjustment != THSHFQ {
		return nil, fmt.Errorf("数据类型错误,例如:不复权0或前复权1或后复权2")
	}
	inst, err := thsInstrument(code)
	if err != nil {
		return nil, err
	}
	return getTHSDayKline(inst, adjustment)
}

func getTHSDayKline(inst protocol.Instrument, adjustment uint8) (protocol.Klines, error) {
	u := fmt.Sprintf(URLTHSDayKline, inst.Code, adjustment)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	/*
	 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) '
	                      'Chrome/90.0.4430.212 Safari/537.36',
	        'Referer': 'http://stockpage.10jqka.com.cn/',
	        'DNT': '1',
	*/
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/89.0.4389.90 Safari/537.36 Edg/89.0.774.54")
	req.Header.Set("Referer", "http://stockpage.10jqka.com.cn/")
	req.Header.Set("DNT", "1")
	resp, err := dataHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("同花顺 HTTP 状态: %d", resp.StatusCode)
	}
	bs, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	bs = bytes.TrimSpace(bs)
	bs = bytes.TrimSuffix(bs, []byte(";"))
	n := bytes.IndexByte(bs, '(')
	if n < 0 || len(bs) <= n+1 || bs[len(bs)-1] != ')' {
		return nil, fmt.Errorf("同花顺响应格式错误")
	}
	bs = bs[n+1 : len(bs)-1]

	m := map[string]any{}
	err = json.Unmarshal(bs, &m)
	if err != nil {
		return nil, err
	}

	total := conv.Int(m["total"])
	sortYears := conv.Interfaces(m["sortYear"])
	priceFactor := conv.Float64(m["priceFactor"])
	if priceFactor <= 0 || math.IsNaN(priceFactor) || math.IsInf(priceFactor, 0) {
		return nil, fmt.Errorf("同花顺 priceFactor 无效")
	}
	prices := strings.Split(conv.String(m["price"]), ",")
	dates := strings.Split(conv.String(m["dates"]), ",")
	volumes := strings.Split(conv.String(m["volumn"]), ",")

	//好像到了22点,总数量会比实际多1
	if total == len(dates)+1 && total == len(volumes)+1 {
		total -= 1
	}
	//判断数量是否对应
	if total <= 0 || total != len(dates) || total != len(volumes) || len(prices)%4 != 0 || total != len(prices)/4 {
		return nil, fmt.Errorf("total=%d prices=%d dates=%d volumns=%d", total, len(prices), len(dates), len(volumes))
	}

	// 日期、价格和成交量共用原始下标，组装完整日线后再排序。
	ls := make(protocol.Klines, 0, total)
	i := 0
	nowYear := time.Now().In(protocol.Location()).Year()
	for n, v := range sortYears {
		group := conv.Ints(v)
		if len(group) != 2 {
			return nil, fmt.Errorf("同花顺 sortYear 格式错误")
		}
		year, length := group[0], group[1]
		if year < 1990 || year > nowYear {
			return nil, fmt.Errorf("同花顺 sortYear 年份无效: %d", year)
		}
		if length < 0 || (n != len(sortYears)-1 && length > total-i) {
			return nil, fmt.Errorf("同花顺 sortYear 长度无效")
		}
		if n == len(sortYears)-1 {
			length = total - i
		}
		for _, d := range dates[i : i+length] {
			x, err := time.ParseInLocation("20060102", strconv.Itoa(year)+d, protocol.Location())
			if err != nil {
				return nil, err
			}
			x = x.Add(15 * time.Hour)
			volume, err := strconv.ParseInt(strings.TrimSpace(volumes[i]), 10, 64)
			if err != nil || volume < 0 || volume%protocol.SharesPerLot != 0 {
				return nil, fmt.Errorf("同花顺第 %d 条成交量不能无损转换为整数手: %q", i+1, volumes[i])
			}
			// 首项为最低价，其余三项是相对最低价的偏移。
			var price [4]float64
			for j := range price {
				value, err := strconv.ParseFloat(strings.TrimSpace(prices[i*4+j]), 64)
				price[j] = value/priceFactor + price[0]
				if err != nil || math.IsNaN(price[j]) || math.IsInf(price[j], 0) {
					return nil, fmt.Errorf("同花顺第 %d 条价格无效", i+1)
				}
			}
			ls = append(ls, &protocol.Kline{
				Time:   x,
				Open:   price[1],
				High:   price[2],
				Low:    price[0],
				Close:  price[3],
				Volume: protocol.FromShares(volume),
			})
			i++
		}
	}
	if i != total {
		return nil, fmt.Errorf("同花顺年份记录数量不符: %d != %d", i, total)
	}
	ls.Sort()
	for i := 1; i < len(ls); i++ {
		if ls[i].Time.Equal(ls[i-1].Time) {
			return nil, fmt.Errorf("同花顺交易日重复 %s", ls[i].Time.Format(time.DateOnly))
		}
	}
	return ls, nil
}

// Third-party endpoints use either the bare symbol or the compact file code.
func domesticInstrument(code string) (protocol.Instrument, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return protocol.Instrument{}, err
	}
	switch i.Exchange {
	case protocol.ExchangeSH, protocol.ExchangeSZ, protocol.ExchangeBJ:
		return i, nil
	}
	return protocol.Instrument{}, fmt.Errorf("仅支持沪深北代码: %s", code)
}
