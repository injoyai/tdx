package f10

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func serve(t *testing.T, code, table string, status int, response string) {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		entry, params := "cwfx", []string{code, table, ""}
		if table == "gbjg" {
			entry, params = "gbjg", []string{code, table}
		}
		var body struct{ Params []string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if r.Method != http.MethodPost || r.URL.Query().Get("Entry") != "CWServ.tdxf10_gg_"+entry ||
			!slices.Equal(body.Params, params) || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("unexpected request: %s %s %v", r.Method, r.URL, body.Params)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
}

func TestMetrics(t *testing.T) {
	serve(t, "600519", "zyzb", 200, `{"ErrorCode":0,"ResultSets":[
		{"Count":1,"ColName":["T002","jyr","kfjlr"],"Content":[["2024-12-31",25400594303.11,25462264522.66]]},
		{"Count":2,"ColName":["mgsy","rq","sjyj","jyr"],"Content":[
			[null,"2025-03-31",null,0],["68.64","2024-12-31","无保留意见",86228146421.62]]},
		{"Count":1,"ColName":["rq","kfjlr"],"Content":[["2024-12-31",86240905977.42]]},
		{"Count":1,"ColName":["rtype","nhytype"],"Content":[["zyzb",0]]}]}`)
	m, err := GetMetrics("sh/stock.600519")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Reports) != 2 || len(m.Quarters) != 1 {
		t.Fatal(m)
	}
	if r := m.Reports[0]; r.EPS != nil || r.AdjustedProfit != nil || *r.ParentProfit != 0 {
		t.Fatal(r)
	}
	if r := m.Reports[1]; r.Date != "2024-12-31" || *r.EPS != 68.64 || *r.ParentProfit != 86228146421.62 ||
		*r.AdjustedProfit != 86240905977.42 || string(r.Fields[1].Value) != `"无保留意见"` {
		t.Fatal(r)
	}
	if q := m.Quarters[0]; *q.ParentProfit != 25400594303.11 || *q.AdjustedProfit != 25462264522.66 {
		t.Fatal(q)
	}
}

func statement(table string, industry int, columns, values string) string {
	return fmt.Sprintf(`{"ErrorCode":0,"ResultSets":[
		{"Count":1,"ColName":["rq",%s],"Content":[["2024-12-31",%s]]},
		{"Count":1,"ColName":["nhytype","rtype"],"Content":[[%d,%q]]}]}`, columns, values, industry, table)
}

func TestStatements(t *testing.T) {
	// 贵州茅台 2024 年合并利润表，营业总收入还包含利息收入。
	serve(t, "600519", "lyb", 200, statement("lyb", 0,
		`"T008","T035","T020","T026","T029"`,
		`170899152276.34,174144069958.25,119688579453.23,119638578194.46,89334728025.90`))
	income, err := GetIncome("SH600519")
	if err != nil || len(income) != 1 || *income[0].TotalRevenue != 174144069958.25 || *income[0].Revenue != 170899152276.34 {
		t.Fatal(income, err)
	}
	serve(t, "600519", "zcfzb", 200, statement("zcfzb", 0,
		`"T120","T039","T120","T062","T067","T071"`,
		`null,298944579918.70,2003382160.25,56933264798.10,182787415205.05,242011315120.60`))
	balance, err := GetBalanceSheet("600519")
	if err != nil || len(balance) != 1 || *balance[0].TotalAssets != 298944579918.70 {
		t.Fatal(balance, err)
	}
	f := balance[0].Fields
	if f[0].Code != "T120" || f[2].Code != "T120" || string(f[0].Value) != "null" || string(f[2].Value) != "2003382160.25" {
		t.Fatal(f)
	}
	// 平安银行 2024 年现金流量表使用不同的列号。
	serve(t, "000001", "xjllb", 200, statement("xjllb", 1,
		`"T033","T044","T055","T058","T060","T029"`,
		`63336000000,-31859000000,-73933000000,-41273000000,256946000000,20152000000`))
	cash, err := GetCashFlow("sz.000001")
	if err != nil || len(cash) != 1 || *cash[0].Operating != 63336000000 || *cash[0].Investing != -31859000000 {
		t.Fatal(cash, err)
	}
}

func TestShares(t *testing.T) {
	serve(t, "920001", "gbjg", 200, `{"ErrorCode":0,"ResultSets":[
		{"Count":1,"ColName":["T002","T003"],"Content":[["2025-12-31",153656204]]}]}`)
	rows, err := GetShares("bj.920001")
	if err != nil || len(rows) != 1 || *rows[0].Total != 153656204 {
		t.Fatal(rows, err)
	}
}

func TestInvalidCode(t *testing.T) {
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected HTTP request")
		return nil, nil
	})}
	for _, code := range []string{"sh.000001", "hk.00700", "sz.159915", "600519.SH", ""} {
		if _, err := GetIncome(code); err == nil {
			t.Errorf("accepted %q", code)
		}
	}
}

func TestInvalidResponse(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{503, "unavailable"},
		{200, `{"ErrorCode":-1005}`},
		{200, `{"ErrorCode":0,"ResultSets":[]}`},
		{200, `{"ErrorCode":0,"ResultSets":[{"Count":2,"ColName":["rq"],"Content":[]}]}`},
		{200, statement("lyb", 0, `"T008","T035"`, "1")},
		{200, statement("xjllb", 0, `"T008"`, "1")},
		{200, statement("lyb", 0, `"T008","T035","T020","T026","T029"`, `"bad",2,3,4,5`)},
	} {
		serve(t, "600519", "lyb", tc.status, tc.body)
		if rows, err := GetIncome("sh.600519"); err == nil || rows != nil {
			t.Errorf("accepted %s", tc.body)
		}
	}
}
