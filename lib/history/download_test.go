package history

import (
	"archive/zip"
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

func serve(t *testing.T, name string, b []byte, edit func(*http.Request, *http.Response)) *[]string {
	t.Helper()
	want := "https://data.tdx.com.cn/vipdoc/hsjday.zip"
	if name == Stats {
		want = "https://www.tdx.com.cn/products/data/data/zbca/ScJyData_zbca.zip"
	}
	old := client
	t.Cleanup(func() { client = old })
	var ranges []string
	client = &http.Client{Transport: transport(func(q *http.Request) (*http.Response, error) {
		if q.URL.String() != want || q.Header.Get("Accept-Encoding") != "identity" {
			t.Fatal(q.URL, q.Header)
		}
		r := &http.Response{StatusCode: 200, Header: make(http.Header), ContentLength: int64(len(b)), Body: http.NoBody}
		r.Header.Set("ETag", `"v1"`)
		switch q.Method {
		case "HEAD":
		case "GET":
			if q.Header.Get("If-Match") != `"v1"` {
				t.Fatal(q.Header)
			}
			h := q.Header.Get("Range")
			ranges = append(ranges, h)
			var start, end int
			if _, err := fmt.Sscanf(h, "bytes=%d-%d", &start, &end); err != nil || start < 0 || end < start || end >= len(b) {
				t.Fatal(h)
			}
			r.StatusCode = 206
			r.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(b)))
			r.ContentLength = int64(end - start + 1)
			r.Body = io.NopCloser(bytes.NewReader(b[start : end+1]))
		default:
			t.Fatal(q.Method)
		}
		if edit != nil {
			edit(q, r)
		}
		return r, nil
	})}
	return &ranges
}

func TestRemote(t *testing.T) {
	b := pack(t, entry{"sz/lday/sz000001.day", record(20250102)}, entry{"padding", make([]byte, 2<<20)})
	ranges := serve(t, Days, b, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a, err := Open(ctx, Days)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(*ranges) != 1 {
		t.Fatal(*ranges)
	}
	rows, err := a.GetDays(Query{Code: "000001"})
	if err != nil || len(rows) != 1 || len(*ranges) != 2 {
		t.Fatal(rows, err, *ranges)
	}
	d := rows[0].Kline
	if d == nil || rows[0].Raw != nil || d.Open != 123.45 || d.High != 125 || d.Low != 120 || d.Close != 121 || d.Volume != 103 || d.Amount != 123.25 {
		t.Fatal(d)
	}
	cancel()
	if _, err = a.GetDays(Query{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = Open(t.Context(), "../bad"); err == nil {
		t.Fatal("未拒绝无效包名")
	}
	serve(t, Days, b, func(q *http.Request, r *http.Response) {
		if q.Header.Get("Range") == "bytes=0-262143" {
			r.Header.Set("ETag", `"v2"`)
		}
	})
	a, err = Open(t.Context(), Days)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if rows, err := a.GetDays(Query{}); err == nil || rows != nil {
		t.Fatal("合并了不同版本")
	}
}

func TestWindowsArchivePaths(t *testing.T) {
	t.Setenv("GODEBUG", "zipinsecurepath=0")
	d := entry{"sh\\lday\\sh600000.day", record(20250102)}
	b := pack(t, d)
	serve(t, Days, b, nil)
	dir := t.TempDir()
	path, err := Download(t.Context(), Days, dir)
	if err != nil {
		t.Fatal(err)
	}
	local, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	online, err := Open(t.Context(), Days)
	if err != nil {
		t.Fatal(err)
	}
	defer online.Close()
	for _, a := range []*Archive{local, online} {
		rows, err := a.GetDays(Query{})
		if err != nil || len(rows) != 1 || rows[0].Code != "sh.600000" {
			t.Fatal(rows, err)
		}
	}
	for _, name := range []string{"../file", "sh\\..\\file", "/abs", "C:\\file", "\\\\server\\file"} {
		serve(t, Days, pack(t, d, entry{name, nil}), nil)
		if _, err := Open(t.Context(), Days); !errors.Is(err, zip.ErrInsecurePath) {
			t.Fatal(name, err)
		}
		if _, err := Download(t.Context(), Days, dir); !errors.Is(err, zip.ErrInsecurePath) {
			t.Fatal(name, err)
		}
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, b) {
		t.Fatal("非法路径覆盖了已有文件", err)
	}
}

func TestDownload(t *testing.T) {
	b := pack(t, entry{"ScJyData_zbca.csv", []byte(csvSample)}, entry{"padding", make([]byte, chunkSize)})
	ranges := serve(t, Stats, b, nil)
	path, err := Download(t.Context(), Stats, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(*ranges) != 2 || (*ranges)[0] != fmt.Sprintf("bytes=0-%d", chunkSize-1) || (*ranges)[1] != fmt.Sprintf("bytes=%d-%d", chunkSize, len(b)-1) {
		t.Fatal(*ranges)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, b) {
		t.Fatal("整包不一致", err)
	}
	a, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if rows, err := a.GetStats(Query{}); err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	a, err = Open(t.Context(), Stats)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if rows, err := a.GetStats(Query{}); err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
}

func TestFailedDownload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Stats)
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	b := pack(t, entry{"ScJyData_zbca.csv", []byte(csvSample)})
	for _, kind := range []string{"weak", "missing", "status", "version", "range", "short", "long", "length", "crc", "wrong", "truncated"} {
		t.Run(kind, func(t *testing.T) {
			body := bytes.Clone(b)
			switch kind {
			case "crc":
				body[30+len("ScJyData_zbca.csv")] ^= 1
			case "wrong":
				body = pack(t, entry{"sh/lday/sh600000.day", record(20250102)})
			case "truncated":
				body = body[:len(body)-10]
			}
			serve(t, Stats, body, func(q *http.Request, r *http.Response) {
				if q.Method == "HEAD" {
					if kind == "weak" {
						r.Header.Set("ETag", `W/"v1"`)
					}
					if kind == "missing" {
						r.Header.Del("ETag")
					}
					return
				}
				switch kind {
				case "status":
					r.StatusCode = 200
				case "version":
					r.Header.Set("ETag", `"v2"`)
				case "range":
					r.Header.Set("Content-Range", "bytes 1-5/6")
				case "short":
					r.Body = http.NoBody
				case "long":
					r.ContentLength = -1
					r.Body = io.NopCloser(bytes.NewReader(append(body, 1)))
				case "length":
					r.ContentLength++
				}
			})
			if _, err := Download(t.Context(), Stats, dir); err == nil {
				t.Fatal("下载异常未报错")
			}
			if old, err := os.ReadFile(path); err != nil || string(old) != "old" {
				t.Fatal("覆盖旧版本", err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
		})
	}
}
