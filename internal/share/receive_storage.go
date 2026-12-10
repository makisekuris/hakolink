package share

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

const receiveMaxNameBytes = 255

var (
	errReceiveTooLarge = errors.New("upload exceeds the file size limit")
	errReceiveInput    = errors.New("invalid upload")
)

func validReceiveName(name string) bool {
	return len(name) <= receiveMaxNameBytes && utf8.ValidString(name) && filepath.IsLocal(name) &&
		!strings.HasPrefix(name, ".") && !strings.HasSuffix(name, ".") && strings.TrimSpace(name) == name &&
		!strings.ContainsAny(name, "/\\:") && !strings.ContainsFunc(name, unicode.IsControl)
}

// saveReceived returns the path relative to directory. An expected length of
// -1 means the sender did not declare a size. Progress counts staged file bytes.
func saveReceived(ctx context.Context, directory, name string, source io.Reader, expected, maxBytes int64, progress func(int64) error) (string, error) {
	if !validReceiveName(name) || expected < -1 {
		return "", errReceiveInput
	}
	if expected > maxBytes {
		return "", errReceiveTooLarge
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	tempName := ".upload-" + rand.Text()
	file, err := root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := root.Remove(tempName); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("移除上传临时文件 %q 失败（%v）", tempName, err)
		}
	}()

	err = copyReceived(ctx, file, source, expected, maxBytes, progress)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); closeErr != nil {
		err = errors.Join(err, closeErr)
	}
	if err != nil {
		return "", err
	}

	// Link publishes the complete file only if this name is still free.
	candidate := name
	for number := 1; ; number++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := root.Link(tempName, candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrExist) {
			return publishWithoutHardLink(ctx, root, tempName, name, err)
		}
		candidate, err = numberedReceiveName(name, number)
		if err != nil {
			return "", err
		}
	}
}

// FAT volumes can report EPERM or an unsupported-operation error for Link.
// An exclusively created directory gives this upload its own destination.
func publishWithoutHardLink(ctx context.Context, root *os.Root, staged, name string, linkErr error) (string, error) {
	if !errors.Is(linkErr, errors.ErrUnsupported) && !errors.Is(linkErr, syscall.EPERM) {
		return "", linkErr
	}
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		dir := "upload-" + rand.Text()
		err := root.Mkdir(dir, 0700)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", errors.Join(linkErr, err)
		}
		path := filepath.Join(dir, name)
		if err = ctx.Err(); err == nil {
			err = root.Rename(staged, path)
		}
		if err != nil {
			return "", errors.Join(err, root.Remove(dir))
		}
		return filepath.ToSlash(path), nil
	}
}

func copyReceived(ctx context.Context, dst io.Writer, src io.Reader, expected, maxBytes int64, progress func(int64) error) error {
	var written int64
	buf := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if int64(n) > maxBytes-written {
				return errReceiveTooLarge
			}
			size := written + int64(n)
			if expected >= 0 && size > expected {
				return fmt.Errorf("%w: body exceeds declared length", errReceiveInput)
			}
			count, writeErr := dst.Write(buf[:n])
			if count > 0 && progress != nil {
				if err := progress(int64(count)); err != nil {
					return errors.Join(err, writeErr)
				}
			}
			if writeErr != nil {
				return writeErr
			}
			if count != n {
				return io.ErrShortWrite
			}
			written = size
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("%w: %w", errReceiveInput, readErr)
		}
	}
	if expected >= 0 && written != expected {
		return fmt.Errorf("%w: %w", errReceiveInput, io.ErrUnexpectedEOF)
	}
	return ctx.Err()
}

func numberedReceiveName(name string, number int) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	digits := strconv.Itoa(number)
	suffix := " (" + digits + ")"
	room := receiveMaxNameBytes - len(ext) - len(suffix)
	if len(stem) > room {
		for room > 0 && !utf8.RuneStart(stem[room]) {
			room--
		}
		if room <= 0 {
			// A long extension can leave space for only the copy number.
			if len(digits)+len(ext) > receiveMaxNameBytes {
				return "", fmt.Errorf("%w: extension leaves no room for a copy number", errReceiveInput)
			}
			return digits + ext, nil
		}
		stem = stem[:room]
	}
	return stem + suffix + ext, nil
}
