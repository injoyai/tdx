package gbbq

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type downloadTransport func(*http.Request) (*http.Response, error)

func (t downloadTransport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func serveArchive(t *testing.T, file string) {
	t.Helper()
	previous := downloadClient
	t.Cleanup(func() { downloadClient = previous })
	downloadClient = &http.Client{Transport: downloadTransport(func(*http.Request) (*http.Response, error) {
		body, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}
}

func TestDownloadAndDecode(t *testing.T) {
	serveArchive(t, writeArchive(t, t.TempDir(),
		archiveEntry{"gbbq", 0600, emptyGBBQ},
		archiveEntry{"nested/other.txt", 0600, "other"},
	))
	dir := t.TempDir()
	if rows, err := DownloadAndDecode(dir); err != nil || len(rows) != 0 {
		t.Fatalf("empty archive member: got %d records, err = %v", len(rows), err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "gbbq", "nested", "other.txt")); err != nil || string(b) != "other" {
		t.Fatalf("additional member: got %q, err = %v", b, err)
	}
}

func TestDownloadPreservesFileOnInvalidArchive(t *testing.T) {
	valid := writeArchive(t, t.TempDir(), archiveEntry{"gbbq", 0600, emptyGBBQ})
	original, err := os.ReadFile(valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		entry archiveEntry
	}{
		{name: "missing", entry: archiveEntry{"other", 0600, emptyGBBQ}},
		{name: "nested", entry: archiveEntry{"nested/gbbq", 0600, emptyGBBQ}},
		{name: "directory", entry: archiveEntry{"gbbq/", os.ModeDir | 0700, ""}},
		{name: "truncated", entry: archiveEntry{"gbbq", 0600, "\x01\x00\x00\x00"}},
		{name: "badCRC", entry: archiveEntry{"gbbq", 0600, emptyGBBQ}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			serveArchive(t, valid)
			dir := t.TempDir()
			filename, err := Download(dir)
			if err != nil || filename != filepath.Join(dir, "gbbq", "gbbq") {
				t.Fatalf("Download returned %q, %v", filename, err)
			}

			file := writeArchive(t, t.TempDir(), tt.entry)
			if tt.name == "badCRC" {
				// ZIP 本地文件头 30 字节，未压缩的数据紧随文件名。
				b := bytes.Clone(original)
				b[30+len(tt.entry.name)] ^= 1
				if err := os.WriteFile(file, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			serveArchive(t, file)
			if _, err := DownloadAndDecode(dir); err == nil {
				t.Error("DownloadAndDecode accepted invalid archive")
			}
			if name, err := Download(dir); err == nil || name != "" {
				t.Errorf("Download returned %q, %v for invalid archive", name, err)
			}
			if b, err := os.ReadFile(filename); err != nil || string(b) != emptyGBBQ {
				t.Errorf("previous file changed: %x, %v", b, err)
			}
			if b, err := os.ReadFile(filepath.Join(dir, "gbbq.zip")); err != nil || !bytes.Equal(b, original) {
				t.Errorf("previous archive changed: %v", err)
			}
		})
	}
}

func TestDownloadTimeout(t *testing.T) {
	previous := downloadClient
	if previous.Timeout <= 0 {
		t.Fatal("missing download timeout")
	}
	t.Cleanup(func() { downloadClient = previous })
	downloadClient = &http.Client{Timeout: 20 * time.Millisecond, Transport: downloadTransport(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() })}
	if _, err := Download(t.TempDir()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("download ignored timeout", err)
	}
}
