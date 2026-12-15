package pull

import (
	"fmt"
	"strings"

	"github.com/injoyai/tdx/v2/extend/model"
	"github.com/injoyai/tdx/v2/protocol"
)

// ParseCode resolves a market-qualified code or a domestic shorthand to its storage key.
// Numeric HK codes may need a snapshot.
func ParseCode(s string) (model.Code, error) {
	return ParseCodeWithSnapshot(s, protocol.InstrumentSnapshot{})
}

// ParseCodeWithSnapshot resolves shared market symbols against an instrument snapshot.
func ParseCodeWithSnapshot(s string, snapshot protocol.InstrumentSnapshot) (model.Code, error) {
	return parseCode(s, func(protocol.InstrumentLookup) (protocol.InstrumentSnapshot, error) { return snapshot, nil })
}

func parseCode(s string, resolve func(protocol.InstrumentLookup) (protocol.InstrumentSnapshot, error)) (model.Code, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return model.Code{}, fmt.Errorf("pull: 空代码")
	}
	if name, body, ok := strings.Cut(s, "."); ok {
		if u, ok := customUnit(name); ok {
			if body == "" {
				return model.Code{}, fmt.Errorf("pull: 市场 %s 缺少代码", u.Name())
			}
			return model.Code{Market: protocol.MarketID(u.Name()), Code: body}, nil
		}
	}
	i, err := protocol.ResolveInstrument(s, resolve)
	if err != nil {
		return model.Code{}, err
	}
	market, err := i.Market()
	if err != nil {
		return model.Code{}, err
	}
	return model.Code{Market: market, Code: i.StorageCode()}, nil
}
