package history

import (
	"errors"
	"fmt"
)

// These sentinels identify owner-facing domain failures. Their historical
// Chinese text is kept for callers that still display Error() directly; the
// desktop locale package matches their identity instead of their text.
var (
	ErrInvalidShareLifetime = errors.New("有效期超出可用的小时范围")

	// ErrGroupMemberChanged means the owner needs to select the current member
	// again.
	ErrGroupMemberChanged  = errors.New("分组归属或文件版本已变更，请重新选择")
	ErrEmptyGroupName      = errors.New("分组名称不能为空")
	ErrGroupNameNUL        = errors.New("分组名称不能包含 NUL 字符")
	ErrNoFilesSelected     = errors.New("请选择要删除的文件")
	ErrSelectionPath       = errors.New("选中的文件缺少路径")
	ErrSelectionDuplicate  = errors.New("选中的文件被重复选择")
	ErrSelectionChanged    = errors.New("选中的文件已发生变化，请重新选择")
	ErrGroupChanged        = errors.New("分组已发生变化，请重新选择")
	ErrImportEmpty         = errors.New("导入文件不能为空")
	ErrGroupNameExists     = errors.New("分组名称已存在")
	ErrGroupNotFound       = errors.New("找不到分组")
	ErrImportLinkDisabled  = errors.New("新导入文件的下载链接必须开启")
	ErrFileAlreadyShared   = errors.New("文件已有共享记录")
	ErrDuplicateImport     = errors.New("文件被重复导入")
	ErrLinkAlreadyUsed     = errors.New("下载链接标识已被文件使用")
	ErrShareVersionMissing = errors.New("找不到文件的当前分享版本")
	ErrPathOccupied        = errors.New("新路径已有共享记录")
	ErrDownloadFinishing   = errors.New("原路径仍有下载正在结束")
	ErrDownloadClosed      = errors.New("文件的下载链接已关闭")
	ErrDownloadsExhausted  = errors.New("文件的下载次数已用尽")
)

// GroupNameExistsError retains the name that conflicted with another group.
type GroupNameExistsError struct{ Name string }

func (e GroupNameExistsError) Error() string {
	return fmt.Sprintf("分组名称 %q 已存在", e.Name)
}

func (GroupNameExistsError) Unwrap() error { return ErrGroupNameExists }

// GroupNotFoundError retains the identifier selected by the owner.
type GroupNotFoundError struct{ ID string }

func (e GroupNotFoundError) Error() string { return fmt.Sprintf("找不到分组 %q", e.ID) }

func (GroupNotFoundError) Unwrap() error { return ErrGroupNotFound }

// SelectionDuplicateError identifies the duplicate path in a selection.
type SelectionDuplicateError struct{ Path string }

func (e SelectionDuplicateError) Error() string {
	return fmt.Sprintf("文件 %q 被重复选择", e.Path)
}

func (SelectionDuplicateError) Unwrap() error { return ErrSelectionDuplicate }

// SelectionChangedError identifies the path whose saved snapshot is stale.
type SelectionChangedError struct{ Path string }

func (e SelectionChangedError) Error() string {
	return fmt.Sprintf("文件 %q 已发生变化，请重新选择", e.Path)
}

func (SelectionChangedError) Unwrap() error { return ErrSelectionChanged }

// ImportFileError carries the path for a newly imported file that cannot be
// admitted. Kind is one of ErrImportLinkDisabled, ErrFileAlreadyShared, or
// ErrDuplicateImport.
type ImportFileError struct {
	Kind error
	Path string
}

func (e ImportFileError) Error() string {
	switch e.Kind {
	case ErrImportLinkDisabled:
		return fmt.Sprintf("新导入文件 %q 的下载链接必须开启", e.Path)
	case ErrFileAlreadyShared:
		return fmt.Sprintf("文件 %q 已有共享记录", e.Path)
	case ErrDuplicateImport:
		return fmt.Sprintf("文件 %q 被重复导入", e.Path)
	default:
		return e.Kind.Error()
	}
}

func (e ImportFileError) Unwrap() error { return e.Kind }

// LinkConflictError retains both the link and the path that already owns it.
type LinkConflictError struct {
	LinkID string
	Path   string
}

func (e LinkConflictError) Error() string {
	return fmt.Sprintf("下载链接标识 %q 已被文件 %q 使用", e.LinkID, e.Path)
}

func (LinkConflictError) Unwrap() error { return ErrLinkAlreadyUsed }

// PathError retains the path involved in an owner-facing history operation.
// Kind is one of ErrShareVersionMissing, ErrPathOccupied,
// ErrDownloadFinishing, ErrDownloadClosed, or ErrDownloadsExhausted.
type PathError struct {
	Kind error
	Path string
}

func (e PathError) Error() string {
	switch e.Kind {
	case ErrShareVersionMissing:
		return fmt.Sprintf("找不到文件 %q 的当前分享版本", e.Path)
	case ErrPathOccupied:
		return fmt.Sprintf("新路径 %q 已有共享记录", e.Path)
	case ErrDownloadFinishing:
		return fmt.Sprintf("原路径 %q 仍有下载正在结束", e.Path)
	case ErrDownloadClosed:
		return fmt.Sprintf("文件 %q 的下载链接已关闭", e.Path)
	case ErrDownloadsExhausted:
		return fmt.Sprintf("文件 %q 的下载次数已用尽", e.Path)
	default:
		return e.Kind.Error()
	}
}

func (e PathError) Unwrap() error { return e.Kind }

var ErrMissingLists = errors.New("下载历史缺少文件或分组列表")

// HistoryReadError identifies the history file the owner needs to repair.
type HistoryReadError struct {
	Path string
	Err  error
}

func (e HistoryReadError) Error() string {
	if e.Err == ErrMissingLists {
		return fmt.Sprintf("下载历史 %q 缺少文件或分组列表", e.Path)
	}
	return fmt.Sprintf("读取下载历史 %q 失败（%v）", e.Path, e.Err)
}

func (e HistoryReadError) Unwrap() error { return e.Err }
