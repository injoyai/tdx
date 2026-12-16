package spider

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

type dataRoundTrip func(*http.Request) (*http.Response, error)

func (f dataRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDataRequestsHaveTimeout(t *testing.T) {
	previous := dataHTTPClient
	if previous.Timeout <= 0 {
		t.Fatal("missing default timeout")
	}
	t.Cleanup(func() { dataHTTPClient = previous })
	dataHTTPClient = &http.Client{Timeout: 20 * time.Millisecond, Transport: dataRoundTrip(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	for _, call := range []func() error{
		func() error { _, err := GetTHSDayKline("sz.000001", THSBFQ); return err },
		func() error { _, err := GetSinaFactor("sz.000001", SinaQFQ); return err },
	} {
		if err := call(); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("request ignored timeout", err)
		}
	}
}

func TestTHSResponseValidation(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	valid := `callback({"total":1,"sortYear":[[2026,1]],"priceFactor":100,"price":"1000,1,2,3","dates":"0105","volumn":"100"});`
	for _, tc := range []struct {
		name, body string
		status     int
		ok         bool
	}{
		{"valid", valid, 200, true},
		{"extra total and final year count", strings.NewReplacer(`"total":1`, `"total":2`, "[2026,1]", "[2026,2]").Replace(valid), 200, true},
		{"non-leap year", strings.NewReplacer("2026", "2025", "0105", "0229").Replace(valid), 200, false},
		{"bad price", strings.Replace(valid, "1000,1", "bad,1", 1), 200, false},
		{"nonfinite price", strings.Replace(valid, "1,2,3", "1,2,NaN", 1), 200, false},
		{"odd shares", strings.Replace(valid, `"volumn":"100"`, `"volumn":"149"`, 1), 200, false},
		{"rounds up", strings.Replace(valid, `"volumn":"100"`, `"volumn":"199"`, 1), 200, false},
		{"negative volume", strings.Replace(valid, `"volumn":"100"`, `"volumn":"-100"`, 1), 200, false},
		{"invalid volume", strings.Replace(valid, `"volumn":"100"`, `"volumn":"bad"`, 1), 200, false},
		{"overflow volume", strings.Replace(valid, `"volumn":"100"`, `"volumn":"9223372036854775808"`, 1), 200, false},
		{"empty", "", 200, false},
		{"status", valid, 503, false},
		{"no wrapper", `{}`, 200, false},
		{"unclosed", `callback({}`, 200, false},
		{"bad json", `callback(!)`, 200, false},
		{"zero divisor", strings.Replace(valid, `"priceFactor":100`, `"priceFactor":0`, 1), 200, false},
		{"bad year shape", strings.Replace(valid, `[[2026,1]]`, `[[2026]]`, 1), 200, false},
		{"year overflow", strings.Replace(valid, `[[2026,1]]`, `[[2025,2],[2026,1]]`, 1), 200, false},
		{"negative year size", strings.Replace(valid, `[[2026,1]]`, `[[2025,-1],[2026,1]]`, 1), 200, false},
		{"missing year", strings.Replace(valid, `[[2026,1]]`, `[]`, 1), 200, false},
		{"bad count", strings.Replace(valid, `"total":1`, `"total":3`, 1), 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataHTTPClient = &http.Client{Timeout: time.Second, Transport: dataRoundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			got, err := GetTHSDayKline("sz.000001", THSBFQ)
			if (err == nil) != tc.ok {
				t.Fatal(got, err)
			}
			if tc.ok && (len(got) != 1 || got[0].Open != 10.01 || got[0].High != 10.02 || got[0].Low != 10 || got[0].Close != 10.03 || got[0].Volume != 1 || got[0].Time.Format("20060102") != "20260105") {
				t.Fatal("valid payload changed", got)
			}
		})
	}
}

func TestTHSDayOrder(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	body := `callback({"total":2,"sortYear":[[2025,1],[2024,1]],"priceFactor":1,"price":"25,0,0,0,24,0,0,0","dates":"0102,0103","volumn":"2500,2400"});`
	dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	got, err := GetTHSDayKline("sz.000001", THSQFQ)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if got[0].Time.Format(time.DateOnly) != "2024-01-03" || got[0].Close != 24 || got[0].Volume != 24 ||
		got[1].Time.Format(time.DateOnly) != "2025-01-02" || got[1].Close != 25 || got[1].Volume != 25 {
		t.Error("prices and volumes must follow their dates", got[0], got[1])
	}
	body = strings.NewReplacer("[2025,1],[2024,1]", "[2025,2]", "0102,0103", "0102,0102").Replace(body)
	if got, err := GetTHSDayKline("sz.000001", THSQFQ); err == nil || got != nil {
		t.Error("accepted duplicate trading day", got, err)
	}
}

func TestTHSIdentityAndFactors(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	const valid = `callback({"total":1,"sortYear":[[2024,1]],"priceFactor":100,"price":"1000,1,2,3","dates":"0229","volumn":"100"});`
	var calls int
	dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(valid))}, nil
	})}
	if got, err := GetTHSDayKline("sh.000001", THSQFQ); err == nil || got != nil || calls != 0 {
		t.Error("wrong market sent to bare-symbol endpoint", calls, err)
	}
	raw := &protocol.Kline{Time: time.Date(2024, 2, 29, 0, 0, 0, 0, protocol.Location()).UTC(), Close: 10.03, Amount: 120}
	client := &timezoneDailyClient{k: raw}
	if _, err := GetTHSDayKlineFull("sh/index.000001", client); err == nil || calls != 0 {
		t.Error("wrong market accepted in combined query", calls, err)
	}
	ks, fs, err := GetTHSDayKlineFactorFull("sz.000001", client)
	if err != nil || len(fs) != 1 || fs[0].QFactor != 1 || fs[0].HFactor != 1 || ks[1][0].Amount != 120 || ks[2][0].Amount != 120 {
		t.Error("valid trading day did not match across time zones", fs, err)
	}
	for _, closePrice := range []float64{0, math.NaN(), math.Inf(1), math.SmallestNonzeroFloat64} {
		raw.Close = closePrice
		if _, fs, err := GetTHSDayKlineFactorFull("sz.000001", client); err == nil || fs != nil {
			t.Error("invalid factor base accepted", closePrice, fs)
		}
	}
	raw.Close = 10
	raw.Time = raw.Time.AddDate(0, 0, 2)
	if _, fs, err := GetTHSDayKlineFactorFull("sz.000001", client); err == nil || fs != nil {
		t.Error("unmatched days accepted", fs)
	}
}

type thsDays tdx.KlineResp

func (d *thsDays) GetKlineDayAll(string) (*tdx.KlineResp, error) { return (*tdx.KlineResp)(d), nil }

func TestTHSAlignsDays(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	body := `callback({"total":2,"sortYear":[[2025,2]],"priceFactor":1,"price":"20,0,0,0,30,0,0,0","dates":"0102,0103","volumn":"100,100"});`
	dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	day := time.Date(2025, 1, 2, 15, 0, 0, 0, protocol.Location())
	source := &thsDays{Instrument: protocol.Instrument{Exchange: protocol.ExchangeSZ, Code: "000001"}, Count: 2, List: []tdx.Kline{
		{Standard: &protocol.Kline{Time: day.AddDate(0, 0, 1), Close: 10, Amount: 300}},
		{Standard: &protocol.Kline{Time: day, Close: 10, Amount: 200}},
	}}
	ks, fs, err := GetTHSDayKlineFactorFull("sz.000001", source)
	if err != nil || len(fs) != 2 || fs[0].QFactor != 3 || fs[1].HFactor != 2 || ks[1][0].Amount != 300 || ks[2][1].Amount != 200 {
		t.Fatal("adjusted prices and amounts must match by date", fs, err)
	}
	if _, err := GetTHSDayKlineFull("sh.600000", source); err == nil {
		t.Error("accepted another instrument's daily bars")
	}
	body = strings.Replace(body, "0102,0103", "0102,0102", 1)
	if _, err := GetTHSDayKlineFull("sz.000001", source); err == nil {
		t.Error("accepted a duplicate trading day")
	}
}

func TestSinaFactorJoin(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	const q = `{"data":[{"d":"2026-01-05","f":"1.25"}]}`
	const empty = `{"total":0,"data":[]}`
	const missing = `{"total":1,"data":[]}`
	for _, tc := range []struct{ q, h string }{
		{q, q}, {q, strings.Replace(q, "01-05", "01-06", 1)}, {q, `{"data":[]}`},
		{missing, missing}, {empty, missing}, {empty, empty},
	} {
		dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(r *http.Request) (*http.Response, error) {
			body := tc.q
			if strings.HasSuffix(r.URL.Path, "hfq.js") {
				body = tc.h
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		got, err := GetSinaFactorFull("sz.000001")
		if tc.q == q && tc.h == q {
			if err != nil || len(got) != 1 || got[0].QFactor != 1.25 || got[0].HFactor != 1.25 {
				t.Fatal("matched dates changed", got, err)
			}
		} else if tc.q == empty && tc.h == empty {
			if err != nil || len(got) != 0 {
				t.Error("valid empty factors rejected", got, err)
			}
		} else if err == nil || got != nil {
			t.Error("accepted missing or mismatched factors", tc, got, err)
		}
	}
}

func TestSinaFactorValidation(t *testing.T) {
	previous := dataHTTPClient
	t.Cleanup(func() { dataHTTPClient = previous })
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"valid", `{"data":[{"d":"2026-01-05","f":"1.23456789"}]}`, true},
		{"matching total", `{"total":1,"data":[{"d":"2026-01-05","f":"1.23456789"}]}`, true},
		{"zero total with data", `{"total":0,"data":[{"d":"2026-01-05","f":"1.23456789"}]}`, false},
		{"wrapped", `var sz000001qfq={"data":[{"d":"2026-01-05","f":"1.23456789"}]}/* comment */`, true},
		{"null", `{"data":[null]}`, false},
		{"broken", `{"data":[{"d":"2026-01-05","f":"broken"}]}`, false},
		{"nan", `{"data":[{"d":"2026-01-05","f":"NaN"}]}`, false},
		{"infinity", `{"data":[{"d":"2026-01-05","f":"+Inf"}]}`, false},
		{"overflow", `{"data":[{"d":"2026-01-05","f":"1e999"}]}`, false},
		{"invalid date", `{"data":[{"d":"2026-02-30","f":"1"}]}`, false},
		{"invalid json", `!`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			got, err := GetSinaFactor("sz.000001", SinaQFQ)
			if (err == nil) != tc.ok {
				t.Fatal(got, err)
			}
			if tc.ok && (len(got) != 1 || got[0].QFactor != 1.23456789 || got[0].HFactor != 0 || got[0].Date != time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()) {
				t.Fatal("valid sample changed", got)
			}
		})
	}
	dataHTTPClient = &http.Client{Transport: dataRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"d":"2026-01-05","f":"2.5"}]}`))}, nil
	})}
	got, err := GetSinaFactor("sz.000001", SinaHFQ)
	if err != nil || len(got) != 1 || got[0].HFactor != 2.5 || got[0].QFactor != 0 {
		t.Fatal(got, err)
	}
}
