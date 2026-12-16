package market

type TradeNature uint8

const (
	TradeNeutral TradeNature = iota
	TradeHK
	TradeFutures
)

// TradeNatureOf selects the raw direction encoding declared by the market.
func TradeNatureOf(ex Exchange) TradeNature {
	if route, ok := routeFor(ex); ok {
		return route.tradeNature
	}
	switch ex {
	case 48: // 港股协议编号 48 的原始分笔
		return TradeHK
	case ExchangeCFFO, ExchangeCZCO, ExchangeDCEO, ExchangeSHFO, ExchangeGFEO, ExchangeSHO, ExchangeSZO:
		return TradeFutures
	default:
		return TradeNeutral
	}
}

// Second 仅在市场声明的分笔编码包含秒数时解码。其他编码保留原始标记，秒补零。
func (n TradeNature) Second(raw uint16) int {
	if n == TradeFutures {
		if second := int(raw) % 10000; second < 60 {
			return second
		}
	}
	return 0
}

func (n TradeNature) Decode(direction uint16, volume uint32, change int32) (int, string) {
	switch n {
	case TradeHK:
		return hkTradeNature(direction, volume, change)
	case TradeFutures:
		return futuresTradeNature(direction, volume, change)
	default:
		return 0, ""
	}
}

func hkTradeNature(direction uint16, _ uint32, _ int32) (int, string) {
	switch direction {
	case 0:
		return 1, "B"
	case 256:
		return -1, "S"
	default:
		return 0, ""
	}
}

// futuresTradeNature 还原买卖方向与开平性质，移植自 pytdx。
func futuresTradeNature(direction uint16, volume uint32, zengcang int32) (int, string) {
	value := int(direction) / 10000
	vol := int32(volume)
	switch value {
	case 0:
		if zengcang > 0 {
			if vol > zengcang {
				return 1, "多开"
			}
			if vol == zengcang {
				return 1, "双开"
			}
			return 1, "多开"
		} else if zengcang == 0 {
			return 1, "多换"
		}
		if vol == -zengcang {
			return 1, "双平"
		}
		return 1, "空平"
	case 1:
		if zengcang > 0 {
			if vol > zengcang {
				return -1, "空开"
			}
			if vol == zengcang {
				return -1, "双开"
			}
			return -1, "空开"
		} else if zengcang == 0 {
			return -1, "空换"
		}
		if vol == -zengcang {
			return -1, "双平"
		}
		return -1, "多平"
	default:
		if zengcang > 0 {
			if vol > zengcang {
				return 0, "开仓"
			}
			if vol == zengcang {
				return 0, "双开"
			}
			return 0, "开仓"
		} else if zengcang < 0 {
			if vol > -zengcang {
				return 0, "平仓"
			}
			if vol == -zengcang {
				return 0, "双平"
			}
			return 0, "平仓"
		}
		return 0, "换手"
	}
}
