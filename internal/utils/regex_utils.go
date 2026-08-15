package utils

import (
	"regexp"
	"strings"
)

const phoneRegex = `^1([38][0-9]|4[579]|5[0-3,5-9]|6[6]|7[0135678]|9[89])\d{8}$`

var phonePattern = regexp.MustCompile(phoneRegex)

// IsPhoneInvalid 校验手机号是否合法，为空或格式错误返回 true。
func IsPhoneInvalid(phone string) bool {
	return mismatch(phone, phonePattern)
}

func mismatch(value string, pattern *regexp.Regexp) bool {
	return strings.TrimSpace(value) == "" || !pattern.MatchString(value)
}
