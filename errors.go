package hadirchat

import "fmt"

// Error is a refusal from the Hadir API (or a network failure after the retries).
// Branch on Code (e.g. "validation_failed", "outside_window"), never on the message.
type Error struct {
	Code       string
	Status     int
	Message    string
	MessageAr  string
	MessageEn  string
	Details    map[string]any
	RetryAfter int
}

func (e *Error) Error() string { return fmt.Sprintf("hadir: %d %s: %s", e.Status, e.Code, e.Message) }
