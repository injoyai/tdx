package market

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Instrument 标识一个行情品种；Exchange 是协议市场编号，Code 不含前缀。
type Instrument struct {
	Exchange Exchange
	Code     string
}

// String formats a security with its exchange abbreviation.
func (i Instrument) String() string {
	return i.Exchange.String() + "." + i.Code
}

// QueryCode formats an instrument so another query preserves its known wire market.
func (i Instrument) QueryCode() string {
	if route, ok := routeFor(i.Exchange); ok && len(route.owner.info.Routes) > 1 {
		return route.ID.String() + "." + i.Code
	}
	return i.String()
}

// CodeKey returns the full registered key, including the kind for shared wire routes.
func (i Instrument) CodeKey() string {
	route, ok := routeFor(i.Exchange)
	if !ok {
		return i.String()
	}
	if len(route.owner.info.Products) > 0 {
		p := ProductInfo{Exchange: i.Exchange, Kind: i.Kind()}
		key := p.key(route.owner.info.Prefix)
		if registered, ok := key.Product(); ok && registered == p {
			return key.String() + "." + i.Code
		}
	}
	return route.ID.String() + "." + i.Code
}

// Market returns the storage key associated with the instrument's wire exchange.
func (i Instrument) Market() (ID, error) {
	if route, ok := i.Exchange.Route(); ok {
		return route.ID, nil
	}
	return "", fmt.Errorf("行情市场 %d 尚未接入统一 Client", i.Exchange)
}

// Kind reports the security type within its market.
func (i Instrument) Kind() SecurityKind {
	if rules, ok := i.Rules(); ok {
		return rules.Security
	}
	return SecurityOther
}

// Rules returns the quote, K-line, time-share, and trade rules for the instrument.
// 协议类型以路由声明为准，规则实现无需重复声明。
func (i Instrument) Rules() (InstrumentRules, bool) {
	route, ok := routeFor(i.Exchange)
	if !ok {
		return InstrumentRules{}, false
	}
	var object registeredMarket
	var found bool
	if i.Code != "" {
		object, found = route.match(i.Code)
	} else if len(route.objects) == 1 {
		object, found = route.objects[0], true
	}
	var rules InstrumentRules
	if found {
		var err error
		rules, err = object.Rules(i)
		if err != nil || rules.Security != object.kind {
			return InstrumentRules{}, false
		}
	} else if m, ok := route.resolver().(domesticMarket); ok {
		rules = m.unclassified()
	} else {
		return InstrumentRules{}, false
	}
	rules.Protocol = route.Protocol
	rules.clock = route.owner.clock
	auction := rules.SupportsAuction(route.Session)
	if found && auction != object.auction {
		return InstrumentRules{}, false
	}
	if len(rules.MinuteMiddlewares) != 0 && rules.validateMinutes(route.Session) != nil {
		return InstrumentRules{}, false
	}
	route.applyMinutes(&rules, auction)
	return rules, true
}

func (r registeredRoute) match(code string) (registeredMarket, bool) {
	for _, object := range r.objects {
		if object.Match(code) {
			return object, true
		}
	}
	return registeredMarket{}, false
}

// StorageCode returns the code used with its market key in pull and storage.
func (i Instrument) StorageCode() string {
	route, _ := routeFor(i.Exchange)
	if route.Protocol == ProtocolStandard {
		return i.Exchange.String() + i.Code
	}
	return i.Code
}

// 在线探测和离线解析使用同一份市场归属。
type instrumentAssignments interface {
	knownExchange(string) (Exchange, bool)
	probe(context.Context, InstrumentLookup, func() (Exchange, error)) (Exchange, error)
}

// InstrumentLookup describes a code that needs a unique match in a snapshot.
type InstrumentLookup struct {
	Code      string
	Exchanges []Exchange
	Prefix    string
	input     string // 保存原始市场键和代码，供报价探测后校验
	owner     instrumentAssignments
}

func (l InstrumentLookup) String() string { return l.Prefix + "." + l.Code }

// Candidates returns the candidate wire market numbers.
func (l InstrumentLookup) Candidates() string {
	numbers := make([]string, 0, len(l.Exchanges))
	for _, ex := range l.Exchanges {
		numbers = append(numbers, strconv.Itoa(int(ex)))
	}
	return strings.Join(numbers, "、")
}

// Probe resolves an online lookup using a unique valid quote. The market may
// share the confirmed exchange across connections. check runs only on a miss.
func (l InstrumentLookup) Probe(ctx context.Context, check func(Instrument) (bool, error)) (Instrument, error) {
	if err := ctx.Err(); err != nil {
		return Instrument{}, err
	}
	if check == nil {
		return Instrument{}, errors.New("缺少候选市场报价查询")
	}
	l.Exchanges = slices.Clone(l.Exchanges)
	probe := func() (Exchange, error) {
		var found Exchange
		matched := false
		for _, ex := range l.Exchanges {
			valid, err := check(Instrument{Exchange: ex, Code: l.Code})
			if err != nil {
				return 0, fmt.Errorf("%s 无法确认候选市场 %d: %w", l, ex, err)
			}
			if !valid {
				continue
			}
			if matched {
				return 0, fmt.Errorf("%s 同时在通达信市场 %d 和 %d 返回有效报价", l, found, ex)
			}
			found, matched = ex, true
		}
		if !matched {
			return 0, fmt.Errorf("%s 未取得可确认市场的报价（候选市场 %s）", l, l.Candidates())
		}
		return found, nil
	}
	var ex Exchange
	var err error
	if l.owner != nil {
		ex, err = l.owner.probe(ctx, l, probe)
	} else {
		ex, err = probe()
	}
	if err != nil {
		return Instrument{}, err
	}
	i := Instrument{Exchange: ex, Code: l.Code}
	if l.input != "" {
		// 报价只能确认候选编号。显式路由和品类仍按原输入校验。
		resolved, err := parseInstrument(l.input, false, NewInstrumentSnapshot([]Instrument{i}))
		if err != nil {
			return Instrument{}, err
		}
		if resolved != i {
			return Instrument{}, fmt.Errorf("代码 %q 的解析结果与探测到的报价不符", l.input)
		}
	}
	return i, nil
}

// LookupInstrument finds the snapshot rule for an input, if any.
func LookupInstrument(input string) (InstrumentLookup, bool) {
	_, err := ParseInstrument(input)
	var required *snapshotRequired
	if errors.As(err, &required) {
		lookup := required.lookup
		lookup.input = input
		return lookup, true
	}
	return InstrumentLookup{}, false
}

// ResolveInstrument asks the market to resolve the code. A nil loader uses the
// market's known assignments for codes that would otherwise need a snapshot.
func ResolveInstrument(input string, load func(InstrumentLookup) (InstrumentSnapshot, error)) (Instrument, error) {
	i, err := ParseInstrument(input)
	var required *snapshotRequired
	if !errors.As(err, &required) {
		return i, err
	}
	lookup := required.lookup
	lookup.input = input
	var snapshot InstrumentSnapshot
	if load != nil {
		var loadErr error
		snapshot, loadErr = load(lookup)
		if loadErr != nil {
			return Instrument{}, fmt.Errorf("%s 无法读取通达信品种快照（候选市场 %s）: %w", lookup, lookup.Candidates(), loadErr)
		}
	}
	if snapshot.Loaded() {
		// 候选顺序不代表解析入口。用原输入重试，保留代码规范化和显式路由、品类校验。
		return parseInstrument(input, false, snapshot)
	}
	if lookup.owner != nil {
		if ex, ok := lookup.owner.knownExchange(lookup.Code); ok {
			return Instrument{Exchange: ex, Code: lookup.Code}, nil
		}
	}
	return i, err
}

// UsesInstrumentSnapshot reports whether an exchange participates in snapshot routing.
func UsesInstrumentSnapshot(ex Exchange) bool {
	route, _ := routeFor(ex)
	return route.Snapshot
}

// ParseInstrument 在指定市场内解析不带前缀的证券代码。
func (m ID) ParseInstrument(body string) (Instrument, error) {
	return m.parseInstrument(body, InstrumentSnapshot{})
}

func (m ID) parseInstrument(body string, snapshot InstrumentSnapshot) (Instrument, error) {
	ex, ok := m.Exchange()
	if !ok {
		return Instrument{}, fmt.Errorf("未定义的行情市场 %s", m)
	}
	route, _ := routeFor(ex)
	i, err := route.resolve(Code{Symbol: body, Exchange: ex, explicit: true}, snapshot)
	if err != nil {
		return Instrument{}, err
	}
	if p, ok := m.Product(); ok && i.Kind() != p.Kind {
		return Instrument{}, fmt.Errorf("代码 %q 不属于品种市场 %s", body, m)
	}
	return i, nil
}

// ParseInstrument 将第一个点之前的内容作为市场简称或完整市场键，匹配时忽略大小写。
// 输入不含点时，按已注册的 CompactCode 和 BareStock 规则解析。
func ParseInstrument(s string) (Instrument, error) {
	return parseInstrument(s, false, InstrumentSnapshot{})
}

func parseInstrument(s string, allowRaw bool, snapshot InstrumentSnapshot) (Instrument, error) {
	prefix, body, ok := strings.Cut(strings.TrimSpace(s), ".")
	prefix = marketNameKey(prefix)
	if !ok {
		if id, symbol := matchCode(prefix); id != "" {
			return id.parseInstrument(symbol, snapshot)
		}
	}
	if !ok || prefix == "" || body == "" {
		return Instrument{}, fmt.Errorf("无效的证券代码 %q，请使用市场.代码格式", s)
	}
	marketMu.RLock()
	m := prefixMarkets[prefix]
	marketMu.RUnlock()
	if m != nil {
		ex := m.info.Routes[0].Exchange
		route, _ := routeFor(ex)
		return route.resolve(Code{Symbol: body, Exchange: ex}, snapshot)
	}
	if allowRaw {
		for _, ex := range rawExchanges {
			if prefix == ex.rawPrefix() {
				if _, registered := routeFor(ex); !registered {
					return rawInstrument(ex, body)
				}
				break
			}
		}
	}
	return ID(prefix).parseInstrument(body, snapshot)
}

func (r registeredRoute) resolve(code Code, snapshot InstrumentSnapshot) (Instrument, error) {
	// 同一路由共用语法和规范化，选定协议编号后再匹配目标品类。
	i, err := r.resolver().Resolve(code, snapshot)
	if err != nil {
		return Instrument{}, err
	}
	target, ok := routeFor(i.Exchange)
	if !ok || target.owner != r.owner || (code.Explicit() && i.Exchange != r.Exchange) {
		return Instrument{}, fmt.Errorf("代码 %q 解析到了不匹配的协议市场 %d", code.Symbol, i.Exchange)
	}
	if _, found := target.match(i.Code); !found {
		if _, domestic := target.resolver().(domesticMarket); !domestic {
			return Instrument{}, fmt.Errorf("市场 %s 没有匹配代码 %q 的品类", target.ID, i.Code)
		}
	}
	return i, nil
}

// symbolParts validates an extended wire code and describes its ASCII contents.
func symbolParts(code, separators string) (hasLetter, hasDigit, valid bool) {
	if len(code) == 0 || len(code) > 9 {
		return false, false, false
	}
	previousSeparator := true
	for _, c := range code {
		switch {
		case c >= '0' && c <= '9':
			hasDigit = true
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			hasLetter = true
		case !previousSeparator && strings.ContainsRune(separators, c):
			previousSeparator = true
			continue
		default:
			return false, false, false
		}
		previousSeparator = false
	}
	return hasLetter, hasDigit, !previousSeparator
}
