package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Read saved settings that kept single-use separate from the request count.
func (l *ShareLimits) UnmarshalJSON(data []byte) error {
	type storedLimits ShareLimits
	var saved struct {
		storedLimits
		SingleUse bool `json:"singleUse"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*l = ShareLimits(saved.storedLimits)
	if saved.SingleUse {
		l.MaxRequests = 1
	}
	return l.Validate()
}

// Open reads existing history without creating files. An empty path selects
// an in-memory store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, files: make(map[string]*fileHistory), active: make(map[string]reservation)}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.files); err != nil {
		return nil, fmt.Errorf("读取下载历史 %q 失败（%w）", path, err)
	}
	if s.files == nil {
		return nil, fmt.Errorf("下载历史 %q 缺少文件列表", path)
	}
	for key, entry := range s.files {
		if entry == nil || entry.File.Path != key {
			return nil, fmt.Errorf("下载历史 %q 包含无效文件记录 %q", path, key)
		}
		for _, d := range entry.Downloads {
			if d == nil || d.ID == "" || d.File.Path != key || len(d.Attempts) == 0 {
				return nil, fmt.Errorf("下载历史 %q 包含无效连接记录 %q", path, key)
			}
			for _, a := range d.Attempts {
				entry.count(d, a)
			}
		}
	}
	s.revision++
	return s, nil
}

// save runs under s.mu. Holding it through rename keeps concurrent finalizations
// in the same order in memory and on disk.
func (s *Store) save() error {
	s.revision++
	if s.path != "" {
		s.err = writeHistory(s.path, s.files)
	}
	return s.err
}

func writeHistory(path string, files map[string]*fileHistory) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	err = json.NewEncoder(tmp).Encode(files)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
