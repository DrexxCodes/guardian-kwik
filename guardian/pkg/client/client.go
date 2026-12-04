// Package client is the HTTP transport implementation of protocol.Client.
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

// Options configure an HTTPClient.
type Options struct {
	// Token is the session token sent as a Bearer credential. Never logged.
	Token string
	// InsecureSkipTLSVerify disables certificate verification (tls.verify: false).
	InsecureSkipTLSVerify bool
	// HTTP overrides the underlying client (tests).
	HTTP      *http.Client
	UserAgent string
}

// HTTPClient talks to a Guardian server over HTTP(S).
type HTTPClient struct {
	base  string
	token string
	http  *http.Client
	ua    string
}

var _ protocol.Client = (*HTTPClient)(nil)

// New creates a client for baseURL such as http://guardian.local:8787.
func New(baseURL string, opt Options) *HTTPClient {
	hc := opt.HTTP
	if hc == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		if opt.InsecureSkipTLSVerify {
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit user opt-out
		}
		// No overall timeout: uploads and downloads are streamed and can be long.
		hc = &http.Client{Transport: tr}
	}
	ua := opt.UserAgent
	if ua == "" {
		ua = "gdrn"
	}
	return &HTTPClient{base: strings.TrimRight(baseURL, "/"), token: opt.Token, http: hc, ua: ua}
}

func (c *HTTPClient) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, gerr.Wrap(gerr.ErrInvalidInput, "bad server address: %v", err)
	}
	req.Header.Set("User-Agent", c.ua)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return req, nil
}

func (c *HTTPClient) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, gerr.Wrap(gerr.ErrServerUnreachable, "%s: %v", c.base, trimURLError(err))
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		return nil, decodeError(resp)
	}
	return resp, nil
}

func trimURLError(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}

func decodeError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var body models.ErrorBody
	if json.Unmarshal(data, &body) == nil && body.Error.Code != "" {
		return gerr.FromCode(body.Error.Code, body.Error.Message)
	}
	return fmt.Errorf("guardian server returned %s", resp.Status)
}

// doJSON sends in (if non-nil) as JSON and decodes the response into out.
func (c *HTTPClient) doJSON(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func esc(s string) string { return url.PathEscape(s) }
