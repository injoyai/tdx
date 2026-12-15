package tdx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/injoyai/ios/client"
	"github.com/injoyai/tdx/v2/protocol"
)

// KlineResp 是统一 K 线结果，Category 为实际协议周期，List 按时间升序排列。
type KlineResp struct {
	Instrument protocol.Instrument
	Category   uint8 // 实际发送的协议周期
	Count      int   // List 中的有效记录数
	List       []Kline
	Skipped    int `json:",omitempty"` // 单页中跳过的占位数，分页偏移增加 Count + Skipped
}

// Kline 是统一 K 线记录，Standard/Extended/RangeExtended 保留各来源的协议字段。
// 沪深北日内 K 线合页时，Time 和 Standard.Time 同步应用市场午休修正规则。
// 港股股票和基金的分钟 K 线数量以百股或百份为最小步长。Volume 为零时仍可能有成交额。
// 各市场即使 Volume 大于零，成交额除以成交量也可能超出该分钟的高低价范围。
type Kline struct {
	Time          string   // 源日期 YYYY-MM-DD，日内周期为 YYYY-MM-DD HH:MM
	Open          float64  // 开盘价，原币种/报价单位
	High          float64  // 最高价，原币种/报价单位
	Low           float64  // 最低价，原币种/报价单位
	Close         float64  // 收盘价/该周期最新价，原币种/报价单位
	Volume        int64    // 股票为股，可转债和期货为张；无可用成交量时为 0
	Amount        *float64 // 原币种成交额；nil 表示该市场和周期的成交额不可用
	Standard      *protocol.Kline
	Extended      *protocol.ExKline
	RangeExtended *protocol.ExRangeKline // 区间协议的持仓和结算价等原始字段
}

// Quote 是统一报价，价格使用品种原币种/报价单位，成交量及五档买卖量使用最小单位（股票为股，可转债和期货为张）。
// 无可用五档的品种保留行情摘要，Bid、Ask 及相应数量数组全零。
type Quote struct {
	Instrument protocol.Instrument
	PreClose   float64    // 昨收/昨结，原币种/报价单位
	Open       float64    // 开盘价，原币种/报价单位
	High       float64    // 最高价，原币种/报价单位
	Low        float64    // 最低价，原币种/报价单位
	Price      float64    // 最新价，原币种/报价单位
	Volume     int64      // 股票为股，可转债和期货为张
	Bid        [5]float64 // 买一至买五价格，原币种/报价单位
	BidVolume  [5]int64
	Ask        [5]float64 // 卖一至卖五价格，原币种/报价单位
	AskVolume  [5]int64
	Standard   *protocol.Quote
	Extended   *protocol.ExQuote
}

// MinuteResp 是统一分时结果，Date 保留历史查询日期，不推断夜盘日期。
type MinuteResp struct {
	Instrument protocol.Instrument
	Date       string // 请求日期 YYYYMMDD，不按行号推断夜盘日期
	Count      int
	List       []Minute
}

// Minute 是统一分时记录，Standard 或 Extended 保留对应协议的原始数据。
// 港股历史分时保留报文钟面，与分钟 K 线的标签可能不同。跨午休对齐时需核对交易时段。
type Minute struct {
	Time     string   // HH:MM
	Price    float64  // 分时价格，原币种/报价单位
	Volume   int64    // 股票为股，可转债和期货为张；标准指数缺量时为 0
	Amount   *float64 // 原币种成交额；标准指数分时从原始数量槽位换算，其他为 nil
	Standard *protocol.PriceNumber
	Extended *protocol.ExMinuteTick
}

// TradeResp 是统一分笔结果。实时和跨日查询的 Date 为空，历史分笔逐条保留请求日期。
type TradeResp struct {
	Instrument protocol.Instrument
	Date       string
	Count      int
	List       []Trade
}

// Trade 是统一分笔记录；价格尺度未确认时 Price 为 nil，原始值仍可从 Extended 读取。
type Trade struct {
	Date      string   // 历史请求日期 YYYYMMDD，实时分笔为空
	Time      string   // HH:MM:SS，源数据无秒时为 00
	Price     *float64 // 成交价/最新价，原币种/报价单位；扩展分笔尺度未知时为 nil，原值见 Extended.Price
	Volume    int64    // 股票为股，可转债和期货为张；标准指数缺量时为 0
	Amount    *float64 // 原币种成交额；标准指数分笔从原始数量槽位换算，其他为 nil
	Direction int      // 1 买，-1 卖，0 中性或方向未知
	Standard  *protocol.Trade
	Extended  *protocol.ExTradeTick
}

// Code 是指定市场的品种信息，价格精度等协议特有字段保留在 Standard 或 Extended 中。
type Code struct {
	Instrument protocol.Instrument
	Name       string
	Standard   *protocol.Code
	Extended   *protocol.ExInstrument
}

// CodeResp 是统一代码列表结果，Count 为本次返回数量，不是市场品种总数。
type CodeResp struct {
	Count int
	List  []Code
}

// Exchange 保留服务器市场编号；发现市场不表示统一行情路由已接入。
type Exchange struct {
	Market    uint16
	Name      string
	ShortName string
	Protocol  protocol.MarketProtocol
	Extended  *protocol.ExMarket
}

// MarketClient 统一业务入口，分别路由到 StConn 和 ExConn；每类协议最多一条连接。
type MarketClient struct {
	*queries
	*marketState
	requestCtx context.Context
}

// marketState is shared by request views; connection ownership stays with the client.
type marketState struct {
	mu         sync.Mutex
	dialGate   [2]chan struct{}
	dialing    sync.WaitGroup
	links      [2]protocolClient
	dial       [2]func(context.Context) (protocolClient, error)
	lifecycle  context.Context
	cancel     context.CancelFunc
	timeout    time.Duration
	timeoutSet bool
	closed     bool
	closeDone  chan struct{}
	closeErr   error
}

// NewClient 不立即联网；首次访问某类市场时连接，对应错误由查询方法返回。
// options 应用于两类底层连接，例如 WithRedial(false)、WithLevel(LevelNone)。
func NewClient(options ...client.Option) Client {
	return newMarketClient(options...)
}

func newMarketClient(options ...client.Option) *MarketClient {
	op := append([]client.Option(nil), options...)
	ctx, cancel := context.WithCancel(context.Background())
	c := &MarketClient{
		marketState: &marketState{
			lifecycle: ctx,
			dialGate:  [2]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1)},
			cancel:    cancel,
			dial: [2]func(context.Context) (protocolClient, error){
				func(initial context.Context) (protocolClient, error) {
					return dialStContexts(ctx, initial, NewRangeDial(hostAddrs(Hosts, Hosts, stPort)), append([]client.Option{WithRedial()}, op...)...)
				},
				func(initial context.Context) (protocolClient, error) {
					return dialExContexts(ctx, initial, NewRangeDial(hostAddrs(ExHosts, ExHosts, ExPort)), append([]client.Option{WithRedial()}, op...)...)
				},
			},
			closeDone: make(chan struct{}),
		},
	}
	c.queries = &queries{source: c}
	return c
}

func (c *MarketClient) connection(ex protocol.Exchange) (protocolClient, error) {
	info, ok := ex.Route()
	if !ok {
		return nil, fmt.Errorf("行情市场 %d 尚未接入统一 Client", ex)
	}
	return c.connectionForProtocol(info.Protocol)
}

func (c *MarketClient) connectionForProtocol(kind protocol.MarketProtocol) (protocolClient, error) {
	index := 0
	if kind == protocol.ProtocolExtended {
		index = 1
	}
	ctx := c.requestContext()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case c.dialGate[index] <- struct{}{}:
		defer func() { <-c.dialGate[index] }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.lifecycle.Done():
		return nil, net.ErrClosed
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, net.ErrClosed
	}
	if link := c.links[index]; link != nil {
		c.mu.Unlock()
		return WithContext(ctx, link).(protocolClient), nil
	}
	// 注册与关闭标记共用锁，Close 开始等待后不会再新增建连任务。
	c.dialing.Add(1)
	c.mu.Unlock()
	defer c.dialing.Done()
	link, err := c.dial[index](ctx)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		if clientOrNil(link) != nil {
			closeErr := link.Close()
			c.mu.Lock()
			c.closeErr = errors.Join(c.closeErr, closeErr)
			c.mu.Unlock()
		}
		return nil, net.ErrClosed
	}
	defer c.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("%s 行情连接: %w", kind, err)
	}
	if clientOrNil(link) == nil || (link.protocol() == protocol.ProtocolExtended) != (index == 1) {
		if clientOrNil(link) != nil {
			_ = link.Close()
		}
		return nil, fmt.Errorf("%s 行情连接协议不匹配或为空", kind)
	}
	if c.timeoutSet {
		link.SetTimeout(c.timeout)
	}
	c.links[index] = link
	return WithContext(ctx, link).(protocolClient), nil
}

// SetTimeout 同时设置已有连接和后续新建连接的请求超时。
func (c *MarketClient) SetTimeout(t time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timeout = t
	c.timeoutSet = true
	for _, link := range c.links {
		if link != nil {
			link.SetTimeout(t)
		}
	}
}

// Close 禁止再次建连，并等待两类底层连接关闭；可重复或并发调用。
func (c *MarketClient) Close() error {
	c.mu.Lock()
	if c.closed {
		done := c.closeDone
		c.mu.Unlock()
		<-done
		return c.closeErr
	}
	c.closed = true
	c.cancel()
	links := c.links
	c.mu.Unlock()
	var err error
	for _, link := range links {
		if link != nil {
			err = errors.Join(err, link.Close())
		}
	}
	c.dialing.Wait()
	c.mu.Lock()
	c.closeErr = errors.Join(c.closeErr, err)
	close(c.closeDone)
	c.mu.Unlock()
	return c.closeErr
}

func instrumentInfo(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return i, protocol.InstrumentRules{}, err
	}
	info, ok := i.Rules()
	if !ok {
		return i, info, fmt.Errorf("行情市场 %d 尚未接入统一 Client", i.Exchange)
	}
	return i, info, nil
}

// 标准行情可在首次建连前校验换算规则。扩展行情的代码归属可能需要在线确认。
func (c *MarketClient) quoteConnection(code string, check func(protocol.Instrument, protocol.InstrumentRules) error) (protocolClient, error) {
	kind, err := protocol.QuoteProtocol(code)
	if err != nil {
		return nil, err
	}
	if kind == protocol.ProtocolStandard && check != nil {
		i, info, err := instrumentInfo(code)
		if err != nil {
			return nil, err
		}
		if err := check(i, info); err != nil {
			return nil, err
		}
	}
	return c.connectionForProtocol(kind)
}

func (c *MarketClient) instrument(code string) (protocol.Instrument, protocol.InstrumentRules, error) {
	kind, err := protocol.QuoteProtocol(code)
	if err != nil {
		return protocol.Instrument{}, protocol.InstrumentRules{}, err
	}
	if kind == protocol.ProtocolStandard {
		return instrumentInfo(code)
	}
	link, err := c.connectionForProtocol(kind)
	if err != nil {
		return protocol.Instrument{}, protocol.InstrumentRules{}, err
	}
	return link.instrument(code)
}

// GetKline 使用公开 TypeKline* 常量；日线和一分钟别名按市场配置映射。
func (c *MarketClient) GetKline(category uint8, code string, start, count uint16) (*KlineResp, error) {
	return c.klinePage(category, code, uint32(start), count)
}

func (c *MarketClient) klinePage(category uint8, code string, start uint32, count uint16) (*KlineResp, error) {
	if err := klineBounds(category, count); err != nil {
		return nil, err
	}
	link, err := c.klineConnection(code, category, protocol.KlinePage)
	if err != nil {
		return nil, err
	}
	return link.klinePage(category, code, start, count)
}

func (c *MarketClient) klineConnection(code string, category uint8, mode protocol.KlineMode) (protocolClient, error) {
	return c.quoteConnection(code, func(i protocol.Instrument, info protocol.InstrumentRules) error {
		_, err := klineVolumeScale(i, info.Kline(category, mode))
		return err
	})
}

// quoteRoute 离线校验已知品种。需要在线确认归属时只确定协议，留给扩展连接探测。
func quoteRoute(code string) (protocol.Instrument, protocol.MarketProtocol, error) {
	i, err := protocol.ResolveInstrument(code, nil)
	if err != nil {
		kind, err := protocol.QuoteProtocol(code)
		return protocol.Instrument{}, kind, err
	}
	route, _ := i.Exchange.Route()
	_, err = volumeScale(i)
	return i, route.Protocol, err
}

// GetQuote 保持输入顺序（包括重复代码）；任一请求失败返回错误，不返回部分结果。
func (c *MarketClient) GetQuote(codes ...string) ([]Quote, error) {
	type batch struct {
		kind    protocol.MarketProtocol
		link    protocolClient
		codes   []string
		indexes []int
	}
	standard := batch{kind: protocol.ProtocolStandard}
	extended := batch{kind: protocol.ProtocolExtended}
	for j, code := range codes {
		_, kind, err := quoteRoute(code)
		if err != nil {
			return nil, err
		}
		group := &standard
		if kind == protocol.ProtocolExtended {
			group = &extended
		}
		group.indexes = append(group.indexes, j)
		group.codes = append(group.codes, code)
	}
	// 2 字节通讯类型 + 10 字节固定请求体 + 每个标准品种 7 字节。
	if len(standard.codes) > (65535-12)/7 {
		return nil, errors.New("标准报价请求超过协议 uint16 帧长上限")
	}
	for _, group := range []*batch{&standard, &extended} {
		if len(group.codes) == 0 {
			continue
		}
		link, err := c.connectionForProtocol(group.kind)
		if err != nil {
			return nil, err
		}
		group.link = link
	}
	// 先由扩展连接完成归属探测并复用报价，探测失败时不发送标准报价。
	out := make([]Quote, len(codes))
	for _, group := range []*batch{&extended, &standard} {
		if group.link == nil {
			continue
		}
		quotes, err := group.link.GetQuote(group.codes...)
		if err != nil {
			return nil, err
		}
		for j, q := range quotes {
			out[group.indexes[j]] = q
		}
	}
	return out, nil
}

// GetQuoteList 按扩展市场分页查询列表，与按指定证券查询的 GetQuote 分开。
func (c *MarketClient) GetQuoteList(market, category uint8, start, count uint16) ([]protocol.QuoteListItem, error) {
	ex, err := quoteListRoute(market, category)
	if err != nil {
		return nil, err
	}
	link, err := c.connection(ex)
	if err != nil {
		return nil, err
	}
	return link.GetQuoteList(market, category, start, count)
}

func (c *MarketClient) minutePage(date, code string) (*MinuteResp, error) {
	link, err := c.quoteConnection(code, func(i protocol.Instrument, info protocol.InstrumentRules) error {
		return checkTickRule(i, "分时", info.TimeShare)
	})
	if err != nil {
		return nil, err
	}
	return link.minutePage(date, code)
}

func (c *MarketClient) tradePage(date, code string, start, count uint16) (*TradeResp, error) {
	// 分笔在 tradeInstrument 中已校验，历史查询也会先校验再检查日线。
	link, err := c.quoteConnection(code, nil)
	if err != nil {
		return nil, err
	}
	return link.tradePage(date, code, start, count)
}

// GetCode 的 start 是指定市场内的偏移；标准协议每次最多返回 1000 项。
func (c *MarketClient) GetCode(ex protocol.Exchange, start uint32, count uint16) (*CodeResp, error) {
	if err := codePageBounds(ex, start, count); err != nil {
		return nil, err
	}
	link, err := c.connection(ex)
	if err != nil {
		return nil, err
	}
	return link.GetCode(ex, start, count)
}

// GetCodeAll 返回指定市场的全部品种，协议扫描由对应客户端完成。
func (c *MarketClient) GetCodeAll(ex protocol.Exchange) (*CodeResp, error) {
	link, err := c.connection(ex)
	if err != nil {
		return nil, err
	}
	return link.GetCodeAll(ex)
}

// GetInstruments 通过扩展连接获取全局品种表，不触发标准连接。
func (c *MarketClient) GetInstruments() ([]protocol.ExInstrument, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolExtended)
	if err != nil {
		return nil, err
	}
	return link.GetInstruments()
}

// GetCount 返回指定市场数量，扩展协议全局计数不能直接替代单市场数量。
func (c *MarketClient) GetCount(ex protocol.Exchange) (int, error) {
	link, err := c.connection(ex)
	if err != nil {
		return 0, err
	}
	return link.GetCount(ex)
}

// GetMarkets 合并内置标准市场和扩展服务器市场表；扩展发现失败时返回错误。
func (c *MarketClient) GetMarkets() ([]Exchange, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolExtended)
	if err != nil {
		return nil, err
	}
	r, err := link.GetMarkets()
	if err != nil {
		return nil, err
	}
	return append(standardMarkets(), r...), nil
}

// GetKlineRange 查询包含两端日期的一分钟线，由对应协议客户端读取。
func (c *MarketClient) GetKlineRange(code, startDate, endDate string) (*KlineResp, error) {
	if _, _, err := klineRangeDates(startDate, endDate); err != nil {
		return nil, err
	}
	link, err := c.klineConnection(code, protocol.TypeKlineMinute, protocol.KlineRange)
	if err != nil {
		return nil, err
	}
	return link.GetKlineRange(code, startDate, endDate)
}

func (c *MarketClient) GetBlockData(file string) ([]*protocol.Block, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetBlockData(file)
}

func (c *MarketClient) GetBlockDataWithIndex(file string) ([]*protocol.Block, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetBlockDataWithIndex(file)
}

func (c *MarketClient) GetBlockFileRaw(file string) ([]byte, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetBlockFileRaw(file)
}

func (c *MarketClient) GetCallAuction(code string) (*protocol.CallAuctionResp, error) {
	if _, err := standardInstrument(code); err != nil {
		return nil, err
	}
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetCallAuction(code)
}

func (c *MarketClient) GetCompanyCategory(code string) ([]protocol.CompanyCategory, error) {
	if _, err := standardInstrument(code); err != nil {
		return nil, err
	}
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetCompanyCategory(code)
}

func (c *MarketClient) GetCompanyContent(code, filename string, start, length uint32) (string, error) {
	if _, err := standardInstrument(code); err != nil {
		return "", err
	}
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return "", err
	}
	return link.GetCompanyContent(code, filename, start, length)
}

func (c *MarketClient) GetETFCodeAll() ([]string, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetETFCodeAll()
}

func (c *MarketClient) GetFinanceInfo(code string) (*protocol.FinanceInfo, error) {
	if _, err := protocol.MFinance.ParseInstrument(code); err != nil {
		return nil, err
	}
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetFinanceInfo(code)
}

func (c *MarketClient) GetGbbq(code string) (*protocol.GbbqResp, error) {
	if _, err := standardInstrument(code); err != nil {
		return nil, err
	}
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetGbbq(code)
}

func (c *MarketClient) GetGbbqAll() (map[string][]*protocol.Gbbq, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetGbbqAll()
}

func (c *MarketClient) GetIndexCodeAll() ([]string, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetIndexCodeAll()
}

func (c *MarketClient) GetReportFile(file string) ([]byte, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetReportFile(file)
}

func (c *MarketClient) GetSpBlock() ([]*protocol.SpBlock, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetSpBlock()
}

func (c *MarketClient) GetStockCodeAll() ([]string, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetStockCodeAll()
}

func (c *MarketClient) GetTdxBk() ([]*protocol.TdxBk, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetTdxBk()
}

func (c *MarketClient) GetTdxHy() ([]*protocol.TdxHy, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetTdxHy()
}

func (c *MarketClient) GetTdxStat() ([]*protocol.TdxStat, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetTdxStat()
}

func (c *MarketClient) GetTdxStat2() ([]*protocol.TdxStat2, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetTdxStat2()
}

func (c *MarketClient) GetTdxZs() ([]*protocol.TdxZs, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetTdxZs()
}

func (c *MarketClient) GetXgsg() ([]*protocol.TdxXgsg, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetXgsg()
}

func (c *MarketClient) GetZHBFiles() (map[string][]byte, error) {
	link, err := c.connectionForProtocol(protocol.ProtocolStandard)
	if err != nil {
		return nil, err
	}
	return link.GetZHBFiles()
}

func standardKline(k *protocol.Kline) Kline {
	amount := k.Amount
	return Kline{Time: k.Time.Format(protocol.TimeLayout), Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, Volume: k.Volume, Amount: &amount, Standard: k}
}

// Klines 复制标准 K 线并按每 100 个最小单位换算成交量，供指标和本地文件编码使用。
// 一分钟线使用中间件处理后的业务时间和量价。分钟金额缺失或成交量无法整除时返回错误。
func (r *KlineResp) Klines() (protocol.Klines, error) {
	if route, ok := r.Instrument.Exchange.Route(); !ok || route.Protocol != protocol.ProtocolStandard {
		return nil, errors.New("扩展 K线不能转换为标准协议数据")
	}
	out := make(protocol.Klines, 0, len(r.List))
	for _, k := range r.List {
		if k.Standard == nil {
			return nil, errors.New("缺少标准 K线原始数据")
		}
		if k.Volume < 0 {
			return nil, fmt.Errorf("%s 成交量 %d 不能为负数", k.Time, k.Volume)
		}
		if k.Volume%protocol.SharesPerLot != 0 {
			return nil, fmt.Errorf("%s 成交量 %d 不能被 %d 整除，请直接使用 List 中的成交量", k.Time, k.Volume, protocol.SharesPerLot)
		}
		copy := *k.Standard
		copy.Volume = protocol.FromShares(k.Volume)
		// 只有一分钟查询执行分钟中间件，原始 Standard 保留给 StandardResponse。
		if r.Category == protocol.TypeKlineMinute || r.Category == protocol.TypeKlineMinute2 {
			if k.Amount == nil {
				return nil, fmt.Errorf("%s 缺少成交额，无法转换为标准 K 线", k.Time)
			}
			at, err := time.ParseInLocation(protocol.TimeLayout, k.Time, protocol.Location())
			if err != nil {
				return nil, err
			}
			copy.Time, copy.Amount = at, *k.Amount
			copy.Open, copy.High, copy.Low, copy.Close = k.Open, k.High, k.Low, k.Close
			if len(out) > 0 {
				copy.Last = out[len(out)-1].Close
			}
		}
		out = append(out, &copy)
	}
	return out, nil
}

// StandardResponse 返回结果中的标准协议记录及其单位，合页后保留已校正的时间和前收。
// 指标与本地文件编码需要整数手，使用 Klines。
func (r *KlineResp) StandardResponse() (*protocol.KlineResp, error) {
	if route, ok := r.Instrument.Exchange.Route(); !ok || route.Protocol != protocol.ProtocolStandard {
		return nil, errors.New("扩展 K线不能转换为标准协议数据")
	}
	if len(r.List) > 65535 {
		return nil, errors.New("累计记录数超过标准返回类型 uint16 上限")
	}
	out := &protocol.KlineResp{Count: uint16(len(r.List))}
	for _, k := range r.List {
		if k.Standard == nil {
			return nil, errors.New("缺少标准 K线原始数据")
		}
		out.List = append(out.List, k.Standard)
	}
	return out, nil
}

// StandardResponse 转换标准分时结果，保留原始数据并校验记录数与来源。
func (r *MinuteResp) StandardResponse() (*protocol.MinuteResp, error) {
	if route, ok := r.Instrument.Exchange.Route(); !ok || route.Protocol != protocol.ProtocolStandard {
		return nil, errors.New("扩展分时不能转换为标准协议数据")
	}
	if len(r.List) > 65535 {
		return nil, errors.New("累计记录数超过标准返回类型 uint16 上限")
	}
	out := &protocol.MinuteResp{Count: uint16(len(r.List))}
	for _, k := range r.List {
		if k.Standard == nil {
			return nil, errors.New("缺少标准分时原始数据")
		}
		out.List = append(out.List, *k.Standard)
	}
	return out, nil
}

// StandardResponse 返回标准分笔原始记录。Time 仅含 HH:MM，历史交易日从统一记录的 Date 获取。
func (r *TradeResp) StandardResponse() (*protocol.TradeResp, error) {
	if route, ok := r.Instrument.Exchange.Route(); !ok || route.Protocol != protocol.ProtocolStandard {
		return nil, errors.New("扩展分笔不能转换为标准协议数据")
	}
	if len(r.List) > 65535 {
		return nil, errors.New("累计记录数超过标准返回类型 uint16 上限")
	}
	out := &protocol.TradeResp{Count: uint16(len(r.List))}
	for _, k := range r.List {
		if k.Standard == nil {
			return nil, errors.New("缺少标准分笔原始数据")
		}
		out.List = append(out.List, k.Standard)
	}
	return out, nil
}
