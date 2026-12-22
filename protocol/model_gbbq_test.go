package protocol

import (
	"math"
	"testing"
	"time"
)

func TestXRXDEventPrecision(t *testing.T) {
	// 报文为 float32，业务事件保留可往返的十进制精度。外部提供的
	// float64 事件不应被强制转成 float32。
	g := Gbbq{Category: 1, C1: float64(float32(280.2423)), C2: 12.345678901,
		C3: float64(float32(1.2345)), C4: float64(float32(0.33))}
	want := XRXD{Fenhong: 280.2423, Peigujia: 12.345678901, Songzhuangu: 1.2345, Peigu: 0.33}
	if got := *g.XRXD(); got != want {
		t.Errorf("除权事件 %+v，期望 %+v", got, want)
	}
	// 同一组历史事件，加入 2026 年 6 月的现金分红，跨越前后复权的分价边界。
	g.Time = fixDate(20260626)
	g.C2, g.C3, g.C4 = 0, 0, 0
	xs := append(buildXRXDs(ev600519), g.XRXD())
	ks := append(buildKlines(kl600519), &Kline{Time: fixDate(20260629), Open: 1169, Low: 1151.01})
	fs := xs.Pre(ks).Factors()
	q, h := ApplyQFQ(ks, fs), ApplyHFQ(ks, fs)
	if first, last := q[0], h[len(h)-1]; first.Open != -313.04 || last.Open != 7614.93 || last.Low != 7522.89 {
		t.Errorf("前复权开盘 %v，后复权开盘及最低 %v %v", first.Open, last.Open, last.Low)
	}
}

func TestFactorHalfCent(t *testing.T) {
	f := Factor{QFQMul: 0.5, HFQMul: 1, HFQAdd: 0.005}
	for _, sign := range []float64{1, -1} {
		for _, tc := range []struct{ raw, want float64 }{
			{math.Nextafter(10.03, 0), 5.01},
			{10.03, 5.02},
			{math.Nextafter(10.03, 11), 5.02},
		} {
			if got := f.QFQPrice(sign * tc.raw); got != sign*tc.want {
				t.Errorf("QFQPrice(%v) = %v，期望 %v", sign*tc.raw, got, sign*tc.want)
			}
		}
	}
	if got := f.HFQPrice(1); got != 1.01 {
		t.Errorf("HFQPrice(1) = %v，期望 1.01", got)
	}
	fs := factorByDate(buildXRXDs(ev000651).Pre(buildKlines(kl000651)).Factors())
	if got := fs[20100713].QFQPrice(13.17); got != -18.55 {
		t.Errorf("前复权 -18.545 得到 %v，期望 -18.55", got)
	}
	if got := fs[20030627].HFQPrice(8.28); got != 32.04 {
		t.Errorf("后复权 32.035 得到 %v，期望 32.04", got)
	}
}

func TestFactorRepeatingMultiplier(t *testing.T) {
	// (10.18 - 0.001) / 1.08 = 9.425，乘数 25/27 不能用有限小数表示。
	ks := Klines{gbbqTestDay(20260105, 15, 10.18), gbbqTestDay(20260106, 15, 10)}
	xs := XRXDs{{Time: ks[1].Time, Fenhong: 0.01, Songzhuangu: 0.8}}
	f := *xs.Pre(ks).Factors()[0]
	if got := f.QFQPrice(10.18); got != 9.43 {
		t.Errorf("循环小数乘数得到 %v，期望 9.43", got)
	}
	if got := f.QFQPrice(math.Nextafter(10.18, 0)); got != 9.42 {
		t.Errorf("半分以下得到 %v，期望 9.42", got)
	}
	f.QFQMul, f.QFQAdd = 0.5, 0
	if got := f.QFQPrice(10.03); got != 5.02 {
		t.Errorf("修改系数后得到 %v，期望 5.02", got)
	}
}

func TestXRXDFQ(t *testing.T) {
	p := 10.0             //10元
	x := XRXD{Fenhong: 5} //10股分红5元
	p2 := x.Pre(p)
	if p2 != 9.5 {
		t.Fatal("复权价", p2)
	}
}

// ───────── 仿射复权 vs 通达信桌面端 实盘核对 ─────────
//
// 数据来源: 通达信不复权日线(.day) + gbbq category=1 事件;
// 期望值取自通达信桌面客户端前复权显示值(已人工核对)。
// 复权模型为仿射 price_qfq = round_half_up(QFQMul*raw + QFQAdd)。
//
// 覆盖: 纯派现 / 送股+派现 / 配股(peigujia>0) / 大比例送转 / 含停牌的股改复合事件。

type fixKline struct {
	date       int // YYYYMMDD
	o, h, l, c int // 价格, 单位厘(元*1000)
}

type fixEvent struct {
	date             int
	fh, pj, song, pg float64
}

func buildXRXDs(evs []fixEvent) XRXDs {
	xs := make(XRXDs, 0, len(evs))
	for _, e := range evs {
		xs = append(xs, &XRXD{
			Time:        fixDate(e.date),
			Fenhong:     e.fh,
			Peigujia:    e.pj,
			Songzhuangu: e.song,
			Peigu:       e.pg,
		})
	}
	return xs
}

func buildKlines(ks []fixKline) []*Kline {
	out := make([]*Kline, 0, len(ks))
	for _, k := range ks {
		out = append(out, &Kline{
			Time:  fixDate(k.date),
			Open:  float64(k.o) / 1000,
			High:  float64(k.h) / 1000,
			Low:   float64(k.l) / 1000,
			Close: float64(k.c) / 1000,
			Last:  float64(k.c) / 1000,
		})
	}
	return out
}

func fixDate(yyyymmdd int) time.Time {
	y := yyyymmdd / 10000
	m := (yyyymmdd / 100) % 100
	d := yyyymmdd % 100
	return time.Date(y, time.Month(m), d, 15, 0, 0, 0, time.Local)
}

func factorByDate(fs []*Factor) map[int]*Factor {
	m := make(map[int]*Factor, len(fs))
	for _, f := range fs {
		key := f.Time.Year()*10000 + int(f.Time.Month())*100 + f.Time.Day()
		m[key] = f
	}
	return m
}

const naN = -999999.0

func approxYuan(got float64, expYuan float64) bool {
	d := got - expYuan
	if d < 0 {
		d = -d
	}
	return d < 0.005
}

func TestFactorsQFQTDX(t *testing.T) {
	type assertion struct {
		date       int
		o, h, l, c float64 // 期望前复权 开/高/低/收(元), naN 表示不校验该字段
		note       string
	}
	cases := []struct {
		name    string
		klines  []fixKline
		events  []fixEvent
		asserts []assertion
	}{
		{
			name:   "600519茅台_含2006股改停牌复合事件",
			klines: kl600519,
			events: ev600519,
			asserts: []assertion{
				// 股改前: 两个 ex-day(20060519 m=2.0 + 20060524 m=1.12)落在停牌缺口,
				// 必须复合成 m=2.24 施加到 20060425, 否则因子被污染。
				{20060425, -261.29, -259.88, -261.76, -260.48, "股改前(复合m=2.24)"},
				// 股改后首个交易日: 不应再受这两个事件影响。开盘为已知特例(见下方单独测试)。
				{20060526, naN, -260.58, -262.33, -260.60, "股改后"},
				// 近期: 纯派现累积。
				{20250626, naN, naN, naN, 1396.04, "纯派现累积"},
			},
		},
		{
			name:   "000651格力_含配股与2015大比例送转停牌",
			klines: kl000651,
			events: ev000651,
			asserts: []assertion{
				{20150702, naN, naN, naN, 5.77, "10送10派30前一日(舍入边界5.7650->5.77)"},
				{20150703, naN, naN, naN, 3.00, "除权日"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			xs := buildXRXDs(tc.events)
			ks := buildKlines(tc.klines)
			fs := xs.Pre(ks).Factors()
			byDate := factorByDate(fs)
			raw := make(map[int]fixKline, len(tc.klines))
			for _, k := range tc.klines {
				raw[k.date] = k
			}
			for _, a := range tc.asserts {
				f := byDate[a.date]
				if f == nil {
					t.Fatalf("%d 未生成因子", a.date)
				}
				k := raw[a.date]
				got := [4]float64{
					f.QFQPrice(float64(k.o) / 1000),
					f.QFQPrice(float64(k.h) / 1000),
					f.QFQPrice(float64(k.l) / 1000),
					f.QFQPrice(float64(k.c) / 1000),
				}
				exp := [4]float64{a.o, a.h, a.l, a.c}
				names := [4]string{"开", "高", "低", "收"}
				for i := 0; i < 4; i++ {
					if exp[i] == naN {
						continue
					}
					if !approxYuan(got[i], exp[i]) {
						t.Errorf("%d %s前复权: got %.2f, 通达信 %.2f  (%s)",
							a.date, names[i], got[i], exp[i], a.note)
					}
				}
			}
		})
	}
}

// TestFactorsQFQKnownException 记录唯一已知无法对齐的特例:
// 600519 2006-05-26 开盘, 本算法=-260.97, 通达信桌面端=-260.98(差 0.005)。
// 原因见 PreKlines.Factors 注释。此测试断言本算法稳定输出 -260.97, 防止意外回归;
// 若将来定位到通达信该日确切口径, 再更新此处。
func TestFactorsQFQKnownException(t *testing.T) {
	xs := buildXRXDs(ev600519)
	ks := buildKlines(kl600519)
	fs := xs.Pre(ks).Factors()
	f := factorByDate(fs)[20060526]
	if f == nil {
		t.Fatal("20060526 未生成因子")
	}
	got := f.QFQPrice(39.49) // 该日不复权开盘 39.49 元
	if !approxYuan(got, -260.97) {
		t.Errorf("已知特例点漂移: 600519 20060526 开盘 got %.2f, 期望本算法 -260.97 (通达信 -260.98)",
			got)
	}
}

// TestFactorsHFQAffine 验证后复权由前复权系数(最早日锚定)反推的一致性。
func TestFactorsHFQAffine(t *testing.T) {
	xs := buildXRXDs(ev000651)
	ks := buildKlines(kl000651)
	fs := xs.Pre(ks).Factors()
	if len(fs) == 0 {
		t.Fatal("无因子")
	}
	a0, b0 := fs[0].QFQMul, fs[0].QFQAdd
	for _, f := range fs {
		want := math.Round((f.QFQMul*f.Last+f.QFQAdd-b0)/a0*100) / 100
		got := f.HFQPrice(f.Last)
		if got != want {
			t.Errorf("%s HFQ 不一致: got %v want %v", f.Time.Format(time.DateOnly), got, want)
		}
	}
}

// TestFactorsTradingDayComparison 回归 F01: 本地 .day 日线时间为当天 00:00,
// 协议股本事件时间为当天 15:00。同一交易日必须视为同一生效阶段, 不能因完整时刻不同
// 把除权日前后的日线分到不同阶段。
//
// 样本: 前日收盘 10, 除权日收盘 9, 每 10 股派 10 元(即每股派 1 元)。
// 前日前复权价应为 9, 与日线时刻 00:00 / 15:00 无关; 除权日仍为 9。
func TestFactorsTradingDayComparison(t *testing.T) {
	event := time.Date(2026, 11, 20, 15, 0, 0, 0, Location())
	for _, hour := range []int{0, 15} {
		ks := []*Kline{
			gbbqTestDay(20261119, hour, 10),
			gbbqTestDay(20261120, hour, 9),
		}
		fs := XRXDs{{Time: event, Fenhong: 10}}.Pre(ks).Factors()
		if len(fs) != 2 {
			t.Fatalf("hour=%d 因子数量=%d", hour, len(fs))
		}
		if got := fs[0].QFQPrice(10); !approxYuan(got, 9) {
			t.Errorf("hour=%d 除权日前收盘前复权 got %.2f, 期望 9", hour, got)
		}
		if got := fs[1].QFQPrice(9); !approxYuan(got, 9) {
			t.Errorf("hour=%d 除权日收盘前复权 got %.2f, 期望 9", hour, got)
		}
	}
}

// TestFactorsEventOnMiddleDay 覆盖事件位于中间交易日的情况: 事件只影响其之前的日线,
// 中间日与之后的日线均不施加, 与日线时刻无关。
func TestFactorsEventOnMiddleDay(t *testing.T) {
	event := time.Date(2026, 11, 20, 15, 0, 0, 0, Location())
	for _, hour := range []int{0, 15} {
		ks := []*Kline{
			gbbqTestDay(20261119, hour, 10),
			gbbqTestDay(20261120, hour, 9),
			gbbqTestDay(20261123, hour, 9),
		}
		fs := XRXDs{{Time: event, Fenhong: 10}}.Pre(ks).Factors()
		wants := []float64{9, 9, 9}
		for i, want := range wants {
			if got := fs[i].QFQPrice(ks[i].Close); !approxYuan(got, want) {
				t.Errorf("hour=%d 第%d日前复权 got %.2f, 期望 %.2f", hour, i, got, want)
			}
		}
	}
}

// gbbqTestDay 构造指定交易日与收盘价的日线, hour=0 模拟本地 .day, hour=15 模拟协议日线。
func gbbqTestDay(yyyymmdd, hour int, close float64) *Kline {
	t := time.Date(yyyymmdd/10000, time.Month(yyyymmdd/100%100), yyyymmdd%100, hour, 0, 0, 0, Location())
	return &Kline{Time: t, Open: close, High: close, Low: close, Close: close, Last: close}
}

// TestFactorsFutureExDayIgnored 回归: gbbq 含【已公告但 ex-day 在未来】的除权记录时,
// 不得提前施加, 否则前复权锚定日 B!=0, 整条历史被平移一个未发生的分红额。
// 还原 600887 场景: 最新交易日为 2016-01-05, gbbq 却有一条 ex-day 在未来的派9元记录。
func TestFactorsFutureExDayIgnored(t *testing.T) {
	ks := buildKlines([]fixKline{
		{20160104, 15170, 15170, 12000, 15170}, // 收 15.17 元
		{20160105, 15490, 15490, 12000, 15490}, // 最新交易日
	})
	// 仅一条事件, 且 ex-day 晚于最新交易日(模拟"已公告未除权")
	xs := buildXRXDs([]fixEvent{
		{20160605, 9.0, 0.0, 0.0, 0.0}, // 未来派9元 => 若误施加会令 B=-0.90
	})
	fs := xs.Pre(ks).Factors()
	byDate := factorByDate(fs)
	// 未来事件未生效: 锚定日因子应为 A=1,B=0, 前复权价=不复权价。
	if f := byDate[20160105]; f == nil || !approxYuan(f.QFQPrice(15.49), 15.49) {
		t.Errorf("未来 ex-day 被错误施加: 20160105 前复权收 got %.2f, 期望 15.49", byDate[20160105].QFQPrice(15.49))
	}
	if f := byDate[20160104]; f == nil || !approxYuan(f.QFQPrice(15.17), 15.17) {
		t.Errorf("未来 ex-day 被错误施加: 20160104 前复权收 got %.2f, 期望 15.17", byDate[20160104].QFQPrice(15.17))
	}
}

func TestFactorsUseTradeDate(t *testing.T) {
	day := func(date, hour int) time.Time {
		return time.Date(2026, 9, date, hour, 0, 0, 0, Location())
	}
	xs := XRXDs{{Time: day(2, 15), Fenhong: 10}}
	midnight := Klines{{Time: day(1, 0), Close: 10}, {Time: day(2, 0), Close: 9}, {Time: day(3, 0), Close: 9}}
	closeTime := Klines{{Time: day(1, 15), Close: 10}, {Time: day(2, 15), Close: 9}, {Time: day(3, 15), Close: 9}}
	for _, n := range []int{2, 3} {
		for _, rows := range []Klines{midnight, closeTime} {
			factors := xs.Pre(rows[:n]).Factors()
			for _, prices := range []Klines{midnight[:n], closeTime[:n]} {
				qfq := ApplyQFQ(prices, factors)
				hfq := ApplyHFQ(prices, factors)
				for i := range prices {
					if qfq[i].Close != 9 || hfq[i].Close != 10 {
						t.Fatalf("明细截至 %s，因子日期 %s，行情日期 %s，前复权 %g，后复权 %g",
							rows[n-1].Time, factors[i].Time, prices[i].Time, qfq[i].Close, hfq[i].Close)
					}
				}
			}
		}
	}
}

// ───────── 测试夹具(通达信不复权日线 + gbbq category=1 事件) ─────────
// 日线为"最小交易日历": 仅含每个 ex-day 的首个>=该日交易日 + 断言日 + 最新锚定日,
// 因仿射系数在两 ex-day 之间恒定, 该子集即可精确复现完整序列结果。

var kl600519 = []fixKline{
	{20020725, 32610, 32810, 32110, 32310},
	{20030714, 23450, 24000, 23200, 23780},
	{20040701, 25020, 26800, 25010, 26730},
	{20050805, 46660, 47460, 46000, 46650},
	{20060425, 89000, 93200, 87610, 91410},
	{20060525, 45000, 47000, 38100, 39590},
	{20060526, 39490, 40020, 37680, 39990},
	{20070713, 114030, 115480, 113920, 114490},
	{20080616, 147700, 148000, 144440, 144500},
	{20090701, 146600, 148000, 144980, 145650},
	{20100705, 126500, 126800, 124560, 125810},
	{20110701, 192500, 192500, 189900, 191630},
	{20120705, 251600, 253990, 249160, 251660},
	{20130607, 195110, 200000, 193510, 196260},
	{20140625, 145330, 145330, 141500, 142230},
	{20150717, 229000, 229990, 224740, 228290},
	{20160701, 287200, 291880, 284000, 286170},
	{20170707, 451050, 451100, 441200, 445970},
	{20180615, 773200, 778580, 769100, 773330},
	{20190628, 985990, 988880, 971330, 984000},
	{20200624, 1463600, 1465710, 1445000, 1460010},
	{20210625, 2049960, 2109000, 2042600, 2092000},
	{20220630, 2000000, 2077000, 1999990, 2045000},
	{20221227, 1738000, 1747150, 1725500, 1733000},
	{20230630, 1700000, 1708990, 1686480, 1691000},
	{20231220, 1658000, 1660000, 1643000, 1649790},
	{20240619, 1497990, 1504000, 1482100, 1501000},
	{20241220, 1531130, 1541800, 1520020, 1522000},
	{20250626, 1415000, 1428000, 1410080, 1420000},
	{20251219, 1410000, 1412450, 1401010, 1410000},
	{20260602, 1306000, 1326360, 1301000, 1307220},
}

var ev600519 = []fixEvent{
	{20020725, 6.0, 0.0, 1.0, 0.0},
	{20030714, 2.0, 0.0, 1.0, 0.0},
	{20040701, 3.0, 0.0, 3.0, 0.0},
	{20050805, 5.0, 0.0, 2.0, 0.0},
	{20060519, 3.0, 0.0, 10.0, 0.0}, // 转10派3
	{20060524, 5.91, 0.0, 1.2, 0.0}, // 与上一事件同停牌缺口, 合成 m=2.0*1.12=2.24
	{20070713, 7.0, 0.0, 0.0, 0.0},
	{20080616, 8.36, 0.0, 0.0, 0.0},
	{20090701, 11.56, 0.0, 0.0, 0.0},
	{20100705, 11.85, 0.0, 0.0, 0.0},
	{20110701, 23.0, 0.0, 1.0, 0.0},
	{20120705, 39.97, 0.0, 0.0, 0.0},
	{20130607, 64.19, 0.0, 0.0, 0.0},
	{20140625, 43.74, 0.0, 1.0, 0.0},
	{20150717, 43.74, 0.0, 1.0, 0.0},
	{20160701, 61.71, 0.0, 0.0, 0.0},
	{20170707, 67.87, 0.0, 0.0, 0.0},
	{20180615, 109.99, 0.0, 0.0, 0.0},
	{20190628, 145.39, 0.0, 0.0, 0.0},
	{20200624, 170.25, 0.0, 0.0, 0.0},
	{20210625, 192.93, 0.0, 0.0, 0.0},
	{20220630, 216.75, 0.0, 0.0, 0.0},
	{20221227, 219.1, 0.0, 0.0, 0.0},
	{20230630, 259.11, 0.0, 0.0, 0.0},
	{20231220, 191.06, 0.0, 0.0, 0.0},
	{20240619, 308.76, 0.0, 0.0, 0.0},
	{20241220, 238.82, 0.0, 0.0, 0.0},
	{20250626, 276.73, 0.0, 0.0, 0.0},
	{20251219, 239.57, 0.0, 0.0, 0.0},
}

var kl000651 = []fixKline{
	{19961230, 36800, 39000, 36800, 38990},
	{19971118, 36000, 36000, 35000, 35300},
	{19980421, 33800, 34000, 33000, 33490},
	{19980911, 19200, 19980, 19000, 19150},
	{19990621, 17250, 17800, 17100, 17450},
	{20000613, 16980, 16980, 16720, 16780},
	{20000804, 16200, 16230, 16080, 16200},
	{20010605, 12300, 12450, 12000, 12070},
	{20020613, 8380, 8380, 8100, 8110},
	{20030627, 8460, 8510, 8260, 8280},
	{20040630, 10200, 10430, 10150, 10250},
	{20050408, 8900, 9160, 8850, 9160},
	{20060308, 9680, 9950, 9550, 9570},
	{20060711, 9880, 9970, 9400, 9590},
	{20080714, 24030, 24480, 21980, 22900},
	{20090603, 19850, 19860, 19080, 19290},
	{20100713, 13300, 13470, 13060, 13170},
	{20110531, 21220, 21450, 20910, 21430},
	{20120706, 21300, 21540, 21000, 21440},
	{20130711, 25010, 25700, 24480, 25430},
	{20140606, 29850, 29850, 29210, 29450},
	{20150702, 61340, 61800, 56020, 58490},
	{20150703, 25300, 26750, 24980, 24980},
	{20160902, 19490, 19490, 19490, 19490},
	{20170705, 38110, 39300, 37200, 39260},
	{20190225, 45110, 46100, 44400, 46080},
	{20190806, 50600, 51300, 49050, 50930},
	{20200611, 60130, 60150, 58380, 58920},
	{20201112, 65510, 67090, 65490, 66370},
	{20210823, 44000, 45150, 42780, 44990},
	{20220408, 32180, 32280, 31790, 32210},
	{20220805, 30490, 30730, 30090, 30730},
	{20230227, 35240, 35450, 34540, 35210},
	{20230809, 37150, 37200, 36830, 36960},
	{20240828, 39450, 39500, 38360, 38800},
	{20250515, 46070, 46270, 45750, 46200},
	{20250829, 43380, 43380, 42110, 42600},
	{20260123, 39970, 39970, 39400, 39430},
	{20260601, 38900, 39290, 38630, 39090},
}

var ev000651 = []fixEvent{
	{19961230, 0.0, 0.0, 10.0, 0.0},
	{19971118, 10.0, 0.0, 0.0, 0.0},
	{19980421, 0.0, 22.0, 0.0, 3.0}, // 配股 配股价22 配3
	{19980911, 0.0, 0.0, 10.0, 0.0},
	{19990621, 4.0, 0.0, 0.0, 0.0},
	{20000613, 4.0, 0.0, 0.0, 0.0},
	{20000804, 0.0, 14.0, 0.0, 3.0}, // 配股
	{20010605, 4.0, 0.0, 5.0, 0.0},
	{20020613, 3.0, 0.0, 0.0, 0.0},
	{20030627, 3.2, 0.0, 0.0, 0.0},
	{20040630, 3.3, 0.0, 0.0, 0.0},
	{20050408, 3.8, 0.0, 0.0, 0.0},
	{20060308, 0.0, 0.0, 2.7, 0.0},
	{20060711, 4.0, 0.0, 5.0, 0.0},
	{20080714, 3.0, 0.0, 5.0, 0.0},
	{20090603, 3.0, 0.0, 5.0, 0.0},
	{20100713, 5.0, 0.0, 5.0, 0.0},
	{20110531, 3.0, 0.0, 0.0, 0.0},
	{20120706, 5.0, 0.0, 0.0, 0.0},
	{20130711, 10.0, 0.0, 0.0, 0.0},
	{20140606, 15.0, 0.0, 0.0, 0.0},
	{20150703, 30.0, 0.0, 10.0, 0.0}, // 10送10派30
	{20160707, 15.0, 0.0, 0.0, 0.0},
	{20170705, 18.0, 0.0, 0.0, 0.0},
	{20190225, 6.0, 0.0, 0.0, 0.0},
	{20190806, 15.0, 0.0, 0.0, 0.0},
	{20200611, 12.0, 0.0, 0.0, 0.0},
	{20201112, 10.0, 0.0, 0.0, 0.0},
	{20210823, 30.0, 0.0, 0.0, 0.0},
	{20220408, 10.0, 0.0, 0.0, 0.0},
	{20220805, 20.0, 0.0, 0.0, 0.0},
	{20230227, 10.0, 0.0, 0.0, 0.0},
	{20230809, 10.0, 0.0, 0.0, 0.0},
	{20240828, 23.8, 0.0, 0.0, 0.0},
	{20250515, 10.0, 0.0, 0.0, 0.0},
	{20250829, 20.0, 0.0, 0.0, 0.0},
	{20260123, 10.0, 0.0, 0.0, 0.0},
}

func TestApplyFQFull(t *testing.T) {
	ks := Klines{
		{Time: fixDate(20260105), Open: 1.235, High: 1.239, Low: 1.231, Close: 1.237, Volume: 10, Amount: 1237},
		{Time: fixDate(20260106), Last: 1.237, Close: 0.619},
	}
	fs := XRXDs{{Time: ks[1].Time, Songzhuangu: 10}}.Pre(ks).Factors()
	q, h := ApplyQFQFull(ks, fs), ApplyHFQFull(ks, fs)
	if q[0].Open != 0.6175 || q[0].High != 0.6195 || q[0].Low != 0.6155 || q[0].Close != 0.6185 ||
		q[1].Last != 0.6185 || q[1].Close != 0.619 {
		t.Fatal("前复权价格精度错误", q[0], q[1])
	}
	if h[0].Close != 1.237 || h[1].Last != 1.237 || h[1].Close != 1.238 {
		t.Fatal("后复权价格精度错误", h[0], h[1])
	}
	if q[0].Volume != 10 || q[0].Amount != 1237 || ks[0].Close != 1.237 || ks[1].Close != 0.619 {
		t.Fatal("复权不应改变成交量、成交额或输入价格")
	}
	if ApplyQFQ(ks, fs)[0].Close != 0.62 || ApplyHFQ(ks, fs)[1].Close != 1.24 {
		t.Fatal("原有复权接口应继续四舍五入到分")
	}
}

func TestAdjustedLastUsesPreviousTradingDay(t *testing.T) {
	first := time.Date(2025, 1, 6, 0, 0, 0, 0, Location())
	ex := first.AddDate(0, 0, 1)
	for _, event := range []XRXD{{Time: ex, Fenhong: 10}, {Time: ex, Songzhuangu: 10}, {Time: ex}} {
		closePrice := event.Pre(10)
		ks := Klines{{Time: first, Close: 10}, {Time: ex.AddDate(0, 0, 1), Last: 10, Close: closePrice}}
		fs := (XRXDs{&event}).Pre(ks).Factors()
		for _, apply := range []func(Klines, []*Factor) Klines{ApplyQFQ, ApplyHFQ, ApplyQFQFull, ApplyHFQFull} {
			out := apply(ks, fs)
			rate, ok := out[1].RiseRate()
			if out[0].Last != 0 || out[1].Last != out[0].Close || !ok || rate != 0 {
				t.Fatal(event, out[0], out[1], rate)
			}
			reversed := []*Factor{fs[1], fs[0]}
			partial := apply(ks[1:], reversed)
			if partial[0].Last != out[0].Close || reversed[0] != fs[1] || ks[1].Last != 10 {
				t.Fatal("截取复权应保留前一交易日因子且不改变输入", partial[0])
			}
		}
	}
}
