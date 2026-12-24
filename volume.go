package tdx

import (
	"fmt"
	"math"

	"github.com/injoyai/tdx/v2/protocol"
)

func checkSupport(i protocol.Instrument, operation string, supported bool) error {
	if !supported {
		return fmt.Errorf("%s 的统一行情接口不支持%s", i, operation)
	}
	return nil
}

func checkQuoteRule(i protocol.Instrument, rule protocol.QuoteRule) error {
	if err := checkSupport(i, "报价", rule.Supported); err != nil {
		return err
	}
	if rule.Fields.Volume && rule.VolumeScale <= 0 {
		return fmt.Errorf("%s 的报价成交量倍率无效", i)
	}
	return nil
}

func checkKlineRule(i protocol.Instrument, rule protocol.KlineRule) error {
	if err := checkSupport(i, fmt.Sprintf("K线周期 %d", rule.Category), rule.Supported); err != nil {
		return err
	}
	if rule.Fields.Amount && (rule.AmountField == protocol.NoKlineAmount || !(rule.AmountScale > 0 && rule.AmountScale <= math.MaxFloat64/math.MaxFloat32)) {
		return fmt.Errorf("%s 周期 %d 的成交额规则无效", i, rule.Category)
	}
	if rule.Fields.Volume && rule.VolumeScale <= 0 {
		return fmt.Errorf("%s 周期 %d 的成交量倍率无效", i, rule.Category)
	}
	return nil
}

func checkTickRule(i protocol.Instrument, operation string, rule protocol.TickRule) error {
	if err := checkSupport(i, operation, rule.Supported); err != nil {
		return err
	}
	if rule.Fields.Price && !(rule.PriceDivisor > 0 && rule.PriceDivisor <= math.MaxFloat64) {
		return fmt.Errorf("%s 的%s价格除数无效", i, operation)
	}
	if rule.Fields.Volume && rule.VolumeScale <= 0 {
		return fmt.Errorf("%s 的%s成交量倍率无效", i, operation)
	}
	if rule.Fields.Amount && rule.AmountScale <= 0 {
		return fmt.Errorf("%s 的%s成交额倍率无效", i, operation)
	}
	return nil
}
