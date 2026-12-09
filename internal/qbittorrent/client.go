package qbittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
)

// client calls the qBittorrent WebUI API. It authenticates with an API key
// (qBittorrent 5.2 and later), or logs in with a username and password and
// keeps the session cookie. Without credentials it relies on qBittorrent
// skipping authentication for whitelisted clients.
type client struct {
	base      string // URL including /api/v2, without trailing slash
	origin    string // scheme://host, sent as Referer for the login CSRF check
	apiKey    string
	username  string
	password  string
	userAgent string
	http      *http.Client

	mu       sync.Mutex
	loggedIn bool
}

func newClient(baseURL, apiKey, username, password, userAgent string, timeout time.Duration) *client {
	jar, _ := cookiejar.New(nil) // never fails without options
	origin := baseURL
	if u, err := url.Parse(baseURL); err == nil {
		origin = u.Scheme + "://" + u.Host
	}
	return &client{
		base:      strings.TrimRight(baseURL, "/") + "/api/v2",
		origin:    origin,
		apiKey:    apiKey,
		username:  username,
		password:  password,
		userAgent: userAgent,
		http:      &http.Client{Timeout: timeout, Jar: jar},
	}
}

// get calls GET path. out is a *string for text responses, or decoded as
// JSON.
func (c *client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.call(ctx, http.MethodGet, path, query, out)
}

// post calls POST path with a form body.
func (c *client) post(ctx context.Context, path string, form url.Values, out any) error {
	return c.call(ctx, http.MethodPost, path, form, out)
}

func (c *client) call(ctx context.Context, method, path string, params url.Values, out any) error {
	if err := c.login(ctx, false); err != nil {
		return err
	}
	status, data, err := c.send(ctx, method, path, params)
	if status == http.StatusForbidden && c.username != "" {
		// The session expired or qBittorrent restarted: log in again once.
		if err := c.login(ctx, true); err != nil {
			return err
		}
		status, data, err = c.send(ctx, method, path, params)
	}
	if err != nil {
		return err
	}
	if status < 200 || status > 299 {
		return &arr.Error{Status: status, Message: c.redact(c.errorMessage(status, data))}
	}
	switch o := out.(type) {
	case nil:
		return nil
	case *string:
		*o = strings.TrimSpace(string(data))
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding response from %s %s: %w", method, path, err)
	}
	return nil
}

func (c *client) send(ctx context.Context, method, path string, params url.Values) (int, []byte, error) {
	u := c.base + path
	var body io.Reader
	if method == http.MethodGet {
		if len(params) > 0 {
			u += "?" + params.Encode()
		}
	} else {
		body = strings.NewReader(params.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return 0, nil, errors.New(c.redact(err.Error()))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	req.Header.Set("Referer", c.origin)
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, &arr.Error{Message: c.redact(arr.ConnError(err).Error())}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, arr.MaxResponseBytes+1))
	if err != nil {
		return resp.StatusCode, nil, &arr.Error{Status: resp.StatusCode, Message: "reading response: " + c.redact(err.Error())}
	}
	if len(data) > arr.MaxResponseBytes {
		return resp.StatusCode, nil, &arr.Error{Status: resp.StatusCode, Message: "response too large"}
	}
	return resp.StatusCode, data, nil
}

// login opens a session when a username is configured. It does nothing if
// a session is open, unless force is set.
func (c *client) login(ctx context.Context, force bool) error {
	if c.username == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loggedIn && !force {
		return nil
	}
	c.loggedIn = false
	form := url.Values{"username": {c.username}, "password": {c.password}}
	status, data, err := c.send(ctx, http.MethodPost, "/auth/login", form)
	if err != nil {
		return err
	}
	// qBittorrent 5 answers 204 on success and 401 on bad credentials.
	// Older versions answer 200 with "Ok." or "Fails.".
	text := strings.TrimSpace(string(data))
	switch {
	case status == http.StatusForbidden:
		return &arr.Error{Status: status, Message: "qBittorrent banned this IP after too many failed logins: check the username and password, then wait or restart qBittorrent"}
	case status == http.StatusUnauthorized || text == "Fails.":
		return &arr.Error{Status: http.StatusUnauthorized, Message: "login failed: check the username and password. If they are right, the port in the URL must match qBittorrent's WebUI port, or Host header validation must be off"}
	case status < 200 || status > 299:
		return &arr.Error{Status: status, Message: "login failed: " + c.redact(c.errorMessage(status, data))}
	}
	c.loggedIn = true
	return nil
}

func (c *client) errorMessage(status int, data []byte) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		switch {
		case c.apiKey != "":
			return "unauthorized: check the API key"
		case c.username != "":
			return "unauthorized: check the username and password"
		default:
			return "unauthorized: set api_key (qBittorrent 5.2+) or username and password, or whitelist arr4agents in qBittorrent"
		}
	}
	text := strings.TrimSpace(string(data))
	if text == "" || bytes.HasPrefix(data, []byte("<")) {
		return http.StatusText(status)
	}
	return arr.Truncate(text, 300)
}

// redact removes the credentials from a message.
func (c *client) redact(msg string) string {
	for _, secret := range []string{c.apiKey, c.password} {
		if len(secret) >= 4 {
			msg = strings.ReplaceAll(msg, secret, "<redacted>")
		}
	}
	return msg
}
