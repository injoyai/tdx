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

type cacheEntry struct {
	src    string // 空表示需要创建目录
	dst    string
	backup string // 仅替换已有普通文件时使用
}

func prepareZIPFiles(root *os.Root, tmp, stage string) ([]cacheEntry, error) {
	files := filepath.Join(stage, "files")
	staged, err := fs.Sub(root.FS(), filepath.ToSlash(files))
	if err != nil {
		return nil, err
	}
	var entries []cacheEntry
	// 按父目录在前的顺序逐级检查，拒绝跟随已有符号链接。
	add := func(src, dst, backupDir string) error {
		e := cacheEntry{src: src, dst: dst}
		info, err := root.Lstat(dst)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case src == "" && info.IsDir():
			return nil
		case src == "" || !info.Mode().IsRegular():
			return fmt.Errorf("gbbq: conflicting cache path %q", dst)
		default:
			if err := root.Chmod(src, info.Mode().Perm()); err != nil {
				return err
			}
			e.backup = filepath.Join(backupDir, fmt.Sprintf("old-%d", len(entries)))
		}
		entries = append(entries, e)
		return nil
	}
	err = fs.WalkDir(staged, ".", func(name string, entry fs.DirEntry, err error) error {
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
		var src string
		if !entry.IsDir() {
			src = filepath.Join(files, local)
		}
		return add(src, filepath.Join("gbbq", local), stage)
	})
	if err != nil {
		return nil, err
	}
	// 股本文件最后发布。备份与各自的暂存文件放在同一文件系统。
	if err := add(filepath.Join(tmp, "gbbq.zip"), "gbbq.zip", tmp); err != nil {
		return nil, err
	}
	if err := add(filepath.Join(files, "gbbq"), filepath.Join("gbbq", "gbbq"), stage); err != nil {
		return nil, err
	}
	return entries, nil
}

func publishZIPFiles(root *os.Root, entries []cacheEntry) (err, rollbackErr error) {
	for i, e := range entries {
		moved := false
		if e.src == "" {
			err = root.Mkdir(e.dst, os.ModePerm)
		} else {
			// 硬链接允许单文件原子替换。不支持时先将原文件移入备份。
			if e.backup != "" && root.Link(e.dst, e.backup) != nil {
				err = root.Rename(e.dst, e.backup)
				moved = err == nil
			}
			if err == nil {
				err = root.Rename(e.src, e.dst)
			}
		}
		if err == nil {
			continue
		}
		if !moved {
			i--
		}
		for ; i >= 0; i-- {
			prev := entries[i]
			if prev.backup != "" {
				rollbackErr = errors.Join(rollbackErr, root.Rename(prev.backup, prev.dst))
			} else {
				rollbackErr = errors.Join(rollbackErr, root.Remove(prev.dst))
			}
		}
		return err, rollbackErr
	}
	return nil, nil
}
