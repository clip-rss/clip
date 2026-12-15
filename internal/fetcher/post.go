package fetcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPError reports a non-2xx response from Post. Callers map the status code
// to a user-facing message; the response body is deliberately not carried so a
// server error page containing credentials or content never reaches a toast.
type HTTPError struct {
	Code   int
	Status string
}

func (e *HTTPError) Error() string { return "fetcher: http status " + e.Status }

// IsHTTPStatus reports whether err is an HTTPError with the given code.
func IsHTTPStatus(err error, code int) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && httpErr.Code == code
}

// Post sends a JSON request body and returns the response body and status.
//
// It differs from Fetch/Get in three ways that AI summary requests need:
//   - a single request may override the whole-request timeout (LLM calls often
//     take far longer than the client's 20s default);
//   - loopback hosts (a local Ollama/LM Studio server) bypass the configured
//     proxy, which applyProxy otherwise routes indiscriminately;
//   - network errors and 5xx are retried once; 4xx is returned without retry.
//
// Transport, proxy and cookie jar are still shared with feed fetching.
func (c *Client) Post(ctx context.Context, rawURL string, body []byte, headers map[string]string, timeout time.Duration) ([]byte, int, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	requestClient := c.postClient(timeout)
	var lastErr error
	lastStatus := 0
	for attempt := 0; attempt <= c.maxRetry; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, retryBackoff(attempt)); err != nil {
				return nil, 0, err
			}
		}
		respBody, status, retryable, err := c.post(ctx, requestClient, rawURL, body, headers)
		if err == nil {
			return respBody, status, nil
		}
		lastErr, lastStatus = err, status
		if !retryable {
			return respBody, status, err
		}
	}
	return nil, lastStatus, fmt.Errorf("fetcher: post %q failed after retries: %w", rawURL, lastErr)
}

func (c *Client) post(ctx context.Context, client *http.Client, rawURL string, body []byte, headers map[string]string) (respBody []byte, status int, retryable bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, 0, false, fmt.Errorf("fetcher: build post request: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, true, fmt.Errorf("fetcher: post request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err = io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, true, fmt.Errorf("fetcher: read post body: %w", err)
	}
	if resp.StatusCode >= 500 {
		return respBody, resp.StatusCode, true, &HTTPError{Code: resp.StatusCode, Status: resp.Status}
	}
	if resp.StatusCode >= 400 {
		return respBody, resp.StatusCode, false, &HTTPError{Code: resp.StatusCode, Status: resp.Status}
	}
	return respBody, resp.StatusCode, false, nil
}

// postClient copies the shared client with a request-specific timeout and a
// loopback bypass on the proxy. Copying keeps the shared Transport, proxy and
// cookie jar while leaving the feed client's 20s deadline untouched.
func (c *Client) postClient(timeout time.Duration) *http.Client {
	copyClient := *c.http
	copyClient.Timeout = timeout
	if transport, ok := c.http.Transport.(*http.Transport); ok {
		clone := transport.Clone()
		proxy := clone.Proxy
		clone.Proxy = func(req *http.Request) (*url.URL, error) {
			if isLoopbackHost(req.URL.Hostname()) {
				return nil, nil
			}
			if proxy != nil {
				return proxy(req)
			}
			return nil, nil
		}
		copyClient.Transport = clone
	}
	return &copyClient
}

// isLoopbackHost reports whether host names this machine. Local model servers
// must never be pushed through a remote HTTP proxy.
func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
