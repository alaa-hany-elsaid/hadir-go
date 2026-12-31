// Package hadirchat is the official Go SDK for the Hadir Chat API v1 (commerce and messaging).
//
// Every call is signed. Every write carries an Idempotency-Key and is retried on network
// errors, 409, 429 and 5xx, signed again each time with the SAME key, so a retry never runs twice.
package hadirchat

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	Version = "0.2.0"
	BaseURL = "https://app.hadir.chat"
)

// Client is safe for concurrent use.
type Client struct {
	key, secret string
	baseURL     string
	maxRetries  int
	http        *http.Client
	sleep       func(time.Duration)
	clock       func() int64
	Commerce    *Commerce
	Messaging   *Messaging
	// Accounting reads invoices, balances and payments from the connected accounting systems; writes work for Odoo and ERPNext only.
	Accounting *Accounting
}

// Option configures a Client.
type Option func(*Client)

func WithBaseURL(u string) Option            { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }
func WithMaxRetries(n int) Option            { return func(c *Client) { c.maxRetries = n } }
func WithHTTPClient(h *http.Client) Option   { return func(c *Client) { c.http = h } }
func WithSleep(f func(time.Duration)) Option { return func(c *Client) { c.sleep = f } }
func WithClock(f func() int64) Option        { return func(c *Client) { c.clock = f } }

// New returns a client for one key and its signing secret; every call is signed.
// An empty secret means an automation key: see NewAutomation.
func New(key, secret string, opts ...Option) *Client {
	c := &Client{key: key, secret: secret, baseURL: BaseURL, maxRetries: 3,
		http: &http.Client{Timeout: 30 * time.Second}, sleep: time.Sleep, clock: func() int64 { return time.Now().Unix() }}
	for _, o := range opts {
		o(c)
	}
	c.Commerce = &Commerce{c: c}
	c.Messaging = &Messaging{c: c}
	c.Accounting = &Accounting{c: c}
	return c
}

// NewAutomation returns a client for an automation key («مفتاح الأتمتة»): bearer only, nothing is signed.
func NewAutomation(key string, opts ...Option) *Client { return New(key, "", opts...) }

// Request makes one call (signed when the client has a secret). path is relative to /api/v1/hadir, e.g. "/commerce/orders/A-1001".
// body may be nil, a map or a struct; idempotencyKey may be empty (one is made for writes).
func (c *Client) Request(ctx context.Context, method, path string, body any, query url.Values, idempotencyKey string) (map[string]any, error) {
	method = strings.ToUpper(method)
	full := "/api/v1/hadir" + path
	if len(query) > 0 {
		full += "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
	}
	raw := ""
	if body != nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(body); err != nil {
			return nil, err
		}
		raw = strings.TrimRight(buf.String(), "\n")
	}
	write := method == "POST" || method == "PUT" || method == "PATCH"
	if write && idempotencyKey == "" {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		idempotencyKey = "sdk-go-" + hex.EncodeToString(b)
	}
	attempts := c.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}
	for attempt := 1; ; attempt++ {
		ts := strconv.FormatInt(c.clock(), 10)
		var reader io.Reader
		if raw != "" {
			reader = strings.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+full, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "hadir-go/"+Version)
		// An automation key is bearer only; every other key signs each attempt.
		if c.secret != "" {
			req.Header.Set("X-Hadir-Timestamp", ts)
			req.Header.Set("X-Hadir-Signature", SignRequest(c.secret, ts, method, full, raw))
		}
		if idempotencyKey != "" {
			req.Header.Set("Idempotency-Key", idempotencyKey)
		}
		res, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil || attempt >= attempts {
				return nil, &Error{Code: "network", Status: 0, Message: "Could not reach the Hadir API: " + err.Error()}
			}
			c.sleep(backoff(attempt, 0))
			continue
		}
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode < 400 {
			out := map[string]any{}
			if len(data) > 0 {
				if err := json.Unmarshal(data, &out); err != nil {
					return nil, err
				}
			}
			return out, nil
		}
		retryAfter, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		if attempt < attempts && (res.StatusCode == 409 || res.StatusCode == 429 || res.StatusCode >= 500) {
			c.sleep(backoff(attempt, retryAfter))
			continue
		}
		var env struct {
			Error struct {
				Code      string         `json:"code"`
				Message   string         `json:"message"`
				MessageAr string         `json:"message_ar"`
				MessageEn string         `json:"message_en"`
				Details   map[string]any `json:"details"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &env)
		e := &Error{Code: env.Error.Code, Status: res.StatusCode, Message: env.Error.Message, MessageAr: env.Error.MessageAr,
			MessageEn: env.Error.MessageEn, Details: env.Error.Details, RetryAfter: retryAfter}
		if e.Code == "" {
			e.Code = "http_" + strconv.Itoa(res.StatusCode)
		}
		if e.Message == "" {
			e.Message = e.MessageEn
		}
		return nil, e
	}
}

// Decode turns part of an answer (e.g. answer["order"]) into a typed model such as *Order.
func Decode(v any, out any) error {
	if v == nil {
		return errors.New("hadir: nothing to decode")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func backoff(attempt, retryAfter int) time.Duration {
	if retryAfter > 0 {
		return time.Duration(math.Min(float64(retryAfter), 60)) * time.Second
	}
	return time.Duration(math.Min(math.Pow(2, float64(attempt-1)), 30)) * time.Second
}
