package tdx

import (
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

// DialClientFunc 创建行情客户端，创建方负责关闭其返回的资源。
type DialClientFunc func() (Client, error)

// KlineReader 是单页 K 线接口。
// 只读取 K 线的消费者无需依赖完整 Client。
type KlineReader interface {
	// GetKline 使用 protocol.TypeKline* 周期，start 从最新端偏移，count 为 1..800。
	// 单页保留报文顺序，日内时分按市场声明换算。按 Count + Skipped 推进偏移，两者均为零时已读到空页。
	// 标准指数日内 K 线的成交量不可用，Volume 为 0，原始字段保留在 Standard。
	GetKline(category uint8, code string, start, count uint16) (*KlineResp, error)
}

// Client 是 NewClient 返回的统一业务接口，按市场选择协议并按需建连。
// 使用单协议连接时，按所需能力选择 CommonClient、StClient 或 ExClient。
type Client interface {
	StClient
	ExClient
}

// CommonClient 是两种行情协议共有的查询和连接管理能力。
// 单协议连接收到其他协议的品种会返回错误，不会额外建连。
//
// code 使用点分隔市场键和代码，市场键不区分大小写，如 SH.600000、sh/stock.600000、us.ANT、cff.IF2609。
// 仅 sh、sz、bj 可直接拼接六位数字，如 sh600000、sz000001、bj899050。
// 显式传入 exchange 的方法使用该市场的代码主体。date 使用有效 YYYYMMDD。
// 统一结果的价格按品种原币种/报价单位表示，成交量和五档买卖量使用最小单位：股票为股，可转债和期货为张；
// Standard、Extended 和 RangeExtended 保留原始协议数据，未知尺度不推测换算。
type CommonClient interface {
	KlineReader
	// Close 结束整个客户端生命周期，关闭后不再重连或建立新连接。
	Close() error
	// GetCode 按指定市场内的偏移分页；start 从 0 开始，count 为 1..1000。
	// 扩展市场先扫描全局品种列表，再过滤和分页；沪深 start 不得超过 65535。
	GetCode(exchange protocol.Exchange, start uint32, count uint16) (*CodeResp, error)
	// GetCodeAll 获取指定市场的品种列表。沪深按实际返回条数翻页，空页结束。扩展市场按 GetInstruments 过滤。
	// 北交所在有效通达信报表后追加 bj/index 中间件补充的缺失指数，空报表返回错误。
	GetCodeAll(exchange protocol.Exchange) (*CodeResp, error)
	// GetCount 返回指定市场的品种数，扩展市场的数量按完整列表过滤统计。
	GetCount(exchange protocol.Exchange) (int, error)
	// GetHistoryMinute 获取指定日期的分时数据，date 格式为 YYYYMMDD。
	// 声明 SourceTimeZone 的扩展市场返回市场当地时分，原始分钟编号保留在 Extended。
	GetHistoryMinute(date, code string) (*MinuteResp, error)
	// GetHistoryTrade 获取指定日期的一页分笔；start 从最新端偏移，count 为 1..2000。
	// 声明 SourceTimeZone 的扩展市场按当地时分返回，Date 保留请求日期。
	// 查询前检查该日期日线，无对应日线时返回空列表，检查失败则返回错误。
	GetHistoryTrade(date, code string, start, count uint16) (*TradeResp, error)
	// GetHistoryTradeBefore 从最早可用月线所在月份起，按日历读取到 before 的整日分笔。
	// calendar 必须匹配证券市场且非 nil。标准行情按固定东八区取交易日，结束边界沿用日历的 Range 语义。
	GetHistoryTradeBefore(code string, calendar TradingCalendar, before time.Time) (*TradeResp, error)
	// GetHistoryTradeDay 分页读取指定日期全部可用分笔；无对应日线时返回空列表。
	GetHistoryTradeDay(date, code string) (*TradeResp, error)
	// GetHistoryTradeFull 按指定市场日历读取截至当前时间的可用历史分笔。
	GetHistoryTradeFull(code string, calendar TradingCalendar) (*TradeResp, error)
	// GetKline15Minute 获取十五分钟 K 线的一页数据，分页参数同 GetKline。
	GetKline15Minute(code string, start, count uint16) (*KlineResp, error)
	// GetKline15MinuteAll 分页读取全部可用十五分钟 K 线，排序同 GetKlineUntil。
	GetKline15MinuteAll(code string) (*KlineResp, error)
	// GetKline15MinuteUntil 读取十五分钟 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKline15MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKline30Minute 获取三十分钟 K 线的一页数据，分页参数同 GetKline。
	GetKline30Minute(code string, start, count uint16) (*KlineResp, error)
	// GetKline30MinuteAll 分页读取全部可用三十分钟 K 线，排序同 GetKlineUntil。
	GetKline30MinuteAll(code string) (*KlineResp, error)
	// GetKline30MinuteUntil 读取三十分钟 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKline30MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKline5Minute 获取五分钟 K 线的一页数据，分页参数同 GetKline。
	GetKline5Minute(code string, start, count uint16) (*KlineResp, error)
	// GetKline5MinuteAll 分页读取全部可用五分钟 K 线，排序同 GetKlineUntil。
	GetKline5MinuteAll(code string) (*KlineResp, error)
	// GetKline5MinuteUntil 读取五分钟 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKline5MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKline60Minute 获取六十分钟 K 线的一页数据，分页参数同 GetKline。
	GetKline60Minute(code string, start, count uint16) (*KlineResp, error)
	// GetKline60MinuteAll 分页读取全部可用六十分钟 K 线，排序同 GetKlineUntil。
	GetKline60MinuteAll(code string) (*KlineResp, error)
	// GetKline60MinuteUntil 读取六十分钟 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKline60MinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineAll 分页读取指定周期的全部可用 K 线，合并规则同 GetKlineUntil。偏移超过上限时报错。
	GetKlineAll(category uint8, code string) (*KlineResp, error)
	// GetKlineDay 获取日 K 线的一页数据，分页参数同 GetKline。
	// 沪深可转债使用类型 4，List.Volume 为张，Standard.Volume 为每手 10 张的手数。
	GetKlineDay(code string, start, count uint16) (*KlineResp, error)
	// GetKlineDayAll 分页读取全部可用日 K 线，返回时间升序。
	GetKlineDayAll(code string) (*KlineResp, error)
	// GetKlineDayUntil 读取日 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKlineDayUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineMinute 获取一分钟 K 线的一页数据，分页参数同 GetKline。
	GetKlineMinute(code string, start, count uint16) (*KlineResp, error)
	// GetKlineMinuteAll 分页读取全部可用一分钟 K 线，排序同 GetKlineUntil，不拆分集合竞价。
	GetKlineMinuteAll(code string) (*KlineResp, error)
	// GetKlineMinuteUntil 按交易日执行品种声明的分钟中间件，跳过仅供 pull 使用的分笔补线。
	// stop 不能为空，检查中间件处理前的原生分钟。启用拆分时，命中首分钟仍保留拆出的两条记录。
	// 分笔无法与原生首分钟的价、量、额核对时，保留原 09:31 并返回零量额的 09:30 占位。
	// 如需保留原生首分钟，使用 GetKlineUntil(protocol.TypeKlineMinute, code, stop)。
	GetKlineMinuteUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineMonth 获取月 K 线的一页数据，分页参数同 GetKline。
	GetKlineMonth(code string, start, count uint16) (*KlineResp, error)
	// GetKlineMonthAll 分页读取全部可用月 K 线，返回时间升序。
	GetKlineMonthAll(code string) (*KlineResp, error)
	// GetKlineMonthUntil 读取月 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKlineMonthUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineQuarter 获取季 K 线的一页数据，分页参数同 GetKline。
	GetKlineQuarter(code string, start, count uint16) (*KlineResp, error)
	// GetKlineQuarterAll 分页读取全部可用季 K 线，返回时间升序。
	GetKlineQuarterAll(code string) (*KlineResp, error)
	// GetKlineQuarterUntil 读取季 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKlineQuarterUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineRange 获取包含两端日期的一分钟线。日期为 YYYYMMDD，扩展原始字段在 RangeExtended。
	// 排序及标准行情的午休时间修正同 GetKlineUntil。
	// 扩展行情续查响应首尾涉及的日期，按分钟去重。单日复核缺少已读分钟或请求失败时返回错误。
	// 扩展区间查询在连接就绪后默认共用一分钟超时。请求上下文的显式截止时间也约束首次建连。
	GetKlineRange(code, startDate, endDate string) (*KlineResp, error)
	// GetKlineUntil 由近到远分页，页内从新到旧调用非 nil 的 stop，直到首次命中。
	// 自动分页在标准连接使用 uint16 偏移，扩展连接使用 uint32。超限返回错误。
	// 同一时间仅检查偏移较小的页内最后一根。结果从命中记录开始，按交易顺序返回。
	// 声明 MinuteClockWrap 的市场按报文顺序返回日内线，同一日期内的时分可跨午夜。其他周期和市场按 Time 升序。
	// 扩展行情回调使用按市场声明换算的 Time。标准行情回调使用报文时间和页内 Standard.Last。
	// 合页时仅在返回结果中衔接前收，回调保留的页内昨收不变。
	// 沪深北日内合页结果中，前后相邻记录能确认午休错标时，将 13:00 修正为 11:30。
	GetKlineUntil(category uint8, code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineWeek 获取周 K 线的一页数据，分页参数同 GetKline。
	GetKlineWeek(code string, start, count uint16) (*KlineResp, error)
	// GetKlineWeekAll 分页读取全部可用周 K 线，返回时间升序。
	GetKlineWeekAll(code string) (*KlineResp, error)
	// GetKlineWeekUntil 读取周 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKlineWeekUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetKlineYear 获取年 K 线的一页数据，分页参数同 GetKline。
	GetKlineYear(code string, start, count uint16) (*KlineResp, error)
	// GetKlineYearAll 分页读取全部可用年 K 线，返回时间升序。
	GetKlineYearAll(code string) (*KlineResp, error)
	// GetKlineYearUntil 读取年 K 线至 stop 命中，包含命中记录，语义同 GetKlineUntil。
	GetKlineYearUntil(code string, stop func(Kline) bool) (*KlineResp, error)
	// GetMarkets 获取市场表；MarketClient 合并标准内置市场和扩展发现结果，单协议连接仅返回对应协议市场。
	// 发现市场不代表该市场已支持统一行情查询，扩展发现失败时返回错误。
	GetMarkets() ([]Exchange, error)
	// GetMinute 获取当日分时数据。没有交易日期，返回源时区的 HH:MM，不推断夜盘所属日期。
	GetMinute(code string) (*MinuteResp, error)
	// GetQuote 获取行情摘要及可用五档，保持输入顺序及重复代码；任一请求失败不返回部分结果。
	// 标准报价的 Standard.Kline.Time 为零值，不能用来判断报价新鲜度。
	GetQuote(codes ...string) ([]Quote, error)
	// GetTrade 获取一页实时分笔。start 从最新端偏移，count 为 1..1800。
	// Date 为空，Time 只含时分秒。休市时可能读到之前的成交。
	// 扩展实时分笔保留源时区的时分，市场分笔编码不含秒时补 00。
	// 扩展分笔的公共 Price 按市场换算，原始价格保留在 Extended.Price。
	GetTrade(code string, start, count uint16) (*TradeResp, error)
	// GetTradeAll 分页读取全部可用实时分笔，时间约定同 GetTrade。旧页在前，中途失败不返回部分结果。
	GetTradeAll(code string) (*TradeResp, error)
	// SetTimeout 设置单次请求超时，覆盖排队、发送和等待响应；MarketClient 同步应用到现有及后续连接。
	SetTimeout(t time.Duration)
}

// StClient 提供标准行情查询。标准专用方法保留 protocol 的返回类型和单位。
type StClient interface {
	CommonClient
	// GetBlockData 下载并解析标准板块文件，如 protocol.BlockFileGN。
	GetBlockData(file string) ([]*protocol.Block, error)
	// GetBlockDataWithIndex 获取标准板块，并按名称回填可匹配的板块指数代码。
	GetBlockDataWithIndex(file string) ([]*protocol.Block, error)
	// GetBlockFileRaw 下载标准板块或行业配置文件的原始字节。
	GetBlockFileRaw(file string) ([]byte, error)
	// GetCallAuction 获取标准证券的集合竞价快照。Time 仅含报文时分秒 HH:MM:SS，无法据此确定交易日。
	GetCallAuction(code string) (*protocol.CallAuctionResp, error)
	// GetCompanyCategory 获取标准证券的 F10 分类目录。
	GetCompanyCategory(code string) ([]protocol.CompanyCategory, error)
	// GetCompanyContent 按目录中的文件名、字节偏移和长度获取标准 F10 文本。
	GetCompanyContent(code, filename string, start, length uint32) (string, error)
	// GetETFCodeAll 获取沪深 ETF/LOF 代码，返回值带市场前缀。
	GetETFCodeAll() ([]string, error)
	// GetFinanceInfo 获取标准证券财务信息，不支持可转债。字段单位见 protocol.FinanceInfo。
	GetFinanceInfo(code string) (*protocol.FinanceInfo, error)
	// GetGbbq 获取标准证券的股本、除权除息记录，响应品种与请求不符时返回错误。
	GetGbbq(code string) (*protocol.GbbqResp, error)
	// GetGbbqAll 逐只查询标准股票的股本、除权除息记录，以带前缀代码为键。
	GetGbbqAll() (map[string][]*protocol.Gbbq, error)
	// GetIndexCodeAll 从沪深北证券列表中筛选指数，返回值带市场前缀。
	GetIndexCodeAll() ([]string, error)
	// GetReportFile 通过标准报表协议下载指定文件的原始字节。
	GetReportFile(file string) ([]byte, error)
	// GetSpBlock 从标准 zhb.zip 获取专业板块成分，包含部分大型指数成分。
	GetSpBlock() ([]*protocol.SpBlock, error)
	// GetStockCodeAll 获取沪深北股票代码，返回值带市场前缀。
	GetStockCodeAll() ([]string, error)
	// GetTdxBk 从标准 zhb.zip 解析 tdxbk.cfg，获取概念板块简称与全称。
	GetTdxBk() ([]*protocol.TdxBk, error)
	// GetTdxHy 解析标准 tdxhy.cfg，获取股票的通达信及申万行业归属。
	GetTdxHy() ([]*protocol.TdxHy, error)
	// GetTdxStat 从标准 zhb.zip 解析 tdxstat.cfg，获取个股综合统计指标。
	GetTdxStat() ([]*protocol.TdxStat, error)
	// GetTdxStat2 从标准 zhb.zip 解析 tdxstat2.cfg，获取资金流向及板块归属。
	GetTdxStat2() ([]*protocol.TdxStat2, error)
	// GetTdxZs 从标准 zhb.zip 解析 tdxzs.cfg，获取板块名称与指数代码的对应关系。
	GetTdxZs() ([]*protocol.TdxZs, error)
	// GetXgsg 从标准 zhb.zip 解析 xgsg.cfg，获取新股申购列表。
	GetXgsg() ([]*protocol.TdxXgsg, error)
	// GetZHBFiles 下载并解压标准 zhb.zip，返回文件名到原始字节的映射。
	GetZHBFiles() (map[string][]byte, error)
}

// ExClient 提供扩展行情查询，包括全局品种表和市场批量报价。
type ExClient interface {
	CommonClient
	// GetInstruments 重新扫描扩展服务器的全局品种表，不自动更新港股归属表。
	// 批量导入港股归属需显式调用 protocol.MarketHK.Use(protocol.WithInstruments(items))。
	// 报告总数高于实读数时，SDK 复查尾部后可返回实读列表并记录告警；其他缺页报错。
	GetInstruments() ([]protocol.ExInstrument, error)
	// GetQuoteList 获取扩展市场批量行情列表；category 2 为港股、3 为期货，保留原始字段及单位。
	GetQuoteList(market, category uint8, start, count uint16) ([]protocol.QuoteListItem, error)
}

var (
	_ Client   = (*MarketClient)(nil)
	_ StClient = (*StConn)(nil)
	_ ExClient = (*ExConn)(nil)
)
