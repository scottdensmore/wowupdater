// Package httpclient provides an HTTP client with timeouts, JSON decoding, and MD5-verified downloads.
package httpclient

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client wraps net/http.Client with defaults tailored for WoW addon APIs.
type Client struct {
	HTTP      *http.Client
	UserAgent string
}

// New creates a Client with sensible timeouts and redirect limits.
func New() *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(_ *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("stopped after 10 redirects")
				}
				return nil
			},
		},
		UserAgent: "wowupdater/2.0",
	}
}

// GetJSON performs an HTTP GET and decodes a JSON response body into dst.
func (c *Client) GetJSON(ctx context.Context, url string, headers map[string]string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d %s for %s", resp.StatusCode, resp.Status, url)
	}

	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode JSON from %s: %w", url, err)
	}
	return nil
}

// Download streams url to destPath and optionally verifies the MD5 hex digest.
func (c *Client) Download(ctx context.Context, url string, headers map[string]string, destPath, expectedMD5 string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build download request: %w", err)
	}
	req.Header.Set("User-Agent", c.UserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d %s downloading %s", resp.StatusCode, resp.Status, url)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create temp file %s: %w", destPath, err)
	}

	hasher := md5.New()
	written, copyErr := io.Copy(io.MultiWriter(out, hasher), resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("download %s: %w", url, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("close %s: %w", destPath, closeErr)
	}
	if written == 0 {
		_ = os.Remove(destPath)
		return fmt.Errorf("empty response downloading %s", url)
	}

	if want := strings.ToLower(strings.TrimSpace(expectedMD5)); want != "" {
		got := hex.EncodeToString(hasher.Sum(nil))
		if got != want {
			_ = os.Remove(destPath)
			return fmt.Errorf("MD5 mismatch for %s: expected %s, got %s", url, want, got)
		}
	}

	return nil
}
