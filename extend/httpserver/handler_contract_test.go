package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/injoyai/tdx/v2"
	"github.com/injoyai/tdx/v2/protocol"
)

type dedupClient struct {
	tdx.StClient
	called, args string
	err          error
	nilData      bool
}

func (*dedupClient) Close() error { return nil }

func handlerPool(t *testing.T, c tdx.StClient) *tdx.Pool[tdx.StClient] {
	t.Helper()
	p, err := tdx.NewPool(func() (tdx.StClient, error) { return c, nil }, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func (c *dedupClient) GetStockCodeAll() ([]string, error) {
	c.called, c.args = "GetStockCodeAll", ""
	if c.nilData {
		return nil, c.err
	}
	return []string{"stock"}, c.err
}
func (c *dedupClient) GetETFCodeAll() ([]string, error) {
	c.called, c.args = "GetETFCodeAll", ""
	return []string{"etf"}, c.err
}
func (c *dedupClient) GetIndexCodeAll() ([]string, error) {
	c.called, c.args = "GetIndexCodeAll", ""
	return []string{"index"}, c.err
}
func (c *dedupClient) GetZHBFiles() (map[string][]byte, error) {
	c.called, c.args = "GetZHBFiles", ""
	return map[string][]byte{"file": {1, 2}}, c.err
}
func (c *dedupClient) GetTdxZs() ([]*protocol.TdxZs, error) {
	c.called, c.args = "GetTdxZs", ""
	return []*protocol.TdxZs{}, c.err
}
func (c *dedupClient) GetTdxBk() ([]*protocol.TdxBk, error) {
	c.called, c.args = "GetTdxBk", ""
	return []*protocol.TdxBk{}, c.err
}
func (c *dedupClient) GetTdxStat() ([]*protocol.TdxStat, error) {
	c.called, c.args = "GetTdxStat", ""
	return []*protocol.TdxStat{}, c.err
}
func (c *dedupClient) GetTdxStat2() ([]*protocol.TdxStat2, error) {
	c.called, c.args = "GetTdxStat2", ""
	return []*protocol.TdxStat2{}, c.err
}
func (c *dedupClient) GetXgsg() ([]*protocol.TdxXgsg, error) {
	c.called, c.args = "GetXgsg", ""
	return []*protocol.TdxXgsg{}, c.err
}
func (c *dedupClient) GetTdxHy() ([]*protocol.TdxHy, error) {
	c.called, c.args = "GetTdxHy", ""
	return []*protocol.TdxHy{}, c.err
}
func (c *dedupClient) GetSpBlock() ([]*protocol.SpBlock, error) {
	c.called, c.args = "GetSpBlock", ""
	return []*protocol.SpBlock{}, c.err
}
func (c *dedupClient) GetCallAuction(code string) (*protocol.CallAuctionResp, error) {
	c.called, c.args = "GetCallAuction", code
	if c.nilData {
		return nil, c.err
	}
	return &protocol.CallAuctionResp{Count: 1, List: []*protocol.CallAuction{{Time: "09:15:02", Price: 10, Match: 5, Unmatched: 1, Flag: -1}}}, c.err
}
func (c *dedupClient) GetGbbq(code string) (*protocol.GbbqResp, error) {
	c.called, c.args = "GetGbbq", code
	return &protocol.GbbqResp{}, c.err
}
func (c *dedupClient) GetBlockData(file string) ([]*protocol.Block, error) {
	c.called, c.args = "GetBlockData", file
	return []*protocol.Block{}, c.err
}
func (c *dedupClient) GetBlockDataWithIndex(file string) ([]*protocol.Block, error) {
	c.called, c.args = "GetBlockDataWithIndex", file
	return []*protocol.Block{}, c.err
}
func (c *dedupClient) GetBlockFileRaw(file string) ([]byte, error) {
	c.called, c.args = "GetBlockFileRaw", file
	return []byte{1, 2}, c.err
}
func (c *dedupClient) GetReportFile(file string) ([]byte, error) {
	c.called, c.args = "GetReportFile", file
	return []byte{3, 4}, c.err
}
func (c *dedupClient) GetFinanceInfo(code string) (*protocol.FinanceInfo, error) {
	c.called, c.args = "GetFinanceInfo", code
	return &protocol.FinanceInfo{}, c.err
}
func (c *dedupClient) GetCompanyCategory(code string) ([]protocol.CompanyCategory, error) {
	c.called, c.args = "GetCompanyCategory", code
	return []protocol.CompanyCategory{}, c.err
}
func (c *dedupClient) GetCompanyContent(code, filename string, start, length uint32) (string, error) {
	c.called, c.args = "GetCompanyContent", fmt.Sprintf("%s/%s/%d/%d", code, filename, start, length)
	return "info", c.err
}

func TestHTTPHandlerContracts(t *testing.T) {
	for _, tc := range []struct {
		path, method, args string
		want               any
	}{
		{"/code/stocks", "GetStockCodeAll", "", []string{"stock"}},
		{"/code/etfs", "GetETFCodeAll", "", []string{"etf"}},
		{"/code/indexes", "GetIndexCodeAll", "", []string{"index"}},
		{"/zhb/files", "GetZHBFiles", "", map[string][]byte{"file": {1, 2}}},
		{"/tdx/zs", "GetTdxZs", "", []*protocol.TdxZs{}},
		{"/tdx/bk", "GetTdxBk", "", []*protocol.TdxBk{}},
		{"/tdx/stat", "GetTdxStat", "", []*protocol.TdxStat{}},
		{"/tdx/stat2", "GetTdxStat2", "", []*protocol.TdxStat2{}},
		{"/tdx/xgsg", "GetXgsg", "", []*protocol.TdxXgsg{}},
		{"/tdx/hy", "GetTdxHy", "", []*protocol.TdxHy{}},
		{"/spblock", "GetSpBlock", "", []*protocol.SpBlock{}},
		{"/call_auction?code=sh.600000", "GetCallAuction", "sh.600000",
			json.RawMessage(`{"Count":1,"List":[{"Time":"09:15:02","Price":10,"Match":5,"Unmatched":1,"Flag":-1}]}`)},
		{"/gbbq?code=sh.600000", "GetGbbq", "sh.600000", &protocol.GbbqResp{}},
		{"/block/data?file=sample", "GetBlockData", "sample", []*protocol.Block{}},
		{"/block/data/index?file=sample", "GetBlockDataWithIndex", "sample", []*protocol.Block{}},
		{"/block/file?file=sample", "GetBlockFileRaw", "sample", []byte{1, 2}},
		{"/report/file?file=sample", "GetReportFile", "sample", []byte{3, 4}},
		{"/finance?code=SH.600000", "GetFinanceInfo", "SH.600000", &protocol.FinanceInfo{}},
		{"/finance?code=SH600000", "GetFinanceInfo", "SH600000", &protocol.FinanceInfo{}},
		{"/finance?code=Sh/Stock.600000", "GetFinanceInfo", "Sh/Stock.600000", &protocol.FinanceInfo{}},
		{"/finance?code=sh600000", "GetFinanceInfo", "sh600000", &protocol.FinanceInfo{}},
		{"/finance?code=600000", "GetFinanceInfo", "600000", &protocol.FinanceInfo{}},
		{"/finance?code=000001", "GetFinanceInfo", "000001", &protocol.FinanceInfo{}},
		{"/finance?code=920000", "GetFinanceInfo", "920000", &protocol.FinanceInfo{}},
		{"/finance?code=sh/stock.600000", "GetFinanceInfo", "sh/stock.600000", &protocol.FinanceInfo{}},
		{"/company/category?code=sh.600000", "GetCompanyCategory", "sh.600000", []protocol.CompanyCategory{}},
		{"/company/content?code=sh.600000&filename=info.txt&start=7&length=4", "GetCompanyContent", "sh.600000/info.txt/7/4", "info"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			for _, mode := range []string{"success", "client error", "pool error"} {
				c := &dedupClient{}
				p := handlerPool(t, c)
				if mode == "client error" {
					c.err = errors.New("offline failure")
				}
				if mode == "pool error" {
					p.Close()
				}
				mux := http.NewServeMux()
				(&Server{pool: p}).registerRoutes(mux)
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
				var got struct {
					Code int
					Msg  string
					Data json.RawMessage
				}
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
					t.Fatal(w.Code, w.Body.String(), err)
				}
				if mode == "pool error" {
					if c.called != "" {
						t.Fatal("called client after pool error")
					}
				} else if c.called != tc.method || c.args != tc.args {
					t.Fatal(c.called, c.args, tc.method, tc.args)
				}
				if mode == "success" {
					want, err := json.Marshal(tc.want)
					if err != nil || got.Code != 0 || string(got.Data) != string(want) {
						t.Fatal(w.Body.String(), string(want), err)
					}
				} else {
					if got.Code != 1 || string(got.Data) != "null" || got.Msg == "" {
						t.Fatal(w.Body.String())
					}
				}
				t.Logf("fixture %s %s: %s", tc.path, mode, strings.TrimSpace(w.Body.String()))
				if strings.Contains(tc.path, "?") {
					c.called = ""
					bad := httptest.NewRecorder()
					mux.ServeHTTP(bad, httptest.NewRequest("GET", strings.Split(tc.path, "?")[0], nil))
					if bad.Code != 400 || c.called != "" {
						t.Fatal("missing parameters borrowed a connection", bad.Code, c.called)
					}
				}
			}
		})
	}
	for _, path := range []string{"/code/stocks", "/call_auction?code=sh.600000"} {
		c := &dedupClient{nilData: true}
		mux := http.NewServeMux()
		(&Server{pool: handlerPool(t, c)}).registerRoutes(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var got struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Code != 0 || string(got.Data) != "null" {
			t.Fatal("typed nil changed", w.Body.String(), err)
		}
	}
}

func TestFinanceResponseFields(t *testing.T) {
	w := httptest.NewRecorder()
	respondOK(w, &protocol.FinanceInfo{MeiGuJingZiChan: 3.125, BaoLiu2: 9})
	var got struct {
		Data map[string]json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, old := got.Data["BaoLiu1"]; old || string(got.Data["MeiGuJingZiChan"]) != "3.125" || string(got.Data["BaoLiu2"]) != "9" {
		t.Fatal(w.Body.String())
	}
}

func TestResponseEncodingFailure(t *testing.T) {
	w := httptest.NewRecorder()
	respondOK(w, &protocol.FinanceInfo{TongQiJingLiRun: math.NaN()})
	var got Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusInternalServerError ||
		got.Code != 1 || got.Msg == "" || got.Data != nil {
		t.Fatal(w.Code, w.Body.String(), err)
	}
}

func TestStandardRequestsRejectExtendedMarkets(t *testing.T) {
	c := &dedupClient{}
	s := &Server{pool: handlerPool(t, c)}
	for _, status := range []int{http.StatusBadRequest, http.StatusOK} {
		if status == http.StatusOK {
			s.exPool = migrationExPool(t, true)
		}
		mux := http.NewServeMux()
		s.registerRoutes(mux)
		for _, path := range []string{"/code/stocks?exchange=us", "/report/file?file=sample&code=us.AAPL", "/gbbq?code=us.AAPL", "/call_auction?code=us.AAPL"} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			var result Response
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != status || result.Code != 1 || result.Msg == "" || result.Data != nil || c.called != "" {
				t.Fatalf("%s: status=%d, body=%s, called=%q, err=%v", path, w.Code, w.Body, c.called, err)
			}
		}
	}
}

func TestHTTPStandardSecurityParameters(t *testing.T) {
	c := &dedupClient{}
	p := handlerPool(t, c)
	mux := http.NewServeMux()
	(&Server{pool: p, exPool: migrationExPool(t, true)}).registerRoutes(mux)
	for _, path := range []string{
		"/finance?exchange=sz&code=000001",
		"/company/category?exchange=sz&code=000001",
		"/company/content?exchange=sz&code=000001&filename=info.txt&start=7&length=4",
		"/finance?code=hk.00700",
		"/finance?code=sh.113052",
		"/finance?code=sz/bond.127045",
		"/finance?code=sh/index.600000",
		"/finance?code=600000.sh",
		"/finance?code=600000.1",
		"/finance?code=00001",
		"/finance?code=510300",
		"/company/category?code=sh.invalid",
		"/company/content?code=sh.600000&filename=info.txt&start=7",
		"/call_auction?code=sh.600000&date=20261210",
		"/call_auction?code=sh.600000&date=",
	} {
		c.called = ""
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusBadRequest || c.called != "" {
			t.Errorf("%s: status=%d, called=%q", path, w.Code, c.called)
		}
		t.Logf("%s status=%d", path, w.Code)
	}
}
