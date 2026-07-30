package utils

import (
	"regexp"
	"strings"
)

func IsPhoneInvalid(phone string) bool {
	return mismatch(phone, phonePattern)
}

func IsEmailInvalid(email string) bool {
	return mismatch(email, emailPattern)
}

func IsPasswordInvalid(password string) bool {
	return mismatch(password, passwordPattern)
}

func IsCodeInvalid(code string) bool {
	return mismatch(code, verifyCodePattern)
}

func mismatch(value string, pattern *regexp.Regexp) bool {
	return strings.TrimSpace(value) == "" || !pattern.MatchString(value)
}
