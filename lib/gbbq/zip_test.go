package gbbq

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// 零条记录的股本文件只包含四字节的记录数。
const emptyGBBQ = "\x00\x00\x00\x00"

type archiveEntry struct {
	name string
	mode os.FileMode
	data string
}

func writeArchive(t *testing.T, dir string, entries ...archiveEntry) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, entry := range entries {
		h := &zip.FileHeader{Name: entry.name}
		h.SetMode(entry.mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(entry.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "input.zip")
	if err := os.WriteFile(file, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestExtractZIPConfinesFiles(t *testing.T) {
	for _, name := range []string{"../escaped.txt", "/escaped.txt", "a/../../escaped.txt", `..\escaped.txt`} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := writeArchive(t, dir, archiveEntry{name, 0600, emptyGBBQ})
			if err := extractZIP(file, filepath.Join(dir, "out"), ""); err == nil {
				t.Fatal("unsafe archive path accepted")
			}
			if _, err := os.Stat(filepath.Join(dir, "escaped.txt")); !os.IsNotExist(err) {
				t.Fatal("outside file created", err)
			}
		})
	}
	for _, name := range []string{"nested/file.txt", "./nested/file.txt", "nested/sub/../file.txt"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out")
			file := writeArchive(t, dir, archiveEntry{name, 0600, emptyGBBQ})
			if err := extractZIP(file, out, ""); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(filepath.Join(out, "nested/file.txt")); err != nil || string(b) != emptyGBBQ {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestExtractZIPRejectsSymlinkEscapes(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "directory"}[directory], func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "out")
			if err := os.Mkdir(out, 0700); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(dir, "sentinel")
			if err := os.WriteFile(sentinel, []byte("preserve"), 0600); err != nil {
				t.Fatal(err)
			}
			name, target := "link", sentinel
			if directory {
				name, target = "link/sentinel", dir
			}
			if err := os.Symlink(target, filepath.Join(out, "link")); err != nil {
				t.Skip("symlink unavailable:", err)
			}
			if err := extractZIP(writeArchive(t, dir, archiveEntry{name, 0600, emptyGBBQ}), out, ""); err == nil {
				t.Fatal("existing symlink escaped root")
			}
			if b, err := os.ReadFile(sentinel); err != nil || string(b) != "preserve" {
				t.Fatal("outside file changed", err)
			}
		})
	}
	dir := t.TempDir()
	if err := extractZIP(writeArchive(t, dir, archiveEntry{"link", os.ModeSymlink | 0600, emptyGBBQ}), filepath.Join(dir, "out"), ""); err == nil {
		t.Fatal("archive symlink accepted")
	}
}
