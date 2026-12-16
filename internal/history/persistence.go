package history

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func validateLink(link Link) error {
	if link == (Link{}) {
		return nil
	}
	if link.ID == "" || len(link.ID) > 255 {
		return errors.New("下载链接标识无效")
	}
	for _, r := range link.ID {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_') {
			return fmt.Errorf("下载链接标识包含不安全字符 %q", link.ID)
		}
	}
	if len(link.SampleSHA256) != 64 {
		return errors.New("下载链接的 SHA-256 摘要无效")
	}
	if _, err := hex.DecodeString(link.SampleSHA256); err != nil {
		return fmt.Errorf("下载链接的 SHA-256 摘要无效（%w）", err)
	}
	if (link.VolumeID == "") != (link.RelativePath == "") {
		return errors.New("下载链接缺少卷标识或相对路径")
	}
	if strings.IndexByte(link.VolumeID, 0) >= 0 {
		return errors.New("下载链接卷标识包含 NUL 字符")
	}
	if err := validateRelativePath(link.RelativePath); err != nil {
		return err
	}
	return nil
}

// RelativePath is independent from the absolute File.Path so a volume can be
// mounted at a different directory on the next launch. Reject paths that can
// escape the volume root on either Unix or Windows.
func validateRelativePath(path string) error {
	if path == "" {
		return nil
	}
	if strings.IndexByte(path, 0) >= 0 {
		return errors.New("下载链接相对路径包含 NUL 字符")
	}
	if !filepath.IsLocal(path) {
		return fmt.Errorf("下载链接相对路径必须保持在卷内：%q", path)
	}
	return nil
}

// A nonzero link must carry enough metadata to safely restore a source. Old
// records with an empty Link remain readable even when their File is sparse.
func validateFileForLink(file File, link Link) error {
	if err := file.Limits.Validate(); err != nil {
		return err
	}
	if link == (Link{}) {
		return nil
	}
	if !filepath.IsAbs(file.Path) {
		return fmt.Errorf("活动下载链接的文件路径必须为绝对路径：%q", file.Path)
	}
	if file.SharedAt.IsZero() || file.Name != filepath.Base(file.Path) {
		return fmt.Errorf("下载链接缺少共享时间或文件名不符（%q）", file.Path)
	}
	if file.Size < 0 {
		return fmt.Errorf("活动下载链接的文件大小无效：%d", file.Size)
	}
	return nil
}

func validAttemptStatus(status Status) bool {
	switch status {
	case Completed, Interrupted, Stopped, SourceModified:
		return true
	default:
		return false
	}
}

func (s *Store) validateLinkUniqueness(path string, link Link) error {
	if link == (Link{}) {
		return nil
	}
	for otherPath, entry := range s.files {
		if otherPath != path && entry != nil && entry.Link.ID == link.ID {
			return fmt.Errorf("下载链接标识 %q 已被文件 %q 使用", link.ID, otherPath)
		}
	}
	return nil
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
	linkIDs := make(map[string]string)
	for key, entry := range s.files {
		if entry == nil || entry.File.Path != key {
			return nil, fmt.Errorf("下载历史 %q 包含无效文件记录 %q", path, key)
		}
		if err := validateFileForLink(entry.File, entry.Link); err != nil {
			return nil, fmt.Errorf("下载历史 %q 的文件 %q 无效（%w）", path, key, err)
		}
		if err := validateLink(entry.Link); err != nil {
			return nil, fmt.Errorf("下载历史 %q 的链接 %q 无效（%w）", path, key, err)
		}
		if entry.UsedRequests > entry.File.Limits.MaxRequests {
			return nil, fmt.Errorf("下载历史 %q 的文件 %q 请求次数超出上限", path, key)
		}
		if entry.Link != (Link{}) {
			if previous, exists := linkIDs[entry.Link.ID]; exists {
				return nil, fmt.Errorf("下载历史 %q 重复使用链接标识 %q（%s 和 %s）", path, entry.Link.ID, previous, key)
			}
			linkIDs[entry.Link.ID] = key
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
