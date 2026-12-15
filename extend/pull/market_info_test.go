package pull

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"

	"github.com/injoyai/tdx/v2/protocol"
)

func TestMarketInfoRouting(t *testing.T) {
	for _, tc := range []struct {
		code               string
		market             protocol.MarketID
		protocol           protocol.MarketProtocol
		kind               string
		day, min           uint8
		dayScale, minScale int64
	}{
		{"sh.110075", protocol.MarketSH, protocol.ProtocolStandard, protocol.KindStock, 4, 7, 10, 10},
		{"sz.127045", protocol.MarketSZ, protocol.ProtocolStandard, protocol.KindStock, 4, 7, 10, 10},
		{"sh.019001", protocol.MarketSH, protocol.ProtocolStandard, protocol.KindStock, 9, 7, 0, 0},
		{"sz.000001", protocol.MarketSZ, protocol.ProtocolStandard, protocol.KindStock, 9, 7, protocol.SharesPerLot, protocol.SharesPerLot},
		{"sh.510300", protocol.MarketSH, protocol.ProtocolStandard, protocol.KindStock, 9, 7, protocol.SharesPerLot, protocol.SharesPerLot},
		{"sh.000001", protocol.MarketSH, protocol.ProtocolStandard, protocol.KindIndex, 9, 7, protocol.SharesPerLot, 0},
		{"sh.880001", protocol.MarketSH, protocol.ProtocolStandard, protocol.KindIndex, 4, 7, protocol.SharesPerLot, 0},
		{"hk.00700", protocol.MarketHK, protocol.ProtocolExtended, "", 4, 8, protocol.SharesPerLot, protocol.SharesPerLot},
		{"hk.02800", protocol.MarketHKFund, protocol.ProtocolExtended, "", 4, 8, protocol.SharesPerLot, protocol.SharesPerLot},
		{"cff.IF2609", protocol.MarketCFF, protocol.ProtocolExtended, "", 4, 8, 1, 1},
		{"hk.HSI", protocol.MarketHKIndex, protocol.ProtocolExtended, "", 4, 8, 0, 0},
		{"us.AAPL", protocol.MarketUS, protocol.ProtocolExtended, "", 4, 8, 1, 1},
	} {
		t.Run(tc.code, func(t *testing.T) {
			code, err := ParseCodeWithSnapshot(tc.code, hkTestSnapshot)
			if err != nil || code.Market != tc.market {
				t.Fatal("market routing", code, err)
			}
			i, err := code.Instrument()
			if err != nil {
				t.Fatal(err)
			}
			info, ok := i.Rules()
			if !ok || info.Protocol != tc.protocol || info.Kind != tc.kind ||
				info.Day != (protocol.KlineInfo{Category: tc.day, VolumeScale: tc.dayScale}) || info.Minute != (protocol.KlineInfo{Category: tc.min, VolumeScale: tc.minScale}) {
				t.Fatal("unexpected market configuration", info, ok)
			}
		})
	}
	info, _ := protocol.MarketHK.Info()
	info.Routes[0].Name = "changed"
	unchanged, _ := protocol.MarketHK.Info()
	if unchanged.Routes[0].Name == "changed" {
		t.Fatal("editing a copy changed the built-in configuration")
	}
	for _, scale := range []int64{100} {
		if got, err := (protocol.KlineInfo{VolumeScale: scale}).ToStorageVolume(123); err != nil || got != 12300 {
			t.Fatal("default conversion", scale, got)
		}
	}
	for _, market := range []protocol.MarketID{protocol.MarketCFF, protocol.MarketUS} {
		ex, _ := market.Exchange()
		info, _ := (protocol.Instrument{Exchange: ex}).Rules()
		for _, spec := range []protocol.KlineInfo{info.Day, info.Minute} {
			if got, err := spec.ToStorageVolume(123); err != nil || got != 123 {
				t.Fatal("minimum units multiplied twice", market, got)
			}
		}
	}
}

func TestStandardIndexDayAndMinuteVolume(t *testing.T) {
	i, err := protocol.ParseInstrument("sh.000001")
	if err != nil {
		t.Fatal(err)
	}
	info, _ := i.Rules()
	for _, spec := range []protocol.KlineInfo{info.Day, info.Minute} {
		// 一条指数记录：价格差值为零，原始量 123400，额和涨跌家数为零。
		data := make([]byte, 22)
		binary.LittleEndian.PutUint16(data, 1)
		if protocol.IsIntraday(spec.Category) {
			binary.LittleEndian.PutUint16(data[2:4], (2026-2004)*2048+1009)
			binary.LittleEndian.PutUint16(data[4:6], 9*60+31)
		} else {
			binary.LittleEndian.PutUint32(data[2:6], 20261009)
		}
		binary.LittleEndian.PutUint32(data[10:14], math.Float32bits(123400))
		bars, err := protocol.MKline.Decode(data, protocol.KlineCache{Type: spec.Category, Kind: info.Kind, Code: "sh000001"})
		if err != nil || len(bars.List) != 1 {
			t.Fatal(bars, err)
		}
		if protocol.IsIntraday(spec.Category) {
			// 分钟线保留原始金额槽位，成交量配置禁止把它转成股数。
			if bars.List[0].Volume != 123400 || info.HasKlineVolume(spec.Category) {
				t.Fatalf("category %d: unexpected minute volume %d, config %+v", spec.Category, bars.List[0].Volume, spec)
			}
			if _, err := spec.ToStorageVolume(bars.List[0].Volume); err == nil {
				t.Fatal("minute amount slot was accepted as share volume")
			}
			continue
		}
		const want = 1_234_000_000
		if got, err := spec.ToStorageVolume(bars.List[0].Volume); err != nil || got != want {
			t.Fatalf("category %d: stored volume %d, want %d", spec.Category, got, want)
		}
	}
}

func TestHKDailyCapturedVolume(t *testing.T) {
	// 2026-10-11 捕获的 7727 原始响应，00700，category=4；单根与五根请求。
	const single = "1f30303730300000000004000100000000000100912835010180cf4367e6d4436766cf436766d443064e0050c11d0300d07c0f4a"
	const five = "1f303037303000000000040001000000000005008d2835010100d243cdccd3433433d0430180d3436c925a4f3654010020ba4f4a8e2835013433d5439a99d643cdccd4439a19d643f1797f4fcd870100f006064a8f283501cdccd4430100d5439a99d143cd4cd24389289c4fcee50100f014254a902835010100d343cd4cd4439a99cd4334b3cd43771b3b50cd9b04000086a14a912835010180cf4367e6d4436766cf436766d443064e0050c11d0300d07c0f4a"
	// 腾讯独立源的不复权日线（2026-10-05 至 10-09），来自：
	// https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=hk.00700,day,2026-10-05,2026-10-09,5,
	shares := []int64{8709438, 10030081, 12436640, 30202875, 20422500}
	info, _ := (protocol.Instrument{Exchange: protocol.ExchangeHK, Code: "00700"}).Rules()
	var latest protocol.ExKline
	for _, raw := range []string{five, single} {
		data, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		if uint8(binary.LittleEndian.Uint16(data[10:12])) != info.Day.Category {
			t.Fatal("request category differs from captured response")
		}
		bars, err := protocol.MEx.DecodeBars(data, protocol.ExBarsCache{Category: info.Day.Category})
		if err != nil || len(bars) != len(data[20:])/32 {
			t.Fatal("decode captured response", bars, err)
		}
		if len(bars) == 5 {
			latest = bars[4]
			for i, bar := range bars {
				got, err := info.Day.ToStorageVolume(int64(bar.Trade))
				if err != nil {
					t.Fatal(err)
				}
				if delta := got - shares[i]; delta < -50 || delta > 50 {
					t.Fatalf("%s: %d shares, independent source %d", bar.Datetime, got, shares[i])
				}
			}
		} else if volume, err := info.Day.ToStorageVolume(int64(bars[0].Trade)); err != nil || bars[0] != latest || volume != 20422500 {
			t.Fatal("single-record volume differs from multi-record volume", bars)
		}
	}
}
