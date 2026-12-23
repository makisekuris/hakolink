package share

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FolderOptions controls which entries ScanFolder visits.
type FolderOptions struct {
	Recursive     bool
	IncludeHidden bool
	ExcludeDir    string
}

// FolderFile is a regular file selected for import. Info is the Lstat result
// for Path, retained for an os.SameFile check before opening the file.
type FolderFile struct {
	Path string
	Info os.FileInfo

	// root is the explicitly selected file or the folder that was scanned.
	root string
}

// FolderIssue describes an entry which could not be inspected while scanning
// an otherwise usable folder.
type FolderIssue struct {
	Path string
	Err  error
}

// FolderScan contains regular files and recoverable issues found by a scan.
type FolderScan struct {
	Files  []FolderFile
	Issues []FolderIssue
}

var errFolderExcluded = errors.New("已跳过 HakoLink 数据目录")

// SelectFolderFile selects one file for ImportFolder without scanning its
// siblings. Pass the absolute path and its os.Lstat result.
func SelectFolderFile(path string, info os.FileInfo) (FolderFile, error) {
	if !filepath.IsAbs(path) {
		return FolderFile{}, fmt.Errorf("文件路径 %q 必须是绝对路径", path)
	}
	if folderScanLink(info) || !info.Mode().IsRegular() {
		return FolderFile{}, fmt.Errorf("无法共享 %q，请选择普通文件或文件夹", path)
	}
	return FolderFile{Path: path, Info: info, root: path}, nil
}

// ScanFolder reads metadata only. A root error stops the scan. Other errors
// belong in the preview, where the owner can still choose readable siblings.
func ScanFolder(ctx context.Context, root string, opts FolderOptions) (FolderScan, error) {
	var scan FolderScan
	if err := ctx.Err(); err != nil {
		return scan, err
	}
	if root == "" {
		return scan, errors.New("请选择文件夹")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return scan, err
	}
	var excluded os.FileInfo
	if opts.ExcludeDir != "" {
		excluded, err = os.Stat(opts.ExcludeDir)
		if err != nil {
			return scan, fmt.Errorf("无法检查 HakoLink 数据目录（%w）", err)
		}
	}

	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if stop := ctx.Err(); stop != nil {
			return stop
		}
		var info os.FileInfo
		if err == nil {
			info, err = entry.Info()
		}
		if err != nil {
			if path == root {
				return fmt.Errorf("无法扫描文件夹（%w）", err)
			}
			scan.Issues = append(scan.Issues, FolderIssue{Path: path, Err: err})
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if path == root {
			if folderScanLink(info) || !info.IsDir() {
				return errors.New("请选择普通文件夹，无法导入符号链接或目录别名")
			}
			if excluded != nil {
				under, err := folderScanUnder(root, excluded)
				if err != nil {
					return err
				}
				if under {
					scan.Issues = append(scan.Issues, FolderIssue{Path: path, Err: errFolderExcluded})
					return filepath.SkipDir
				}
			}
			return nil
		}

		skip := folderScanLink(info) || (!opts.IncludeHidden && folderScanHidden(entry.Name(), info))
		if entry.IsDir() {
			if skip || !info.IsDir() || !opts.Recursive {
				return filepath.SkipDir
			}
			if excluded != nil && os.SameFile(info, excluded) {
				scan.Issues = append(scan.Issues, FolderIssue{Path: path, Err: errFolderExcluded})
				return filepath.SkipDir
			}
		} else if !skip && info.Mode().IsRegular() {
			scan.Files = append(scan.Files, FolderFile{Path: path, Info: info, root: root})
		}
		return nil
	})
	return scan, err
}

// Resolve parent aliases first, then use directory identity so a differently
// cased spelling on a case-insensitive filesystem cannot bypass the exclusion.
func folderScanUnder(path string, excluded os.FileInfo) (bool, error) {
	current, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	for {
		info, err := os.Stat(current)
		if err != nil {
			return false, err
		}
		if os.SameFile(info, excluded) {
			return true, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false, nil
		}
		current = parent
	}
}

// Recheck the selection, including the directories a user could have
// replaced with links while the preview was on screen.
func checkFolderFile(file FolderFile) error {
	rel, err := filepath.Rel(file.root, file.Path)
	if err != nil || !filepath.IsLocal(rel) || !filepath.IsAbs(file.root) {
		return errors.New("文件不在选中的目录内")
	}
	for path := file.Path; path != file.root; {
		parent := filepath.Dir(path)
		if parent == path {
			return errors.New("文件不在选中的目录内")
		}
		info, err := os.Lstat(parent)
		if err != nil {
			return err
		}
		if folderScanLink(info) || !info.IsDir() {
			return fmt.Errorf("文件夹 %q 已被替换", parent)
		}
		path = parent
	}
	current, err := os.Lstat(file.Path)
	if err != nil {
		return err
	}
	if folderScanLink(current) || !file.matches(current) {
		return errors.New("文件已变更，请重新扫描")
	}
	return nil
}

func (f FolderFile) matches(info os.FileInfo) bool {
	return info.Mode().IsRegular() && os.SameFile(f.Info, info) &&
		info.Size() == f.Info.Size() && info.ModTime().Equal(f.Info.ModTime())
}

func folderScanHidden(name string, info os.FileInfo) bool {
	return name[0] == '.' || folderScanPlatformHidden(info)
}

func folderScanLink(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0 || folderScanPlatformReparse(info)
}
