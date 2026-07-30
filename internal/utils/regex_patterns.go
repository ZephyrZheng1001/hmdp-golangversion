package utils

import "regexp"

const (
	PhoneRegex      = `^1([38][0-9]|4[579]|5[0-3,5-9]|6[6]|7[0135678]|9[89])\d{8}$`
	EmailRegex      = `^[a-zA-Z0-9_-]+@[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`
	PasswordRegex   = `^\w{4,32}$`
	VerifyCodeRegex = `^[a-zA-Z\d]{6}$`
)

var (
	phonePattern      = regexp.MustCompile(PhoneRegex)
	emailPattern      = regexp.MustCompile(EmailRegex)
	passwordPattern   = regexp.MustCompile(PasswordRegex)
	verifyCodePattern = regexp.MustCompile(VerifyCodeRegex)
)
