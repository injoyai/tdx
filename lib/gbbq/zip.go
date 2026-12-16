package gbbq

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func extractZIP(zipName, filePath, required string) error {
	r, err := zip.OpenReader(zipName)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(filePath, os.ModePerm); err != nil {
		return err
	}
	root, err := os.OpenRoot(filePath)
	if err != nil {
		return err
	}
	defer root.Close()
	found := false
	for _, k := range r.Reader.File {
		name, err := filepath.Localize(path.Clean(k.Name))
		if err != nil || strings.Contains(k.Name, "\\") {
			return fmt.Errorf("zip: invalid path %q", k.Name)
		}
		if k.FileInfo().IsDir() {
			if err := root.MkdirAll(name, os.ModePerm); err != nil {
				return err
			}
			continue
		}
		if !k.Mode().IsRegular() {
			return fmt.Errorf("zip: unsupported file type %q", k.Name)
		}
		if err := root.MkdirAll(filepath.Dir(name), os.ModePerm); err != nil {
			return err
		}
		if err := func() error {
			f, err := k.Open()
			if err != nil {
				return err
			}
			defer f.Close()
			w, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0666)
			if err != nil {
				return err
			}
			_, err = io.Copy(w, f)
			return errors.Join(err, w.Close())
		}(); err != nil {
			return err
		}
		found = found || name == required
	}
	if required != "" && !found {
		return fmt.Errorf("zip: missing regular file %q", required)
	}
	return nil
}

func publishZIPFiles(root *os.Root, stage string) error {
	staged, err := fs.Sub(root.FS(), stage)
	if err != nil {
		return err
	}
	return fs.WalkDir(staged, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." || name == "gbbq" {
			return nil
		}
		local, err := filepath.Localize(name)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return root.MkdirAll(local, os.ModePerm)
		}
		return root.Rename(filepath.Join(stage, local), local)
	})
}
