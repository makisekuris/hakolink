package share

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	receiveKeyAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	receiveKeyLength   = 4
	receiveKeyBase     = len(receiveKeyAlphabet)
	receiveKeyCount    = receiveKeyBase * receiveKeyBase * receiveKeyBase * receiveKeyBase
)

// ValidateReceiveKey accepts an empty key for automatic assignment, or four ASCII letters or digits.
func ValidateReceiveKey(key string) error {
	if key == "" || len(key) == receiveKeyLength && strings.Trim(key, receiveKeyAlphabet) == "" {
		return nil
	}
	return ReceiveKeyError{Length: receiveKeyLength}
}

// newReceivePath runs under the server lock so the caller can reserve its result.
func (in *inbox) newReceivePath(key string) (string, error) {
	if key != "" {
		path := receivePrefix + key
		if _, used := in.byPath[path]; used {
			return "", ErrReceiveKeyUsed
		}
		return path, nil
	}

	if len(in.byPath) == receiveKeyCount {
		return "", ErrReceiveKeysExhausted
	}
	limit := big.NewInt(int64(receiveKeyCount))
	for {
		value, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		path := fmt.Sprintf("%s%0*s", receivePrefix, receiveKeyLength, value.Text(receiveKeyBase))
		if _, used := in.byPath[path]; !used {
			return path, nil
		}
	}
}
