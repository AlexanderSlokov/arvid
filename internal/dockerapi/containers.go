package dockerapi

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Container is one entry of the Docker container list.
type Container struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Labels map[string]string `json:"Labels"`
	State  string            `json:"State"`
	// Created is the creation time in Unix seconds.
	Created int64 `json:"Created"`
}

// Name returns the container name without the leading slash.
func (c Container) Name() string {
	if len(c.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(c.Names[0], "/")
}

// PortBinding is the host side of a published port.
type PortBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

// RestartPolicy tells Docker when to start a container again.
type RestartPolicy struct {
	Name string `json:"Name"`
}

// HostConfig contains the host settings of a new container.
type HostConfig struct {
	NetworkMode   string                   `json:"NetworkMode"`
	PortBindings  map[string][]PortBinding `json:"PortBindings"`
	RestartPolicy RestartPolicy            `json:"RestartPolicy"`
}

// ContainerSpec describes a new container.
type ContainerSpec struct {
	Image        string              `json:"Image"`
	Cmd          []string            `json:"Cmd"`
	Labels       map[string]string   `json:"Labels"`
	ExposedPorts map[string]struct{} `json:"ExposedPorts"`
	HostConfig   HostConfig          `json:"HostConfig"`
}

// ListContainers returns containers that have the label. It includes stopped
// containers when includeStopped is true.
//
//	nodes, err := docker.ListContainers(ctx, "io.x-k8s.kind.role=control-plane", false)
func (c *Client) ListContainers(ctx context.Context, label string, includeStopped bool) ([]Container, error) {
	filters, err := json.Marshal(map[string][]string{"label": {label}})
	if err != nil {
		return nil, err
	}
	query := url.Values{"filters": {string(filters)}, "all": {fmt.Sprint(includeStopped)}}
	body, err := c.send(ctx, http.MethodGet, "/containers/json", query, nil)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var containers []Container
	return containers, json.NewDecoder(body).Decode(&containers)
}

// RunContainer creates and starts a container. It removes the container when
// the start fails, because Docker keeps a container that cannot get its port.
//
//	err := docker.RunContainer(ctx, "arvid-demo", spec)
func (c *Client) RunContainer(ctx context.Context, name string, spec ContainerSpec) error {
	payload, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	body, err := c.send(ctx, http.MethodPost, "/containers/create", url.Values{"name": {name}}, payload)
	if err != nil {
		return err
	}
	body.Close()
	body, err = c.send(ctx, http.MethodPost, "/containers/"+name+"/start", nil, nil)
	if err != nil {
		return errors.Join(err, c.RemoveContainer(ctx, name))
	}
	return body.Close()
}

// RemoveContainer stops and deletes a container. A missing container is not an error.
//
//	err := docker.RemoveContainer(ctx, "arvid-demo")
func (c *Client) RemoveContainer(ctx context.Context, name string) error {
	body, err := c.send(ctx, http.MethodDelete, "/containers/"+name, url.Values{"force": {"true"}}, nil)
	var status *StatusError
	if errors.As(err, &status) && status.Code == http.StatusNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	return body.Close()
}

// ReadFile returns the contents of one file in a container.
//
//	config, err := docker.ReadFile(ctx, nodeID, "/etc/kubernetes/admin.conf")
func (c *Client) ReadFile(ctx context.Context, container, path string) ([]byte, error) {
	body, err := c.send(ctx, http.MethodGet, "/containers/"+container+"/archive", url.Values{"path": {path}}, nil)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	archive := tar.NewReader(body)
	if _, err := archive.Next(); err != nil {
		return nil, fmt.Errorf("read %q from container %q, expected a tar entry: %w", path, container, err)
	}
	return io.ReadAll(archive)
}
