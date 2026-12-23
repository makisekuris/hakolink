package locales

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func setErrorLocale(t *testing.T, tag string) {
	t.Helper()
	previous := i18n.Locale()
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return previous }) })
}

func TestErrorLocalizesTypedDomainErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want map[string]string
	}{
		{
			name: "group name",
			err:  history.GroupNameExistsError{Name: "Archive"},
			want: map[string]string{
				"en":      `A group named “Archive” already exists.`,
				"zh-Hans": `分组名称 "Archive" 已存在`,
				"ja":      "「Archive」というグループはすでに存在します。",
			},
		},
		{
			name: "stale member",
			err:  history.ErrGroupMemberChanged,
			want: map[string]string{
				"en":      "The group membership or file version changed. Choose the file again.",
				"zh-Hans": "分组归属或文件版本已变更，请重新选择",
				"ja":      "グループの所属またはファイルのバージョンが変わりました。もう一度選択してください。",
			},
		},
		{
			name: "receive key",
			err:  share.ReceiveKeyError{Length: 4},
			want: map[string]string{
				"en":      "The receive code must contain exactly 4 ASCII letters or digits.",
				"zh-Hans": "接收码必须由 4 个英文字母或数字组成",
				"ja":      "受信コードは ASCII の英字または数字 4 文字で指定してください。",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, tag := range []string{"en", "zh-Hans", "ja"} {
				setErrorLocale(t, tag)
				if got := Error(test.err); got != test.want[tag] {
					t.Errorf("%s: Error() = %q, want %q", tag, got, test.want[tag])
				}
			}
		})
	}
}

func TestErrorPreservesDiagnosticsAndUnknownText(t *testing.T) {
	setErrorLocale(t, "en")
	detail := errors.New("permission denied")
	got := Error(share.ReceiveDirectoryError{
		Kind:   share.ErrReceiveDirectoryRead,
		Detail: detail,
	})
	if !strings.Contains(got, detail.Error()) {
		t.Fatalf("localized directory error = %q, want diagnostic %q", got, detail)
	}

	raw := errors.New("unclassified diagnostic")
	wrapped := fmt.Errorf("operation context: %w", raw)
	if got := Error(wrapped); got != wrapped.Error() {
		t.Fatalf("unknown error = %q, want original %q", got, wrapped)
	}
}

func TestErrorUsesTypedCauseThroughWrapping(t *testing.T) {
	setErrorLocale(t, "zh-Hans")
	err := fmt.Errorf("selection failed: %w", history.SelectionChangedError{Path: "report.txt"})
	if got, want := Error(err), `文件 "report.txt" 已发生变化，请重新选择`; got != want {
		t.Fatalf("wrapped selection error = %q, want %q", got, want)
	}
}

func TestJoinedErrorsKeepEveryDiagnostic(t *testing.T) {
	setErrorLocale(t, "en")
	err := errors.Join(share.ErrVolumeDetached, errors.New("disk timeout"), share.ErrReceiveTooLarge)
	want := "The drive was disconnected.\ndisk timeout\nThe upload exceeds the file size limit."
	if got := Error(err); got != want {
		t.Errorf("joined errors = %q, want %q", got, want)
	}
}

func TestStoredUploadErrorUsesCurrentLanguage(t *testing.T) {
	file := share.ReceivedFile{Status: share.ReceiveFailed, Err: share.ReceiveInputError{Detail: errors.New("unexpected EOF")}}
	for _, tag := range []string{"en", "ja", "zh-Hans"} {
		setErrorLocale(t, tag)
		if got, want := Error(file.Err), In(tag).ErrorReceiveInputDetail("unexpected EOF"); got != want {
			t.Errorf("upload error for %s = %q, want %q", tag, got, want)
		}
	}
}
