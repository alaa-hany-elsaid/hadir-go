package hadirchat

import (
	"crypto/subtle"
	"encoding/json"
	"strconv"
	"time"
)

// WebhookTolerance is how far a webhook timestamp may be from now.
const WebhookTolerance = 300 * time.Second

// VerifyWebhook checks a callback or event from Hadir. Use the raw body exactly as received.
func VerifyWebhook(rawBody []byte, timestamp, signature, secret string) bool {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || signature == "" {
		return false
	}
	if d := time.Since(time.Unix(ts, 0)); d > WebhookTolerance || d < -WebhookTolerance {
		return false
	}
	expected := SignWebhook(secret, timestamp, string(rawBody))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(signature)) == 1
}

// ConstructEvent verifies, then parses. Drop repeats by the X-Hadir-Delivery header.
func ConstructEvent(rawBody []byte, timestamp, signature, secret string) (map[string]any, error) {
	if !VerifyWebhook(rawBody, timestamp, signature, secret) {
		return nil, &Error{Code: "signature_invalid", Status: 401, Message: "The webhook signature does not match."}
	}
	var event map[string]any
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return nil, &Error{Code: "invalid_json", Status: 400, Message: "The webhook body is not valid JSON."}
	}
	return event, nil
}
