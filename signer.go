package hadirchat

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SignRequest returns sha256=hex(HMAC-SHA256(secret, "{timestamp}.{METHOD}.{path?query}.{raw body}")).
func SignRequest(secret, timestamp, method, pathWithQuery, body string) string {
	return "sha256=" + hmacHex(secret, timestamp+"."+strings.ToUpper(method)+"."+pathWithQuery+"."+body)
}

// SignWebhook returns sha256=hex(HMAC-SHA256(secret, "{timestamp}.{raw body}")).
func SignWebhook(secret, timestamp, body string) string {
	return "sha256=" + hmacHex(secret, timestamp+"."+body)
}

func hmacHex(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
