package locales

import (
	"errors"
	"strconv"
	"strings"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Error formats a domain failure at display time and keeps unknown diagnostics.
func Error(err error) string {
	if err == nil {
		return ""
	}
	if message := translatedError(err); message != "" {
		return message
	}
	return err.Error()
}

func translatedError(err error) string {
	if message := sourceOrNetworkError(err); message != "" {
		return message
	}
	if message := historyError(err); message != "" {
		return message
	}
	if message := shareError(err); message != "" {
		return message
	}
	// Keep all causes when several operations fail together.
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var messages []string
		for _, cause := range joined.Unwrap() {
			messages = append(messages, Error(cause))
		}
		return strings.Join(messages, "\n")
	}
	if cause := errors.Unwrap(err); cause != nil {
		return translatedError(cause)
	}
	return ""
}

func historyError(err error) string {
	switch e := err.(type) {
	case history.HistoryReadError:
		if e.Err == history.ErrMissingLists {
			return ErrorHistoryMissingLists(e.Path)
		}
		return ErrorHistoryRead(e.Path, Error(e.Err))
	case history.GroupNameExistsError:
		return ErrorGroupNameExists(e.Name)
	case history.GroupNotFoundError:
		return ErrorGroupNotFound(e.ID)
	case history.SelectionDuplicateError:
		return ErrorSelectionDuplicate(e.Path)
	case history.SelectionChangedError:
		return ErrorSelectionChanged(e.Path)
	case history.ImportFileError:
		switch e.Kind {
		case history.ErrImportLinkDisabled:
			return ErrorImportLinkDisabled(e.Path)
		case history.ErrFileAlreadyShared:
			return ErrorFileAlreadyShared(e.Path)
		case history.ErrDuplicateImport:
			return ErrorDuplicateImport(e.Path)
		}
	case history.LinkConflictError:
		return ErrorLinkAlreadyUsed(e.LinkID, e.Path)
	case history.PathError:
		switch e.Kind {
		case history.ErrShareVersionMissing:
			return ErrorShareVersionMissing(e.Path)
		case history.ErrPathOccupied:
			return ErrorPathOccupied(e.Path)
		case history.ErrDownloadFinishing:
			return ErrorDownloadFinishing(e.Path)
		case history.ErrDownloadClosed:
			return ErrorDownloadClosed(e.Path)
		case history.ErrDownloadsExhausted:
			return ErrorDownloadsExhausted(e.Path)
		}
	}

	switch err {
	case history.ErrInvalidShareLifetime:
		return ShareLifetimeOutOfRange()
	case history.ErrGroupMemberChanged:
		return ErrorGroupMemberChanged()
	case history.ErrEmptyGroupName:
		return ErrorEmptyGroupName()
	case history.ErrGroupNameNUL:
		return ErrorGroupNameNul()
	case history.ErrNoFilesSelected:
		return ErrorNoFilesSelected()
	case history.ErrSelectionPath:
		return ErrorSelectionPath()
	case history.ErrGroupChanged:
		return ErrorGroupChanged()
	case history.ErrImportEmpty:
		return ErrorImportEmpty()
	}
	return ""
}

func shareError(err error) string {
	switch e := err.(type) {
	case share.ReceiveKeyError:
		return ErrorInvalidReceiveKey(strconv.Itoa(e.Length))
	case share.ReceiveLimitError:
		return ErrorReceiveMaxBytesExceeded(strconv.FormatUint(e.Available, 10))
	case share.ReceiveDirectoryError:
		detail := Error(e.Detail)
		switch e.Kind {
		case share.ErrReceiveDirectoryRead:
			return ErrorReceiveDirectoryRead(detail)
		case share.ErrReceiveNotDirectory:
			return ErrorReceiveNotDirectory(e.Directory)
		case share.ErrReceiveSpaceRead:
			return ErrorReceiveSpaceRead(e.Directory, detail)
		case share.ErrReceiveWriteDirectory:
			return ErrorReceiveWriteDirectory(detail)
		}
	case share.FolderScanError:
		detail := Error(e.Detail)
		switch e.Kind {
		case share.ErrFolderExcludeCheck:
			return ErrorFolderExcludeCheck(detail)
		case share.ErrFolderScan:
			return ErrorFolderScan(detail)
		case share.ErrFolderParentChanged:
			return ErrorFolderParentChanged(e.Path)
		}
	case share.ReceiveInputError:
		if e.Detail != nil {
			return ErrorReceiveInputDetail(Error(e.Detail))
		}
		return ErrorReceiveInput()
	case share.SavedSelectionError:
		return ErrorSavedSelectionMismatch(e.Path)
	}

	switch err {
	case share.ErrReceiveKeyUsed:
		return ErrorReceiveKeyUsed()
	case share.ErrReceiveKeysExhausted:
		return ErrorReceiveKeysExhausted()
	case share.ErrReceiveDirectoryAbsolute:
		return ErrorReceiveDirectoryAbsolute()
	case share.ErrReceiveLifetimeNegative:
		return ErrorReceiveLifetimeNegative()
	case share.ErrReceiveMaxBytesPositive:
		return ErrorReceiveMaxBytesPositive()
	case share.ErrReceiveSpaceOverflow:
		return ErrorReceiveSpaceOverflow()
	case share.ErrFolderExcluded:
		return ErrorFolderExcluded()
	case share.ErrFolderNotSelected:
		return ErrorFolderNotSelected()
	case share.ErrInvalidFolder:
		return ErrorInvalidFolder()
	case share.ErrFolderOutside:
		return ErrorFolderOutside()
	case share.ErrFolderFileChanged:
		return ErrorFolderFileChanged()
	case share.ErrFileVersionChanged:
		return ErrorFileVersionChanged()
	case share.ErrReceiveTooLarge:
		return ErrorReceiveTooLarge()
	case share.ErrReceiveInput:
		return ErrorReceiveInput()
	}
	return ""
}
