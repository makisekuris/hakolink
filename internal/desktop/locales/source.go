package locales

import (
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func sourceOrNetworkError(err error) string {
	switch e := err.(type) {
	case share.NotRegularError:
		return SourceNotRegular(e.Path)
	case lan.InterfaceError:
		if e.Name == "" {
			return NetworkLookupFailed(e.Err.Error())
		}
		return NetworkDeviceFailed(e.Name, e.Err.Error())
	case share.PortConflictError:
		return NetworkPortFailed(e.Err.Error())
	case share.SourceRefreshError:
		return SourceRefreshFailed(Error(e.Err))
	}
	switch err {
	case share.ErrSourceChangedDuringCheck:
		return SourceChangedDuringCheck()
	case share.ErrVerifyingSource:
		return SourceVerify()
	case share.ErrSourceTimeChanged:
		return SourceTimeChanged()
	case share.ErrVolumeDetached:
		return SourceVolumeDetached()
	case share.ErrVolumeAttached:
		return SourceVolumeAttached()
	case share.ErrStorageOffline:
		return SourceStorageOffline()
	case share.ErrVolumeMissing:
		return SourceVolumeMissing()
	case share.ErrVolumeMismatch:
		return SourceVolumeMismatch()
	case share.ErrSourceNotFound:
		return SourceNotFound()
	}
	return ""
}
