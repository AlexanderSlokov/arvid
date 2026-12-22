// Package dockerapi is a thin client for the few Docker Engine calls that Arvid needs.
package dockerapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// apiVersion is the oldest API that Docker Engine 29 accepts.
const apiVersion = "/v1.44"

// Client sends requests to the Docker Engine through a Unix socket.
type Client struct {
	http *http.Client
}

// StatusError is a Docker reply that is not successful.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("docker returned status %d, expected 2xx or 304: %s", e.Code, e.Message)
}

// SocketTransport connects each request to one Unix socket.
//
//	transport := dockerapi.SocketTransport("/var/run/docker.sock")
func SocketTransport(socketPath string) *http.Transport {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "unix", socketPath)
	}
	return &http.Transport{DialContext: dial}
}

// New makes a client for the Docker socket at socketPath.
//
//	docker := dockerapi.New("/var/run/docker.sock")
func New(socketPath string) *Client {
	return &Client{http: &http.Client{Transport: SocketTransport(socketPath)}}
}

func (c *Client) send(ctx context.Context, method, path string, query url.Values, body []byte) (io.ReadCloser, error) {
	target := "http://docker" + apiVersion + path + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("docker %s %s: %w", method, path, err)
	}
	if response.StatusCode < 300 || response.StatusCode == http.StatusNotModified {
		return response.Body, nil
	}
	defer response.Body.Close()
	return nil, readStatusError(response)
}

func readStatusError(response *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	var reply struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Message == "" {
		reply.Message = strings.TrimSpace(string(raw))
	}
	return &StatusError{Code: response.StatusCode, Message: reply.Message}
}
