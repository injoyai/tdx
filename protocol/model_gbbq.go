package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"time"
)

/*
根据官网的名称来,gbbq股本变迁

XDXR_CATEGORY_MAPPING = {
    1 : "除权除息",
    2 : "送配股上市",
    3 : "非流通股上市",
    4 : "未知股本变动",
    5 : "股本变化",
    6 : "增发新股",
    7 : "股份回购",
    8 : "增发新股上市",
    9 : "转配股上市",
    10 : "可转债上市",
    11 : "扩缩股",
    12 : "非流通股缩股",
    13 : "送认购权证",
    14 : "送认沽权证"
}


*/

type gbbq struct{}

func (m gbbq) Frame(code string) (*Frame, error) {
	exchange, number, err := DecodeCode(code)
	if err != nil {
		return nil, err
	}
	return m.FrameInstrument(Instrument{Exchange: exchange, Code: number}), nil
}

// FrameInstrument 使用已解析的标准证券构造股本变迁请求。
func (gbbq) FrameInstrument(i Instrument) *Frame {
	return &Frame{
		Control: Control01,
		Type:    TypeGbbq,
		Data:    append([]byte{0x01, 0x00, i.Exchange.Uint8()}, i.Code...),
	}
}

func (gbbq) Decode(bs []byte) (*GbbqResp, error) {

	if len(bs) < 11 {
		return nil, errors.New("数据长度不足")
	}

	count := Uint16(bs[9:11])
	if len(bs)-11 < int(count)*29 {
		return nil, io.ErrUnexpectedEOF
	}
	resp := &GbbqResp{
		Count: count,
		List:  make([]*Gbbq, 0, count),
	}
	identity := [7]byte(bs[2:9])
	code := (Instrument{Exchange: Exchange(identity[0]), Code: string(identity[1:])}).QueryCode()
	bs = bs[11:]

	for i := uint16(0); i < count; i++ {
		if [7]byte(bs) != identity {
			return nil, fmt.Errorf("股本变迁记录 %d 的品种与响应头不一致: 预期 %s，收到 %d.%q", i, code, bs[0], bs[1:7])
		}
		at, err := decodeTime([4]byte(bs[8:12]), TypeKlineDay)
		if err != nil {
			return nil, fmt.Errorf("股本变迁记录 %d: %w", i, err)
		}
		g := &Gbbq{
			Code:     code,
			Time:     at,
			Category: int(bs[12]),
		}
		bs = bs[13:]
		switch g.Category {
		case 1:
			//fenhong, peigujia, songzhuangu, peigu  = struct.unpack("<ffff", body_buf[pos: pos + 16])
			g.C1 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[0:4])))
			g.C2 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[4:8])))
			g.C3 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[8:12])))
			g.C4 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[12:16])))

		case 11, 12:
			// (_, _, suogu, _) = struct.unpack("<IIfI", body_buf[pos: pos + 16])
			g.C3 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[8:12])))

		case 13, 14:
			//  xingquanjia, _, fenshu, _ = struct.unpack("<fIfI", body_buf[pos: pos + 16])
			g.C1 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[0:4])))
			g.C3 = float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[8:12])))

		default:
			//panqianliutong_raw, qianzongguben_raw, panhouliutong_raw, houzongguben_raw = struct.unpack("<IIII", body_buf[pos: pos + 16])
			//panqianliutong = _get_v(panqianliutong_raw)
			//panhouliutong = _get_v(panhouliutong_raw)
			//qianzongguben = _get_v(qianzongguben_raw)
			//houzongguben = _get_v(houzongguben_raw)
			g.C1 = float32Value(Uint32(bs[0:4])) * 1e4
			g.C2 = float32Value(Uint32(bs[4:8])) * 1e4
			g.C3 = float32Value(Uint32(bs[8:12])) * 1e4
			g.C4 = float32Value(Uint32(bs[12:16])) * 1e4
		}
		for j, v := range [...]float64{g.C1, g.C2, g.C3, g.C4} {
			if !isFinite(v) {
				return nil, fmt.Errorf("股本变迁记录 %d 的 C%d 无效: %v", i, j+1, v)
			}
		}
		bs = bs[16:]
		resp.List = append(resp.List, g)
	}

	return resp, nil
}

type GbbqResp struct {
	Count uint16
	List  []*Gbbq
}

type Gbbq struct {
	Code     string
	Time     time.Time //15:00,注意判断逻辑
	Category int       //2, 3, 5, 7, 8, 9, 10
	C1       float64
	C2       float64
	C3       float64
	C4       float64
}

func (g *Gbbq) IsEquity() bool {
	switch g.Category {
	case 2, 3, 5, 7, 8, 9, 10:
		return true
	}
	return false
}

func (g *Gbbq) IsXRXD() bool {
	switch g.Category {
	case 1:
		return true
	}
	return false
}

func (g *Gbbq) Equity() *Equity {
	return &Equity{
		Category: g.Category,
		Code:     g.Code,
		Time:     g.Time,
		Float:    int64(g.C3),
		Total:    int64(g.C4),
	}
}

// eventDecimal 将报文的 float32 还原为可往返的最短十进制值。
// 调用方提供的更高精度事件不降为 float32。
func eventDecimal(v float64) float64 {
	if v == 0 || float64(float32(v)) != v {
		return v
	}
	d, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', -1, 32), 64)
	return d
}

func (g *Gbbq) XRXD() *XRXD {
	return &XRXD{
		Code:        g.Code,
		Time:        g.Time,
		Fenhong:     eventDecimal(g.C1),
		Peigujia:    eventDecimal(g.C2),
		Songzhuangu: eventDecimal(g.C3),
		Peigu:       eventDecimal(g.C4),
	}
}

type Equity struct {
	Category int       //2, 3, 5, 7, 8, 9, 10
	Code     string    //例sh.600000
	Time     time.Time //时间
	Float    int64     //流通股本,单位股
	Total    int64     //总股本,单位股
}

// Turnover 换手率,传入股,通达信获取的一般是手,注意
func (e *Equity) Turnover(volume int64) float64 {
	return (float64(volume) / float64(e.Float)) * 100
}

/*
XRXD
除权 ex-rights
除息 ex-dividend
*/
type XRXD struct {
	Code        string    //例sh.600000
	Time        time.Time //时间
	Fenhong     float64   //分红,10股分n元
	Peigujia    float64   // 配股价，元/股
	Songzhuangu float64   //送转股
	Peigu       float64   //配股
}

// Pre 计算除权除息参考价，p 与返回值均为元，不截断到厘；10元、10股分5元得到9.5元。
func (x *XRXD) Pre(p float64) float64 {
	if x == nil {
		return p
	}
	numerator := (p*10 - x.Fenhong) + (x.Peigu * x.Peigujia)
	denominator := 10 + x.Songzhuangu + x.Peigu
	if denominator == 0 {
		return p
	}
	return numerator / denominator
}

// mc 单个除权除息事件(category=1)的仿射系数:
//
//	m = (10 + 送转 + 配股) / 10   乘法因子(送股/转增/配股)
//	c = (分红 − 配股*配股价) / 10  每股净现金流出(分红减配股注入)
//
// 标准除权参考价(减法口径)与 XRXD.Pre 等价: P_adj = (P − c) / m。
func (x *XRXD) mc() (m, c *big.Rat) {
	fh, price := decimalRat(x.Fenhong), decimalRat(x.Peigujia)
	song, rights := decimalRat(x.Songzhuangu), decimalRat(x.Peigu)
	if fh == nil || price == nil || song == nil || rights == nil {
		return nil, nil
	}
	ten := big.NewRat(10, 1)
	m = new(big.Rat).Add(ten, song)
	m.Add(m, rights).Quo(m, ten)
	if m.Sign() == 0 {
		m.SetInt64(1)
	}
	c = new(big.Rat).Mul(price, rights)
	c.Sub(fh, c).Quo(c, ten)
	return
}

func decimalRat(v float64) *big.Rat {
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
	return r
}

type XRXDs []*XRXD

// Pre ks需要按时间从小到大
//
// 复权模型为【仿射变换】 price_adj = A*price_raw + B (不是纯比例缩放):
//   - A 由送股/转增/配股累积, B 由现金分红累积并随后续送配缩放。
//   - 纯比例口径在有现金分红时会系统性偏离通达信,
//     因此这里改为仿射, 与通达信桌面端逐分对齐。
//
// 关键: 事件按【日期位置】施加, 而不是按"ex-day 是否命中交易日"。
// 当 ex-day 落在停牌区间(股改/大比例转增连续停牌)时, 该日不在 ks 里,
// 旧实现会整体跳过该事件(或只施加一个), 污染该 ex-day 及之前所有历史的复权因子。
// 正确做法: 自今向过去遍历交易日, 把所有 exday > 当前交易日 且尚未施加的事件【依次复合】,
// 同一停牌缺口内的多个事件自动合成 m=m1*m2、加法项链式缩放。
func (xs XRXDs) Pre(ks []*Kline) PreKlines {
	if len(ks) == 0 {
		return PreKlines{}
	}

	//排序
	sort.Slice(xs, func(i, j int) bool {
		return xs[i].Time.Before(xs[j].Time)
	})
	sort.Slice(ks, func(i, j int) bool {
		return ks[i].Time.Before(ks[j].Time)
	})

	ls := make(PreKlines, len(ks))
	for i, k := range ks {
		// 把全部 ex-day 事件挂到每个 PreKline 上(共享同一切片),
		// 供 Factors() 按"日期位置"复合; 不依赖 ex-day 是否命中交易日, 故停牌缺口内的
		// 多个事件都不会丢失。
		ls[i] = &PreKline{Kline: k, events: xs}
	}

	return ls
}

type PreKline struct {
	*Kline
	events XRXDs // 该股全部除权除息事件(按时间升序), 各 PreKline 共享同一引用
}

type PreKlines []*PreKline

// Factors 计算每个交易日的仿射复权系数(前复权 QFQMul/QFQAdd, 后复权 HFQMul/HFQAdd)。
//
// 事件与日线均按东八区交易日期比较，日线 00:00 与事件 15:00 属同一交易日，不因时刻不同而分属不同生效阶段。
//
// QFQ(前复权): 锚定最新交易日 A=1,B=0, 自今向过去回溯, 遇 ex-day:
//
//	A <- A / m ; B <- B - A_new * c
//
// HFQ(后复权): 锚定最早交易日 (A0,B0)=最早日的 QFQ 系数, hfq = (qfq - B0) / A0,
// 即对任意 raw 价: hfq_price = (A/A0)*raw + (B-B0)/A0。
//
// 复权价 = round_half_up(QFQMul*raw + QFQAdd) , 由 Factor.QFQPrice / HFQPrice 完成。
//
// ───────── 已知无法对齐的特例(诚实记录) ─────────
// 600519 茅台 2006-05-26 开盘: 本算法 qfq=-260.97, 通达信桌面端=-260.98(差 0.005)。
// 该日 raw 开盘两端均=39.49; 用 50 位高精度重算 B 仍差 0.00505, 是真实差异而非浮点漂移;
// fenhong 量化偏差均 <1e-4。任何"逐 ex-day 把因子 round 到 N 位"的模型虽能凑中此点,
// 却会打坏已核对正确的 2006-04-25 收盘(-260.48 → -260.42)。
// 故这是通达信桌面端对该股改停牌簇边界日的【孤立内部处理差异】, 统一规则无法复现,
// 仅记录、不做硬编码补丁。其余样本(含 000651 股改、002626 多次送转)均逐分对齐。
func (ks PreKlines) Factors() []*Factor {
	if len(ks) == 0 {
		return []*Factor(nil)
	}

	sort.Slice(ks, func(i, j int) bool { return ks[i].Time.Before(ks[j].Time) })

	// 收集全部 ex-day 事件。来源为挂在 PreKline 上的完整事件切片(各 PreKline 共享),
	// 不依赖 ex-day 是否命中交易日 —— 这样停牌缺口内的多个事件都会被复合, 不丢失。
	//
	// 关键: 必须丢弃 ex-day 严格晚于【最新交易日】的事件。gbbq 里常含【已公告但尚未除权】
	// 的分红记录(ex-day 在未来), 这类事件还没生效。前复权锚定最新交易日 A=1,B=0,
	// 若把未来分红也施加进去, 会让最新日 B != 0, 整条历史被平移一个未发生的分红额。
	// 实例: 600887 gbbq 含 20260605 派9元(今日之后), 旧逻辑使全历史前复权偏低 0.90 元,
	// 与通达信/同花顺(均在除权日才生效)不符。
	type event struct {
		day  time.Time
		m, c *big.Rat
	}
	first, last := tradeDay(ks[0].Time), tradeDay(ks[len(ks)-1].Time)
	var events []event
	for _, x := range ks[0].events {
		day := tradeDay(x.Time)
		if day.After(first) && !day.After(last) {
			m, c := x.mc()
			events = append(events, event{day, m, c})
		}
	}

	// 只在跨越事件时合成精确系数。同一阶段的所有交易日共用转换结果。
	// 后复权从最早日正向复合逆变换，避免用已转成 float64 的前复权偏移相减。
	ls := make([]*Factor, len(ks))
	identity := &adjustment{a: big.NewRat(1, 1), b: new(big.Rat), mul: 1}
	h, j := identity, 0
	for i, k := range ks {
		day := tradeDay(k.Time)
		for j < len(events) && !events[j].day.After(day) {
			h = h.compose(events[j].m, events[j].c, true)
			j++
		}
		ls[i] = &Factor{Time: k.Time, Last: k.Last, HFQMul: h.mul, HFQAdd: h.add, hfq: h}
	}

	q := identity
	j = len(events) - 1
	for i := len(ls) - 1; i >= 0; i-- {
		day := tradeDay(ls[i].Time)
		for j >= 0 && events[j].day.After(day) {
			q = q.compose(events[j].m, events[j].c, false)
			j--
		}
		ls[i].QFQMul, ls[i].QFQAdd, ls[i].qfq = q.mul, q.add, q
	}
	return ls
}

// 同一复权阶段共享只读系数。保留分数可避免 25/27 这样的乘数
// 转成有限小数后，把恰好半分的结果变成略低于半分。
type adjustment struct {
	a, b     *big.Rat
	mul, add float64
}

func (f *adjustment) compose(m, c *big.Rat, inverse bool) *adjustment {
	if f.a == nil || m == nil {
		return &adjustment{mul: math.NaN(), add: math.NaN()}
	}
	a, b := new(big.Rat), new(big.Rat)
	if inverse {
		// 后复权复合 x*m+c。
		a.Mul(f.a, m)
		b.Mul(f.a, c).Add(f.b, b)
	} else {
		// 前复权复合 (x-c)/m。
		a.Quo(f.a, m)
		b.Mul(a, c).Sub(f.b, b)
	}
	mul, _ := a.Float64()
	add, _ := b.Float64()
	return &adjustment{a, b, mul, add}
}

// Factor 表示一个交易日的复权系数。由 Factors 生成时还保留精确系数，
// 仅用公开字段构造或反序列化时按所提供的十进制系数计算。
type Factor struct {
	Time time.Time //日期
	Last float64   // 昨收价，元；不是整数厘

	// 仿射复权系数: price_adj = round_half_up(Mul*price_raw + Add)
	QFQMul float64 //前复权乘法因子 A
	QFQAdd float64 //前复权加法偏移 B(单位:元)
	HFQMul float64 //后复权乘法因子
	HFQAdd float64 //后复权加法偏移(单位:元)

	qfq, hfq *adjustment
}

// QFQPrice 计算前复权价；raw 与返回值均为元，结果四舍五入到分。
func (f *Factor) QFQPrice(raw float64) float64 {
	return f.qfq.price(raw, f.QFQMul, f.QFQAdd)
}

// HFQPrice 计算后复权价；raw 与返回值均为元，结果四舍五入到分。
func (f *Factor) HFQPrice(raw float64) float64 {
	return f.hfq.price(raw, f.HFQMul, f.HFQAdd)
}

// 远离半分时直接取整。半分附近按原价和因子的十进制值重算，
// 误差界只选择计算路径，不对价格加偏移，避免把略低于半分的值抬高。
func (f *adjustment) price(raw, mul, add float64) float64 {
	cents := math.FMA(raw, mul, add) * 100
	rounded := math.Round(cents)
	// 包括三个输入的表示误差、融合乘加及换算成分的舍入误差。
	bound := (math.Abs(raw*mul) + math.Abs(add)) * 100 * 0x1p-50
	if 0.5-math.Abs(cents-rounded) <= bound {
		v := decimalRat(raw)
		if f != nil && f.mul == mul && f.add == add {
			v.Mul(v, f.a).Add(v, f.b)
		} else {
			v.Mul(v, decimalRat(mul)).Add(v, decimalRat(add))
		}
		price, _ := strconv.ParseFloat(v.FloatString(2), 64)
		return price
	}
	return rounded / 100
}

// tradeDay 返回 t 在东八区标准行情下的交易日零点，仅用于按交易日比较，不修改输入时间。
func tradeDay(t time.Time) time.Time {
	t = t.In(Location())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Location())
}

// ApplyQFQ 用前复权因子 fs 按日期对齐, 把不复权日线 ks 整段转为前复权日线。
// OHLC 按当日因子复权，昨收按上一交易日因子复权，缺失昨收保留零值。
// 首日缺少前一交易日因子时沿用当日因子。价格四舍五入到分，成交量/额不变。
// fs 由 (XRXDs).Pre(ks).Factors() 或 Gbbq.GetFactors 生成。返回新切片, 不改原 ks。
func ApplyQFQ(ks Klines, fs []*Factor) Klines { return applyFQ(ks, fs, (*Factor).QFQPrice) }

// ApplyHFQ 用后复权因子把不复权日线整段转为后复权日线。见 ApplyQFQ。
func ApplyHFQ(ks Klines, fs []*Factor) Klines { return applyFQ(ks, fs, (*Factor).HFQPrice) }

// ApplyQFQFull 与 ApplyQFQ 的用法相同，价格保留 float64 计算结果，不舍入到分。
func ApplyQFQFull(ks Klines, fs []*Factor) Klines {
	return applyFQ(ks, fs, func(f *Factor, raw float64) float64 {
		return math.FMA(raw, f.QFQMul, f.QFQAdd)
	})
}

// ApplyHFQFull 与 ApplyHFQ 的用法相同，价格保留 float64 计算结果，不舍入到分。
func ApplyHFQFull(ks Klines, fs []*Factor) Klines {
	return applyFQ(ks, fs, func(f *Factor, raw float64) float64 {
		return math.FMA(raw, f.HFQMul, f.HFQAdd)
	})
}

func applyFQ(ks Klines, fs []*Factor, price func(*Factor, float64) float64) Klines {
	// 调用方可传入完整因子和截取后的日线。按因子日期衔接昨收，
	// 避免把除权日的新因子用于除权前的收盘价。
	earlier := func(i, j int) bool { return fs[i].Time.Before(fs[j].Time) }
	if !sort.SliceIsSorted(fs, earlier) {
		fs = append([]*Factor(nil), fs...)
		sort.SliceStable(fs, earlier)
	}
	fm := make(map[time.Time]int, len(fs))
	for i, f := range fs {
		fm[tradeDay(f.Time)] = i
	}
	out := make(Klines, len(ks))
	for i, k := range ks {
		nk := *k
		if j, ok := fm[tradeDay(k.Time)]; ok {
			if k.Last != 0 {
				nk.Last = price(fs[max(0, j-1)], k.Last)
			}
			nk.Open = price(fs[j], k.Open)
			nk.High = price(fs[j], k.High)
			nk.Low = price(fs[j], k.Low)
			nk.Close = price(fs[j], k.Close)
		}
		out[i] = &nk
	}
	return out
}
