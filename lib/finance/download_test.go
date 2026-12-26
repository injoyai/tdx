package finance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func serve(t *testing.T, name string, data []byte, edit func(*http.Request, *http.Response)) *[]string {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	var ranges []string
	client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://data.tdx.com.cn/vipdoc/"+name || req.Header.Get("Accept-Encoding") != "identity" {
			t.Fatal(req.URL, req.Header)
		}
		tag := `"v1"`
		res := &http.Response{StatusCode: 200, Header: make(http.Header), ContentLength: int64(len(data)), Body: http.NoBody}
		res.Header.Set("ETag", tag)
		if req.Method == http.MethodGet {
			if req.Header.Get("If-Match") != tag {
				t.Fatal("未锁定版本")
			}
			raw := req.Header.Get("Range")
			ranges = append(ranges, raw)
			var start, end int
			if _, err := fmt.Sscanf(raw, "bytes=%d-%d", &start, &end); err != nil || start < 0 || end < start || end >= len(data) {
				t.Fatal(raw, err)
			}
			res.StatusCode = 206
			res.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
			res.ContentLength = int64(end - start + 1)
			res.Body = io.NopCloser(bytes.NewReader(data[start : end+1]))
		} else if req.Method != http.MethodHead {
			t.Fatal(req.Method)
		}
		if edit != nil {
			edit(req, res)
		}
		return res, nil
	})}
	return &ranges
}

func TestDownload(t *testing.T) {
	report := entry{"gpcw20241231.dat", reportData(20241231, 314, "600519")}
	inner := entry{"gpcw20241231.zip", pack(t, report)}
	data := pack(t, entry{"gpcw.txt", []byte(inner.line())}, report, inner, entry{"other", make([]byte, chunkSize)})
	ranges := serve(t, Reports, data, nil)
	dir := t.TempDir()
	path, err := Download(context.Background(), Reports, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(*ranges) != 2 || (*ranges)[0] != fmt.Sprintf("bytes=0-%d", chunkSize-1) ||
		(*ranges)[1] != fmt.Sprintf("bytes=%d-%d", chunkSize, len(data)-1) {
		t.Fatal(*ranges)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, data) {
		t.Fatal("下载文件不一致", err)
	}
	a, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err := a.GetReports(Query{})
	if err != nil || len(rows) != 1 {
		t.Fatal(len(rows), err)
	}
}

func TestOpenRangesAndCancellation(t *testing.T) {
	gp := entry{"gpsh600519.dat", record(16, 20250102, 1.25, 0)}
	data := pack(t, gp, entry{"padding", make([]byte, chunkSize)}, entry{"gpszsh.txt", []byte(gp.line())})
	ranges := serve(t, Stocks, data, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := Open(ctx, Stocks)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(*ranges) != 1 {
		t.Fatalf("打开时额外读取了证券数据 %v", *ranges)
	}
	rows, err := a.GetStocks(Query{Code: "600519"})
	if err != nil || len(rows) != 1 || rows[0].Value1 != 12500 || len(*ranges) != 2 {
		t.Fatal(rows, err, *ranges)
	}
	cancel()
	if _, err = a.GetStocks(Query{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = Open(context.Background(), "../file"); err == nil {
		t.Fatal("无效包名")
	}
}

func TestVersionChangeBetweenRanges(t *testing.T) {
	gp := entry{"gpsh600519.dat", record(16, 20250102, 1.25, 0)}
	data := pack(t, gp, entry{"padding", make([]byte, chunkSize)}, entry{"gpszsh.txt", []byte(gp.line())})
	serve(t, Stocks, data, func(req *http.Request, res *http.Response) {
		if req.Header.Get("Range") == fmt.Sprintf("bytes=0-%d", chunkSize-1) {
			res.Header.Set("ETag", `"v2"`)
		}
	})
	a, err := Open(context.Background(), Stocks)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if r, err := a.GetStocks(Query{}); err == nil || r != nil {
		t.Fatal("合并了两个版本")
	}
}

func TestRejectInvalidResponse(t *testing.T) {
	for name, edit := range map[string]func(*http.Response){
		"ignored": func(r *http.Response) { r.StatusCode = 200 },
		"changed": func(r *http.Response) { r.StatusCode = 412 },
		"etag":    func(r *http.Response) { r.Header.Del("ETag") },
		"range":   func(r *http.Response) { r.Header.Set("Content-Range", "bytes 1-4/5") },
		"length":  func(r *http.Response) { r.ContentLength++ },
		"short":   func(r *http.Response) { r.Body = http.NoBody },
		"long":    func(r *http.Response) { r.ContentLength = -1; r.Body = io.NopCloser(bytes.NewReader([]byte("12345"))) },
	} {
		t.Run(name, func(t *testing.T) {
			serve(t, Stocks, []byte("1234"), func(req *http.Request, r *http.Response) {
				if req.Method == http.MethodGet {
					edit(r)
				}
			})
			remote, err := connect(context.Background(), Stocks)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := remote.part(0, 3); err == nil || b != nil {
				t.Fatal("接受了错误分段", b)
			}
		})
	}
	for _, tag := range []string{"", `W/"v1"`, "*"} {
		serve(t, Stocks, []byte("1234"), func(_ *http.Request, r *http.Response) { r.Header.Set("ETag", tag) })
		if _, err := connect(context.Background(), Stocks); err == nil {
			t.Errorf("接受了无效 ETag %s", tag)
		}
	}
}

func TestDownloadPreservesPreviousVersion(t *testing.T) {
	gp := entry{"gpsh600519.dat", record(16, 20250102, 1.25, 0)}
	list := entry{"gpszsh.txt", []byte(gp.line())}
	valid := pack(t, gp, list)
	badCRC := bytes.Clone(valid)
	badCRC[30+len(gp.name)] ^= 1
	dir := t.TempDir()
	path := filepath.Join(dir, Stocks)
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{
		badCRC, valid[:len(valid)-20], pack(t, gp),
		pack(t, entry{gp.name, record(16, 20250102, 1.5, 0)}, list),
	} {
		serve(t, Stocks, data, nil)
		if _, err := Download(context.Background(), Stocks, dir); err == nil {
			t.Fatal("坏包替换了旧版本")
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "old" {
			t.Fatal(string(b), err)
		}
	}
	serve(t, Stocks, valid, nil)
	if _, err := Download(context.Background(), Stocks, dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, valid) {
		t.Fatal("替换失败", err)
	}
}
