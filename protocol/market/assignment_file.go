package market

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type fileStore struct {
	dir string
	err error
}

// FileStore saves assignments as <prefix>.json under dir. Use reports
// configuration and loading errors before replacing the current store.
func FileStore(dir string) Middleware { return WithStore(newFileStore(dir)) }

func newFileStore(dir string) fileStore {
	if dir == "" {
		return fileStore{err: errors.New("证券归属目录不能为空")}
	}
	abs, err := filepath.Abs(dir)
	return fileStore{dir: abs, err: err}
}

func (s fileStore) path(prefix string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if !validMarketKey(prefix) {
		return "", fmt.Errorf("无效的市场简称 %q", prefix)
	}
	return filepath.Join(s.dir, prefix+".json"), nil
}

func (s fileStore) Load(prefix string) (map[string]Exchange, error) {
	file, err := s.path(prefix)
	if err != nil {
		return nil, err
	}
	codes := make(map[string]Exchange)
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &codes); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if codes == nil {
		return nil, fmt.Errorf("%s: 证券归属必须是 JSON 对象", file)
	}
	return codes, nil
}

func (s fileStore) Save(prefix string, codes map[string]Exchange) error {
	file, err := s.path(prefix)
	if err != nil {
		return err
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".assignments-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := json.NewEncoder(tmp).Encode(codes); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
