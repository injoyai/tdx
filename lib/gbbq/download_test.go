package gbbq

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"
)

type downloadTransport func(*http.Request) (*http.Response, error)

func (t downloadTransport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestDownloadAndDecode(t *testing.T) {
	file := writeArchive(t, t.TempDir(), "gbbq", 0600)
	previous := downloadClient
	t.Cleanup(func() { downloadClient = previous })
	downloadClient = &http.Client{Transport: downloadTransport(func(*http.Request) (*http.Response, error) {
		body, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}
	if rows, err := DownloadAndDecode(t.TempDir()); err != nil || len(rows) != 0 {
		t.Fatalf("empty archive member: got %d records, err = %v", len(rows), err)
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
