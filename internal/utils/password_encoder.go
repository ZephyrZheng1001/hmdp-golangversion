package utils

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

const (
	passwordSaltLength = 20
	saltAlphabet       = "abcdefghijklmnopqrstuvwxyz0123456789"
)

var ErrInvalidEncodedPassword = errors.New("invalid encoded password format")

// EncodePassword preserves the original project's salt@md5(password+salt)
// format so passwords written by the Java service remain compatible.
func EncodePassword(password string) (string, error) {
	salt, err := randomSalt(rand.Reader, passwordSaltLength)
	if err != nil {
		return "", err
	}
	return encodePassword(password, salt), nil
}

func MatchesPassword(encodedPassword, rawPassword string) (bool, error) {
	separator := strings.IndexByte(encodedPassword, '@')
	if separator < 0 {
		return false, ErrInvalidEncodedPassword
	}

	salt := encodedPassword[:separator]
	expected := encodePassword(rawPassword, salt)
	return subtle.ConstantTimeCompare([]byte(encodedPassword), []byte(expected)) == 1, nil
}

func encodePassword(password, salt string) string {
	digest := md5.Sum([]byte(password + salt))
	return salt + "@" + hex.EncodeToString(digest[:])
}

func randomSalt(reader io.Reader, length int) (string, error) {
	result := make([]byte, length)
	random := make([]byte, length*2)
	written := 0
	for written < length {
		if _, err := io.ReadFull(reader, random); err != nil {
			return "", err
		}
		for _, value := range random {
			// Reject the biased tail because 256 is not divisible by 36.
			if value >= 252 {
				continue
			}
			result[written] = saltAlphabet[int(value)%len(saltAlphabet)]
			written++
			if written == length {
				break
			}
		}
	}
	return string(result), nil
}
