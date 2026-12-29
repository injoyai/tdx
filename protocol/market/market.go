// Package market defines securities, exchange routing, schedules, and units.
package market

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

// ID is a stable market key for configuration and storage.
type ID string

// 市场键用于配置和存储。常量可在接入行情前定义，已注册的市场键由 Markets 返回。
const (
	MarketSH                 ID = "sh"
	MarketSZ                 ID = "sz"
	MarketBJ                 ID = "bj"
	MarketHK                 ID = "hk/stock"
	MarketHKFund             ID = "hk/fund"
	MarketHKIndex            ID = "hk/index"
	MarketCSI                ID = "csi"
	MarketCNI                ID = "cni"
	MarketUS                 ID = "us/stock"
	MarketInternationalIndex ID = "global/index"
	MarketCFF                ID = "cff"
	MarketCZC                ID = "czc"
	MarketDCE                ID = "dce"
	MarketSHF                ID = "shf"
	MarketGFE                ID = "gfe"
	MarketQHZ                ID = "qhz"
	MarketCZCO               ID = "czco"
	MarketDCEO               ID = "dceo"
	MarketSHFO               ID = "shfo"
	MarketCFFO               ID = "cffo"
	MarketSHO                ID = "sho"
	MarketSZO                ID = "szo"
	MarketOF                 ID = "of"
	MarketFB                 ID = "fb"
	MarketHG                 ID = "hg"
	MarketNQ                 ID = "nq"
	MarketSGE                ID = "sge"
	MarketGFEO               ID = "gfeo"
	MarketTZ                 ID = "tz"
	MarketBZ                 ID = "bz"
	MarketUZ                 ID = "uz"
	MarketIB                 ID = "ib"
	MarketFE                 ID = "fe"
	MarketFX                 ID = "fx"
	MarketCO                 ID = "co"
	MarketNY                 ID = "ny"
	MarketCB                 ID = "cb"
	MarketPR                 ID = "pr"
	MarketPJ                 ID = "pj"
	MarketPH                 ID = "ph"
	MarketPQ                 ID = "pq"
	MarketHB                 ID = "hb"
	MarketKG                 ID = "kg"
	MarketGY                 ID = "gy"
	MarketTA                 ID = "ta"
	MarketTB                 ID = "tb"
	MarketTC                 ID = "tc"
	MarketMA                 ID = "ma"
	MarketEG                 ID = "eg"
	MarketDE                 ID = "de"
	MarketSE                 ID = "se"
	MarketFD                 ID = "fd"
	MarketAP                 ID = "ap"
	MarketCM                 ID = "cm"
	MarketMZ                 ID = "mz"
)

func (m ID) String() string { return string(m) }

// Market 是一个市场品类。共用路由的对象共享代码规范化，按注册顺序匹配规范代码。
// 注册时以只有 Exchange 的 Instrument 读取品类和能力，查询时再传入实际代码。
// Match、Resolve 和 Rules 必须可并发调用，注册后不得改变归属、品类和竞价能力。
type Market interface {
	Info() MarketSpec
	Resolve(code Code, snapshot InstrumentSnapshot) (Instrument, error)
	Match(code string) bool
	Rules(instrument Instrument) (InstrumentRules, error)
}

// MarketSpec 是单个对象的声明。同一简称的对象共用名称、调度、版本及默认解析入口。
type MarketSpec struct {
	Prefix, Name        string
	TimeZone, CloseTime string
	SourceTimeZone      string `json:",omitempty"` // 扩展日内 K 线、历史分时及历史分笔的来源时区。留空保留源钟面。
	Version             string // 自定义代码归属或量价规则变化时同步更新。
	Route               RouteInfo
}

// allCodes 用于由协议编号直接确定品类的路由。
type allCodes struct{}

func (allCodes) Match(string) bool { return true }

// MarketInfo describes a logical market. Routes are in order of precedence,
// with the default route first.
type MarketInfo struct {
	Prefix         string
	Name           string
	TimeZone       string
	CloseTime      string
	SourceTimeZone string `json:",omitempty"`
	Routes         []RouteInfo
	Products       []ProductInfo

	// Version identifies the Resolve and Rules contract of an application market.
	// Change it when symbol assignment or the meaning of market data changes.
	Version string
}

// ProductInfo 是从已注册对象生成的品类键与协议编号的对应关系。
type ProductInfo struct {
	Exchange Exchange
	Kind     SecurityKind
}

func (p ProductInfo) key(prefix string) ID { return ID(prefix) + "/" + ID(p.Kind) }

// RouteInfo describes one registered wire market and the corresponding storage key.
type RouteInfo struct {
	ID             ID
	Exchange       Exchange
	Name           string
	Protocol       MarketProtocol
	CodeSource     CodeSource
	DiscoverBlocks bool
	Snapshot       bool
	// Report selects the archive member and parser for report-backed code lists.
	// It must be set when CodeSource is CodeListZHBReport.
	Report *CodeReport
	// QuoteListCategory declares the batch quote list layout (2=HK, 3=futures).
	// Zero means the route has no batch quote list.
	QuoteListCategory uint8
	// Session is the clock for layouts that derive minute timestamps from
	// record order. Zero means such layouts are not supported by this route.
	Session TradingSession
}

// ReportCode identifies a parser bound by the layer that owns the decoder.
type ReportCode string

const (
	ReportTdxBjMore ReportCode = "tdxbjmore"
)

// CodeReport declares how a report-backed market obtains its code list.
type CodeReport struct {
	Member string     // 压缩包成员名
	Parser ReportCode // 解码层绑定的解析器标识
}

type CodeSource uint8

const (
	CodeListStandard CodeSource = iota
	CodeListExtended
	CodeListZHBReport
)

// Code is the symbol and route selected by the input parser. An explicit wire
// market is validated within that route. Shared identifiers use a snapshot.
type Code struct {
	Symbol   string
	Exchange Exchange
	explicit bool
}

// Explicit reports whether the input selected an exact wire route.
func (c Code) Explicit() bool { return c.explicit }

func validateInstrument(ex Exchange, code Code, valid bool) (Instrument, error) {
	if err := checkExchange(code.Exchange, ex); err != nil {
		return Instrument{}, err
	}
	if !valid {
		return Instrument{}, fmt.Errorf("市场 %s 的代码 %q 无效（标准代码6字节，扩展代码最多9字节）", ex, code.Symbol)
	}
	return Instrument{Exchange: ex, Code: code.Symbol}, nil
}

func checkExchange(got, want Exchange) error {
	if got != want {
		return fmt.Errorf("行情市场 %d 不属于 %s", got, want)
	}
	return nil
}

// 路由声明是否允许简写，具体启用哪些写法由各市场的 init 决定。
type routeDefaults struct {
	shortCodes   bool
	unclassified func() InstrumentRules
}

type registeredRoute struct {
	RouteInfo
	routeDefaults
	compact     bool
	owner       *marketGroup
	objects     []registeredMarket
	tradeNature TradeNature
	indexCodes  []CodeEntry
}

// 同一协议编号的对象共用代码解析和归属。首个对象提供路由入口。
func (r registeredRoute) resolver() Market { return r.objects[0].Market }

type registeredMarket struct {
	Market
	kind    SecurityKind
	auction bool
}

type marketGroup struct {
	info     MarketInfo
	identity string
	clock    *marketClock
}

var (
	marketKey      = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	marketMu       sync.RWMutex
	prefixMarkets  = map[string]*marketGroup{}
	marketRoutes   = map[ID]RouteInfo{}
	productMarkets = map[ID]ProductInfo{}
	exchangeRoutes = map[Exchange]registeredRoute{}
	markets        []ID
	exchangeNames  = defaultExchangeNames()
	bareStocks     = map[ID]Market{}
)

func registerMarket(objects ...Market) {
	if err := register(false, objects); err != nil {
		panic(err)
	}
}

// Use 注册一个市场中间件。
func (m ID) Use(step Middleware) error {
	// 值接收者的指针也满足接口，只接受 SDK 定义的中间件值。
	switch step.(type) {
	case codeFormat, codeMiddleware, assignmentMiddleware:
		return step.register(m)
	default:
		return fmt.Errorf("无效的市场中间件 %T", step)
	}
}

// Register 原子注册同一简称下的全部品类。共用协议编号的对象必须声明相同路由。
func Register(objects ...Market) error { return register(true, objects) }

// collectMarkets 在加锁前调用市场实现。路由只登记一次，品类保留独立的对象和匹配顺序。
func collectMarkets(objects []Market) (MarketInfo, map[Exchange]registeredRoute, error) {
	var info MarketInfo
	if len(objects) == 0 {
		return info, nil, fmt.Errorf("市场对象不能为空")
	}
	routes := make(map[Exchange]registeredRoute)
	var products []ProductInfo
	counts := make(map[SecurityKind]int)
	for n, m := range objects {
		if m == nil || (reflect.ValueOf(m).Kind() == reflect.Pointer && reflect.ValueOf(m).IsNil()) {
			return info, nil, fmt.Errorf("市场对象不能为空")
		}
		spec := m.Info()
		if n == 0 {
			info = MarketInfo{Prefix: spec.Prefix, Name: spec.Name, TimeZone: spec.TimeZone,
				CloseTime: spec.CloseTime, SourceTimeZone: spec.SourceTimeZone, Version: spec.Version}
		} else if spec.Prefix != info.Prefix || spec.Name != info.Name || spec.TimeZone != info.TimeZone ||
			spec.CloseTime != info.CloseTime || spec.SourceTimeZone != info.SourceTimeZone || spec.Version != info.Version {
			return info, nil, fmt.Errorf("市场 %s 的共享信息不一致", info.Prefix)
		}
		route := cloneRoute(spec.Route)
		if info.SourceTimeZone != "" && route.Protocol != ProtocolExtended {
			return info, nil, fmt.Errorf("市场 %s 仅扩展行情可声明报文来源时区", info.Prefix)
		}
		ex := route.Exchange
		group, known := routes[ex]
		if known {
			if !reflect.DeepEqual(group.RouteInfo, route) {
				return info, nil, fmt.Errorf("协议市场 %d 的路由定义不一致", ex)
			}
		} else {
			group.RouteInfo = route
			info.Routes = append(info.Routes, route)
		}
		rules, err := m.Rules(Instrument{Exchange: ex})
		if err != nil {
			return info, nil, fmt.Errorf("市场 %s 默认规则: %w", route.ID, err)
		}
		rules.Protocol = route.Protocol
		kind := rules.Security
		if !validMarketKey(string(kind)) {
			return info, nil, fmt.Errorf("市场 %s 品类 %q 无效", route.ID, kind)
		}
		for _, existing := range group.objects {
			if existing.kind == kind {
				return info, nil, fmt.Errorf("协议市场 %d 重复定义品类 %s", ex, kind)
			}
		}
		// 原始分笔可能只有协议编号，只有所有品类的默认方向编码一致时才能解读。
		if !known {
			group.tradeNature = rules.Trade.Nature
		} else if group.tradeNature != rules.Trade.Nature {
			group.tradeNature = TradeNeutral
		}
		group.objects = append(group.objects, registeredMarket{Market: m, kind: kind, auction: rules.SupportsAuction(route.Session)})
		routes[ex] = group
		if kind != SecurityOther {
			products = append(products, ProductInfo{Exchange: ex, Kind: kind})
			counts[kind]++
		}
	}
	// 同品类分布于多个协议编号时，必须用各自的路由键，不能猜测简称/品类对应的编号。
	for _, product := range products {
		if counts[product.Kind] == 1 {
			info.Products = append(info.Products, product)
		}
	}
	return info, routes, nil
}

func register(external bool, objects []Market) error {
	info, routes, err := collectMarkets(objects)
	if err != nil {
		return err
	}
	if (info.TimeZone == "") != (info.CloseTime == "") {
		return fmt.Errorf("市场 %s 的时区和收盘时间须同时提供", info.Prefix)
	}
	if info.TimeZone != "" {
		if clock, err := time.Parse("15:04", info.CloseTime); err != nil || clock.Format("15:04") != info.CloseTime {
			return fmt.Errorf("市场 %s 的收盘时间 %q 无效", info.Prefix, info.CloseTime)
		}
	}
	entry := &marketGroup{info: info}
	if info.SourceTimeZone != "" {
		if info.TimeZone == "" || info.TimeZone == "Local" || info.SourceTimeZone == "Local" {
			return fmt.Errorf("市场 %s 须明确声明市场时区和报文来源时区", info.Prefix)
		}
		source, err := time.LoadLocation(info.SourceTimeZone)
		if err != nil {
			return fmt.Errorf("市场 %s 的报文来源时区无效: %w", info.Prefix, err)
		}
		local, err := time.LoadLocation(info.TimeZone)
		if err != nil {
			return fmt.Errorf("市场 %s 的市场时区无效: %w", info.Prefix, err)
		}
		entry.clock = &marketClock{source: source, local: local}
	}
	if external {
		entry.identity = applicationIdentity(info, objects)
	} else {
		for ex, route := range routes {
			if provider, ok := route.resolver().(interface{ defaults() routeDefaults }); ok {
				route.routeDefaults = provider.defaults()
				routes[ex] = route
			}
		}
	}

	marketMu.Lock()
	defer marketMu.Unlock()
	if !validMarketKey(info.Prefix) || prefixMarkets[info.Prefix] != nil ||
		marketRoutes[ID(info.Prefix)].ID != "" {
		return fmt.Errorf("无效或重复的市场简称 %q", info.Prefix)
	}
	keys := make(map[ID]RouteInfo)
	for _, route := range info.Routes {
		if _, exists := marketRoutes[route.ID]; exists || keys[route.ID].ID != "" {
			return fmt.Errorf("重复定义市场 %s", route.ID)
		}
		if _, exists := exchangeRoutes[route.Exchange]; exists {
			return fmt.Errorf("重复定义协议市场 %d", route.Exchange)
		}
		if len(info.Routes) > 1 && route.ID.String() == info.Prefix {
			return fmt.Errorf("多路由市场 %s 需要与共享简称不同的完整市场键", info.Prefix)
		}
		if !validRouteID(route.ID) || prefixMarkets[route.ID.String()] != nil ||
			(route.Protocol != ProtocolStandard && route.Protocol != ProtocolExtended) {
			return fmt.Errorf("无效市场定义 %q", route.ID)
		}
		alias := strings.TrimSpace(route.Name)
		if len(alias) > 0 && (alias[0] == '+' || alias[0] == '-') {
			alias = alias[1:]
		}
		if isDigits(alias) {
			return fmt.Errorf("市场名称 %q 保留给协议市场编号", route.Name)
		}
		if (route.Protocol == ProtocolStandard && route.CodeSource != CodeListStandard && route.CodeSource != CodeListZHBReport) ||
			(route.Protocol == ProtocolExtended && route.CodeSource != CodeListExtended) {
			return fmt.Errorf("市场 %s 的代码来源 %d 与协议 %s 不匹配", route.ID, route.CodeSource, route.Protocol)
		}
		if route.QuoteListCategory != 0 && (route.Protocol != ProtocolExtended || (route.QuoteListCategory != 2 && route.QuoteListCategory != 3)) {
			return fmt.Errorf("市场 %s 的批量报价布局 %d 无效", route.ID, route.QuoteListCategory)
		}
		if route.Session != (TradingSession{}) && !route.Session.Valid() {
			return fmt.Errorf("市场 %s 的交易时段无效", route.ID)
		}
		if route.CodeSource == CodeListZHBReport &&
			(route.Report == nil || route.Report.Member == "" || route.Report.Parser == "") {
			return fmt.Errorf("市场 %s 的报表来源缺少成员或解析器", route.ID)
		}
		keys[route.ID] = route
	}
	products := make(map[ID]ProductInfo, len(info.Products))
	for _, product := range info.Products {
		id := product.key(info.Prefix)
		route := routes[product.Exchange]
		if marketRoutes[id].ID != "" || (keys[id].ID != "" && keys[id].ID != route.ID) {
			return fmt.Errorf("重复定义品种市场 %s", id)
		}
		// 存储按路由键回读。共用路由使用某个品类键会排斥同一编号上的其他对象。
		if id == route.ID && len(route.objects) > 1 {
			return fmt.Errorf("多品种共用的路由 %s 不能使用品种键", id)
		}
		products[id], keys[id] = product, route.RouteInfo
	}
	if err := checkMarketNames(info, keys); err != nil {
		return err
	}
	prefixMarkets[info.Prefix] = entry
	maps.Copy(marketRoutes, keys)
	maps.Copy(productMarkets, products)
	// 共享简称只指向首条路由，其他路由仍可用各自的名称查询。
	exchangeNames[info.Prefix] = info.Routes[0].Exchange
	for ex, route := range routes {
		route.owner = entry
		exchangeRoutes[ex] = route
		if def, ok := exchangeDefs[ex]; ok && def.name != route.Name {
			delete(exchangeNames, marketNameKey(def.name))
		}
		if route.Name != "" {
			exchangeNames[marketNameKey(route.Name)] = ex
		}
		markets = append(markets, route.ID)
	}
	slices.Sort(markets)
	return nil
}

func validMarketKey(key string) bool {
	return key != "hi" && key != "unknown" && marketKey.MatchString(key)
}

func validRouteID(id ID) bool {
	for _, part := range strings.Split(id.String(), "/") {
		if !validMarketKey(part) {
			return false
		}
	}
	return true
}

func marketNameKey(name string) string { return strings.ToLower(name) }

// checkMarketNames checks aliases against both storage routes and product keys.
func checkMarketNames(info MarketInfo, keys map[ID]RouteInfo) error {
	for ex, def := range exchangeDefs {
		prefix, name := def.prefix, marketNameKey(def.name)
		if info.Prefix == name || (info.Prefix == prefix && info.Routes[0].Exchange != ex) {
			return fmt.Errorf("市场简称 %q 已用于协议市场 %d", info.Prefix, ex)
		}
		for _, route := range info.Routes {
			if ex == route.Exchange {
				if prefix != "" && info.Prefix != prefix {
					return fmt.Errorf("协议市场 %d 的简称须为 %s", ex, prefix)
				}
				continue
			}
			alias := marketNameKey(route.Name)
			if route.ID.String() == name || alias == name ||
				(prefix != "" && (route.ID.String() == prefix || alias == prefix)) {
				return fmt.Errorf("市场 %s 与协议市场 %d 的既有名称冲突", route.ID, ex)
			}
		}
	}
	for _, existing := range exchangeRoutes {
		name := marketNameKey(existing.Name)
		if info.Prefix == name || keys[ID(name)].ID != "" {
			return fmt.Errorf("市场键 %q 已用于协议市场 %d", name, existing.Exchange)
		}
		for _, route := range info.Routes {
			alias := marketNameKey(route.Name)
			if alias != "" && (alias == name || alias == existing.owner.info.Prefix) {
				return fmt.Errorf("市场名称 %q 已用于协议市场 %d", route.Name, existing.Exchange)
			}
		}
	}
	defaultExchange := info.Routes[0].Exchange
	for _, route := range info.Routes {
		alias := marketNameKey(route.Name)
		if route.Exchange != defaultExchange && alias == info.Prefix {
			return fmt.Errorf("市场 %s 与默认路由的简称 %q 冲突", route.ID, info.Prefix)
		}
		if alias == "" {
			continue
		}
		if existing, ok := marketRoutes[ID(alias)]; ok {
			return fmt.Errorf("市场名称 %q 已用于协议市场 %d", route.Name, existing.Exchange)
		}
		if other, ok := keys[ID(alias)]; ok && other.Exchange != route.Exchange {
			return fmt.Errorf("市场名称 %q 与市场键 %s 冲突", route.Name, alias)
		}
		for _, other := range info.Routes {
			if route.Exchange != other.Exchange && alias == marketNameKey(other.Name) {
				return fmt.Errorf("市场名称 %q 与路由 %s 冲突", route.Name, other.ID)
			}
		}
	}
	return nil
}

func cloneInfo(info MarketInfo) MarketInfo {
	info.Products = slices.Clone(info.Products)
	info.Routes = slices.Clone(info.Routes)
	for i := range info.Routes {
		info.Routes[i] = cloneRoute(info.Routes[i])
	}
	return info
}

func cloneRoute(info RouteInfo) RouteInfo {
	if info.Report != nil {
		report := *info.Report
		info.Report = &report
	}
	return info
}

func routeFor(ex Exchange) (registeredRoute, bool) {
	marketMu.RLock()
	defer marketMu.RUnlock()
	route, ok := exchangeRoutes[ex]
	return route, ok
}

// Identity identifies the registered definition of an application market.
// All routes of the same market share it. Built-in markets return an empty string.
func (m ID) Identity() string {
	if ex, ok := m.Exchange(); ok {
		route, _ := routeFor(ex)
		return route.owner.identity
	}
	return ""
}

// Products returns registered exchange/kind keys independently of storage routes.
func Products() []ID {
	marketMu.RLock()
	defer marketMu.RUnlock()
	return slices.Sorted(maps.Keys(productMarkets))
}

// Product looks up the product declared for a complete market key.
func (m ID) Product() (ProductInfo, bool) {
	marketMu.RLock()
	defer marketMu.RUnlock()
	p, ok := productMarkets[m]
	return p, ok
}

// Markets returns the registered configuration and storage keys in lexical order.
func Markets() []ID {
	marketMu.RLock()
	defer marketMu.RUnlock()
	return slices.Clone(markets)
}

// StandardExchanges returns exchanges supported by the standard wire protocol.
func StandardExchanges() []Exchange {
	marketMu.RLock()
	defer marketMu.RUnlock()
	var out []Exchange
	for _, id := range markets {
		if route := marketRoutes[id]; route.Protocol == ProtocolStandard {
			out = append(out, route.Exchange)
		}
	}
	slices.Sort(out)
	return out
}

// Exchange returns the wire identifier associated with this route or checked query key.
func (m ID) Exchange() (Exchange, bool) {
	marketMu.RLock()
	defer marketMu.RUnlock()
	route, ok := marketRoutes[m]
	return route.Exchange, ok
}

// DiscoversBlocks reports whether this market includes sector indices from block_zs.dat.
func (m ID) DiscoversBlocks() bool {
	marketMu.RLock()
	defer marketMu.RUnlock()
	return marketRoutes[m].DiscoverBlocks
}

// Info returns the logical market and all of its protocol routes.
func (m ID) Info() (MarketInfo, bool) {
	if ex, ok := m.Exchange(); ok {
		route, _ := routeFor(ex)
		return cloneInfo(route.owner.info), true
	}
	return MarketInfo{}, false
}
