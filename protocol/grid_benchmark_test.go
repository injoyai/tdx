package protocol

import (
	"testing"
	"time"
)

func BenchmarkProtocolGrid(b *testing.B) {
	var ks Klines
	var trades [10]Trades
	var dates [10]string
	for day := 2; day < 12; day++ {
		dates[day-2] = time.Date(2025, 1, day, 0, 0, 0, 0, Location()).Format("20060102")
		for minute := 570; minute <= 900; minute++ {
			if minute > 690 && minute < 781 {
				continue
			}
			at := time.Date(2025, 1, day, minute/60, minute%60, 0, 0, time.Local)
			ks = append(ks, &Kline{Time: at, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1})
			trades[day-2] = append(trades[day-2], &Trade{Time: at.Format("15:04"), Price: 10.5, Volume: 100, Amount: 1050, Number: 1})
		}
	}
	b.Run("Merge241TenDays", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			bars, err := ks.Merge241(15)
			if err != nil {
				b.Fatal(err)
			}
			benchmarkResult = bars
		}
	})
	b.Run("TradesTenDays", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			for j, rows := range trades {
				bars, err := rows.Klines(dates[j])
				if err != nil {
					b.Fatal(err)
				}
				benchmarkResult = bars
			}
		}
	})
}
