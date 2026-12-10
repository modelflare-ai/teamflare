package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// BlockPrivateNetworks refuses connections to loopback, private and
// link-local addresses. A hosted console sets it so one company's webhook
// or metadata URL cannot reach the host's own network; a self-hosted console
// leaves it off because its endpoints are often internal.
var BlockPrivateNetworks bool

// UserAgent is sent with every request.
var UserAgent = "Teamflare"

var httpClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 10 * time.Second,
			Control: func(_, address string, _ syscall.RawConn) error {
				if !BlockPrivateNetworks {
					return nil
				}
				host, _, err := net.SplitHostPort(address)
				if err != nil {
					return err
				}
				ip := net.ParseIP(host)
				if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
					ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
					return fmt.Errorf("connections to %s are not allowed", host)
				}
				return nil
			},
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConnsPerHost:   4,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

// HTTPClient is the client outbound calls use. A hosted console's refuses
// private networks (see BlockPrivateNetworks).
func HTTPClient() *http.Client { return httpClient }

// RemoteError is an error answer from a provider.
type RemoteError struct {
	Status int
	Body   string
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Body)
}

// request is one call to a provider's API.
type request struct {
	method string
	url    string
	header http.Header
	json   any
	form   url.Values
}

// do sends the request and decodes a JSON answer into out. Answers above
// 300 become a *RemoteError carrying the start of the body.
func do(ctx context.Context, r request, out any) error {
	var body io.Reader
	header := http.Header{}
	for k, v := range r.header {
		header[k] = v
	}
	switch {
	case r.json != nil:
		buf, err := json.Marshal(r.json)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
		header.Set("Content-Type", "application/json; charset=utf-8")
	case r.form != nil:
		body = strings.NewReader(r.form.Encode())
		header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	method := r.method
	if method == "" {
		method = http.MethodGet
		if body != nil {
			method = http.MethodPost
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, r.url, body)
	if err != nil {
		return err
	}
	req.Header = header
	req.Header.Set("User-Agent", UserAgent)
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return &RemoteError{Status: resp.StatusCode, Body: snippet}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unreadable answer from %s: %w", req.URL.Host, err)
	}
	return nil
}

// fetchText GETs a document such as SAML metadata.
func fetchText(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, &RemoteError{Status: resp.StatusCode}
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}
