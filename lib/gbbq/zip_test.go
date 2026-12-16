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

func TestPublishZIPFilesRollback(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const stage = "gbbq/stage"
	for _, dir := range []string{"tmp", stage + "/files/b/c"} {
		if err := root.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	modes := make(map[string]os.FileMode)
	for _, name := range []string{"gbbq.zip", "gbbq/gbbq", "gbbq/a.txt", "gbbq/user.txt"} {
		if err := root.WriteFile(name, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
		modes[name] = cachePerm(t, filepath.Join(root.Name(), name))
	}
	for _, name := range []string{"tmp/gbbq.zip", stage + "/files/gbbq", stage + "/files/a.txt", stage + "/files/b/c/new"} {
		if err := root.WriteFile(name, []byte("new"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := prepareZIPFiles(root, "tmp", stage)
	if err != nil {
		t.Fatal(err)
	}
	// 预检后移走最后一个暂存文件，使替换 ZIP 成功后才触发错误。
	if err := root.Remove(stage + "/files/gbbq"); err != nil {
		t.Fatal(err)
	}
	if err, rollbackErr := publishZIPFiles(root, entries); err == nil || rollbackErr != nil {
		t.Fatalf("publish error = %v, rollback error = %v", err, rollbackErr)
	}
	for name, want := range modes {
		if b, err := root.ReadFile(name); err != nil || string(b) != "old" {
			t.Errorf("changed %s: %q, %v", name, b, err)
		}
		if got := cachePerm(t, filepath.Join(root.Name(), name)); got != want {
			t.Errorf("%s: mode = %04o, want %04o", name, got, want)
		}
	}
	for _, name := range []string{"tmp/gbbq.zip", "gbbq/b"} {
		if _, err := root.Stat(name); !os.IsNotExist(err) {
			t.Errorf("unexpected %s after rollback: %v", name, err)
		}
	}
}
