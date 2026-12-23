package share

import (
	"errors"
	"fmt"
)

// Owner-facing share and receive failures have stable identities so the
// desktop can localize them without matching their diagnostic text.
var (
	ErrInvalidReceiveKey        = errors.New("接收码格式无效")
	ErrReceiveKeyUsed           = errors.New("这个接收码已使用")
	ErrReceiveKeysExhausted     = errors.New("接收码已全部用完")
	ErrReceiveDirectoryAbsolute = errors.New("接收目录必须是绝对路径")
	ErrReceiveLifetimeNegative  = errors.New("接收链接有效期不能为负数")
	ErrReceiveMaxBytesPositive  = errors.New("单文件大小上限必须大于零")
	ErrReceiveMaxBytesExceeded  = errors.New("单文件大小上限超过接收目录的可用空间")
	ErrReceiveDirectoryRead     = errors.New("无法读取接收目录")
	ErrReceiveNotDirectory      = errors.New("接收路径不是目录")
	ErrReceiveSpaceRead         = errors.New("无法读取接收目录的磁盘空间")
	ErrReceiveSpaceOverflow     = errors.New("磁盘报告的容量无法换算为字节数")
	ErrReceiveWriteDirectory    = errors.New("无法写入接收目录")

	ErrFolderNotSelected      = errors.New("请选择文件夹")
	ErrFolderExcludeCheck     = errors.New("无法检查 HakoLink 数据目录")
	ErrFolderScan             = errors.New("无法扫描文件夹")
	ErrInvalidFolder          = errors.New("请选择普通文件夹，无法导入符号链接或目录别名")
	ErrFolderOutside          = errors.New("文件不在选中的目录内")
	ErrFolderParentChanged    = errors.New("文件夹已被替换")
	ErrFolderFileChanged      = errors.New("文件已变更，请重新扫描")
	ErrFileVersionChanged     = errors.New("文件版本已变更，请单独添加共享并确认")
	ErrSavedSelectionMismatch = errors.New("文件版本与上次分享的不符")

	ErrReceiveTooLarge = errors.New("upload exceeds the file size limit")
	ErrReceiveInput    = errors.New("invalid upload")
)

// ReceiveKeyError keeps the required key length as data for a translated
// message.
type ReceiveKeyError struct{ Length int }

func (e ReceiveKeyError) Error() string {
	return fmt.Sprintf("接收码必须由 %d 个英文字母或数字组成", e.Length)
}

func (ReceiveKeyError) Unwrap() error { return ErrInvalidReceiveKey }

// ReceiveLimitError retains the available byte count shown in the form.
type ReceiveLimitError struct{ Available uint64 }

func (e ReceiveLimitError) Error() string {
	return fmt.Sprintf("单文件大小上限超过接收目录的可用空间（%d 字节）", e.Available)
}

func (ReceiveLimitError) Unwrap() error { return ErrReceiveMaxBytesExceeded }

// ReceiveDirectoryError preserves an OS/filesystem diagnostic while carrying
// the operation that failed. Kind is one of the receive-directory sentinels.
type ReceiveDirectoryError struct {
	Kind      error
	Directory string
	Detail    error
}

func (e ReceiveDirectoryError) Error() string {
	switch e.Kind {
	case ErrReceiveDirectoryRead:
		return fmt.Sprintf("无法读取接收目录：%v", e.Detail)
	case ErrReceiveNotDirectory:
		return fmt.Sprintf("%q 不是目录", e.Directory)
	case ErrReceiveSpaceRead:
		return fmt.Sprintf("无法读取接收目录 %q 的磁盘空间：%v", e.Directory, e.Detail)
	case ErrReceiveWriteDirectory:
		return fmt.Sprintf("无法写入接收目录：%v", e.Detail)
	default:
		return e.Kind.Error()
	}
}

func (e ReceiveDirectoryError) Unwrap() []error {
	if e.Detail == nil {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Detail}
}

// FolderScanError retains a root/parent path and any filesystem diagnostic.
// Kind is one of ErrFolderExcludeCheck, ErrFolderScan, or
// ErrFolderParentChanged.
type FolderScanError struct {
	Kind   error
	Path   string
	Detail error
}

func (e FolderScanError) Error() string {
	switch e.Kind {
	case ErrFolderExcludeCheck:
		return fmt.Sprintf("无法检查 HakoLink 数据目录（%v）", e.Detail)
	case ErrFolderScan:
		return fmt.Sprintf("无法扫描文件夹（%v）", e.Detail)
	case ErrFolderParentChanged:
		return fmt.Sprintf("文件夹 %q 已被替换", e.Path)
	default:
		return e.Kind.Error()
	}
}

func (e FolderScanError) Unwrap() []error {
	if e.Detail == nil {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Detail}
}

// ReceiveInputError retains an upload-body diagnostic while preserving the
// existing ErrReceiveInput identity.
type ReceiveInputError struct{ Detail error }

func (e ReceiveInputError) Error() string {
	if e.Detail == nil {
		return ErrReceiveInput.Error()
	}
	return fmt.Sprintf("%s: %v", ErrReceiveInput, e.Detail)
}

func (e ReceiveInputError) Unwrap() []error {
	if e.Detail == nil {
		return []error{ErrReceiveInput}
	}
	return []error{ErrReceiveInput, e.Detail}
}

// SavedSelectionError identifies the path whose saved version no longer
// matches the file selected by the owner.
type SavedSelectionError struct{ Path string }

func (e SavedSelectionError) Error() string {
	return fmt.Sprintf("%q 与上次分享的文件版本不符", e.Path)
}

func (SavedSelectionError) Unwrap() error { return ErrSavedSelectionMismatch }
