package dockerapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// StartedAt returns the time when the container started last.
//
//	started, err := docker.StartedAt(ctx, "arvid-cloud-provider-kind-1")
func (c *Client) StartedAt(ctx context.Context, container string) (time.Time, error) {
	body, err := c.send(ctx, http.MethodGet, "/containers/"+container+"/json", nil, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer body.Close()
	var details struct {
		State struct {
			StartedAt string `json:"StartedAt"`
		} `json:"State"`
	}
	if err := json.NewDecoder(body).Decode(&details); err != nil {
		return time.Time{}, err
	}
	started, err := time.Parse(time.RFC3339Nano, details.State.StartedAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid StartedAt %q of container %q, expected an RFC 3339 time: %w", details.State.StartedAt, container, err)
	}
	return started, nil
}
