// Package arr is the HTTP client shared by all *arr services. They all use
// a JSON API authenticated with the X-Api-Key header.
package arr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxResponseBytes limits the size of a response body. Large libraries
// return big lists, so the limit is generous.
const MaxResponseBytes = 64 << 20

// Client calls one *arr service.
type Client struct {
	base      string // base URL including the API path, without trailing slash
	apiKey    string
	userAgent string
	http      *http.Client
}

// NewClient creates a client. baseURL is the service URL (it may include a
// URL base such as /radarr) and apiPath the API prefix, e.g. /api/v3.
func NewClient(baseURL, apiPath, apiKey, userAgent string, timeout time.Duration) *Client {
	return &Client{
		base:      strings.TrimRight(baseURL, "/") + apiPath,
		apiKey:    apiKey,
		userAgent: userAgent,
		http:      &http.Client{Timeout: timeout},
	}
}

// Error is a failed call to a service.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return e.Message
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
}

// IsNotFound tells whether err is a 404 from the service.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// Get calls GET path and decodes the JSON response into out.
func (c *Client) Get(ctx context.Context, path string, query url.Values, out any) error {
	return c.Do(ctx, http.MethodGet, path, query, nil, out)
}

// Post calls POST path with a JSON body.
func (c *Client) Post(ctx context.Context, path string, query url.Values, body, out any) error {
	return c.Do(ctx, http.MethodPost, path, query, body, out)
}

// Put calls PUT path with a JSON body.
func (c *Client) Put(ctx context.Context, path string, query url.Values, body, out any) error {
	return c.Do(ctx, http.MethodPut, path, query, body, out)
}

// Delete calls DELETE path.
func (c *Client) Delete(ctx context.Context, path string, query url.Values) error {
	return c.Do(ctx, http.MethodDelete, path, query, nil, nil)
}

// Do performs a request. body and out are JSON encoded and decoded; either
// may be nil.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, u, reqBody)
	if err != nil {
		return c.redact(err)
	}
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &Error{Message: c.redact(ConnError(err)).Error()}
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return &Error{Status: resp.StatusCode, Message: "reading response: " + c.redact(err).Error()}
	}
	if len(data) > MaxResponseBytes {
		return &Error{Status: resp.StatusCode, Message: "response too large"}
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &Error{Status: resp.StatusCode, Message: c.redact(errors.New(errorMessage(resp.StatusCode, data))).Error()}
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding response from %s %s: %w", method, path, err)
	}
	return nil
}

// ConnError turns a transport error into a short message for the agent.
func ConnError(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if uerr.Timeout() {
			return errors.New("request timed out: the service is slow or unreachable")
		}
		return fmt.Errorf("cannot reach the service: %w", uerr.Err)
	}
	return err
}

// errorMessage extracts a short message from an *arr error response. They
// return {"message": "..."} or a list of validation failures.
func errorMessage(status int, data []byte) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "unauthorized: check the API key"
	}

	var single struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(data, &single) == nil {
		if single.Message != "" {
			return truncate(single.Message)
		}
		if single.Error != "" {
			return truncate(single.Error)
		}
	}

	var validation []struct {
		PropertyName string `json:"propertyName"`
		ErrorMessage string `json:"errorMessage"`
	}
	if json.Unmarshal(data, &validation) == nil && len(validation) > 0 {
		msgs := make([]string, 0, len(validation))
		for _, v := range validation {
			msg := v.ErrorMessage
			if v.PropertyName != "" {
				msg = v.PropertyName + ": " + msg
			}
			msgs = append(msgs, msg)
		}
		return truncate(strings.Join(msgs, "; "))
	}

	if text := strings.TrimSpace(string(data)); text != "" && !strings.HasPrefix(text, "<") {
		return truncate(text)
	}
	return http.StatusText(status)
}

func truncate(s string) string {
	const max = 300
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}

func (c *Client) redact(err error) error {
	// Very short keys would match ordinary words; real keys are 32 characters.
	if err == nil || len(c.apiKey) < 8 || !strings.Contains(err.Error(), c.apiKey) {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), c.apiKey, "<redacted>"))
}
