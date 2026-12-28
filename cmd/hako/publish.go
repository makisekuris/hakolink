package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"hakolink/internal/datadir"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// publishPaths runs once on a fresh in-memory server. The caller closes the
// server on any error, including a partially successful folder import.
func publishPaths(ctx context.Context, server *share.Server, paths []string, limits history.ShareLimits) (string, error) {
	group := history.Group{Name: "共享文件"}
	var items []share.FolderItem
	seen := make(map[string]bool)
	for _, input := range paths {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if input == "" {
			return "", errors.New("共享路径不能为空")
		}
		path, err := filepath.Abs(input)
		if err != nil {
			return "", fmt.Errorf("无法确定共享路径 %q（%w）", input, err)
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			file, err := share.SelectFolderFile(path, info)
			if err != nil {
				return "", err
			}
			if len(paths) == 1 {
				row, err := server.ShareWithLimits(path, limits)
				if err != nil {
					return "", fmt.Errorf("无法共享 %q（%w）", path, err)
				}
				return row.LinkPath, nil
			}
			items = append(items, share.FolderItem{FolderFile: file})
			continue
		}

		if len(paths) == 1 {
			if name := strings.TrimSpace(filepath.Base(path)); name != "" && name != string(filepath.Separator) {
				group.Name = name
			}
		}
		files, err := scanShareFolder(ctx, path)
		if err != nil {
			return "", err
		}
		for _, file := range files {
			if !seen[file.Path] {
				seen[file.Path] = true
				items = append(items, share.FolderItem{FolderFile: file})
			}
		}
	}
	if len(items) == 0 {
		return "", errors.New("没有可共享的普通文件")
	}
	result, err := server.ImportFolder(ctx, group, items, limits, nil)
	if err != nil {
		return "", err
	}
	if err := folderErrors(result.Issues); err != nil {
		return "", err
	}
	return share.GroupLinkPath(result.Group), nil
}

func scanShareFolder(ctx context.Context, root string) ([]share.FolderFile, error) {
	exclude, err := datadir.Default()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(exclude); errors.Is(err, os.ErrNotExist) {
		exclude = ""
	} else if err != nil {
		return nil, fmt.Errorf("无法检查 HakoLink 数据目录（%w）", err)
	}
	scan, err := share.ScanFolder(ctx, root, share.FolderOptions{Recursive: true, ExcludeDir: exclude})
	if err != nil {
		return nil, fmt.Errorf("无法扫描文件夹 %q（%w）", root, err)
	}
	return scan.Files, folderErrors(scan.Issues)
}

func folderErrors(issues []share.FolderIssue) error {
	var errs []error
	for _, issue := range issues {
		errs = append(errs, fmt.Errorf("无法共享 %q（%w）", issue.Path, issue.Err))
	}
	return errors.Join(errs...)
}
