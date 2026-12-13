package market

import (
	"fmt"
	"strings"
)

// DecodeCode parses a symbol and its wire exchange. Unlike ParseInstrument,
// it also accepts dot-qualified codes for markets outside the unified Client.
func DecodeCode(code string) (Exchange, string, error) {
	i, err := parseInstrument(code, true)
	return i.Exchange, i.Code, err
}

func rawInstrument(ex Exchange, code string) (Instrument, error) {
	switch ex {
	case ExchangeSHO, ExchangeSZO, ExchangeOF, ExchangeHG, ExchangeNQ:
		if len(code) == 0 || len(code) > 6 || isStockSymbol(code) {
			return Instrument{}, fmt.Errorf("市场 %s 的代码 %q 无效", ex, code)
		}
	default:
		if len(code) != 6 || !isDigits(code) {
			return Instrument{}, fmt.Errorf("市场 %d 的代码 %q 须为六位数字", ex, code)
		}
	}
	return Instrument{Exchange: ex, Code: code}, nil
}

// isDigits 是否全部为数字
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// isStockSymbol 是否美股代码(1~5位字母,可含 . / - 等特殊字符,如 BRK.B)
func isStockSymbol(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// standardKind classifies standard-protocol symbols only.
func standardKind(code string) (Exchange, SecurityKind) {
	i, err := ParseInstrument(code)
	if err != nil {
		return 0, SecurityOther
	}
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolStandard {
		return 0, SecurityOther
	}
	return i.Exchange, rules.Security
}

func IsStock(code string) bool {
	_, kind := standardKind(code)
	return kind == SecurityStock
}

func IsConvertibleBond(code string) bool {
	ex, kind := standardKind(code)
	return (ex == ExchangeSH || ex == ExchangeSZ) && kind == SecurityBond
}

func IsSZStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeSZ && kind == SecurityStock
}

func IsSHStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeSH && kind == SecurityStock
}

func IsBJStock(code string) bool {
	ex, kind := standardKind(code)
	return ex == ExchangeBJ && kind == SecurityStock
}

func isSHStock(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:1] == "6"
}

func isSZStock(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:1] == "0" || code[:2] == "30"
}

func isBJStock(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:2] == "92"
}

func IsETF(code string) bool {
	ex, kind := standardKind(code)
	return (ex == ExchangeSH || ex == ExchangeSZ) && kind == SecurityFund
}

func isSHETF(code string) bool {
	if len(code) != 6 {
		return false
	}
	switch code[:2] {
	case "50", "51", "52", "53", "56", "58": //55不是
		return true
	}

	return false
}

func isSZETF(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:2] == "15" || code[:2] == "16"
}

// IsIndex includes block indices for the standard protocol and local files.
func IsIndex(code string) bool {
	_, kind := standardKind(code)
	return kind == SecurityIndex || kind == SecurityBlock
}

// isBlock 板块指数: 880xxx(概念/风格/地区) 881xxx(行业), 归属上海交易所。
func isBlock(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "880" || code[:3] == "881"
}

func isSHIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "000" || code == "999999"
}

func isSZIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "399"
}

func isBJIndex(code string) bool {
	if len(code) != 6 {
		return false
	}
	return code[:3] == "899"
}

// AddPrefix is an explicit conversion helper. Query parsers never infer a market.
func AddPrefix(code string) string {
	if len(code) != 6 || !isDigits(code) {
		return code
	}
	switch {
	case isSZStock(code), isSZETF(code), isSZIndex(code), isSZBond(code):
		return "sz." + code
	case isSHStock(code), isSHETF(code), isSHIndex(code), isBlock(code), isSHBond(code):
		return "sh." + code
	case isBJStock(code), isBJIndex(code):
		return "bj." + code
	}
	return code
}

// isSHBond 沪市可转债: 110/111/113/118。
func isSHBond(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "110") ||
		strings.HasPrefix(code, "111") ||
		strings.HasPrefix(code, "113") ||
		strings.HasPrefix(code, "118")
}

// isSZBond 深市可转债: 123/125/126/127/128。
func isSZBond(code string) bool {
	if len(code) != 6 {
		return false
	}
	return strings.HasPrefix(code, "123") ||
		strings.HasPrefix(code, "125") ||
		strings.HasPrefix(code, "126") ||
		strings.HasPrefix(code, "127") ||
		strings.HasPrefix(code, "128")
}
