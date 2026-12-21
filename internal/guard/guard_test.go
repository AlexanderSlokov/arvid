package guard

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const createRequest = `{"Image":"envoy","Tty":true,"HostConfig":{"Privileged":true,"PublishAllPorts":true,` +
	`"PortBindings":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":""}],"10000/tcp":[{"HostIp":"","HostPort":""}]}}}`

// fakeDocker records the request that Docker would get.
type fakeDocker struct{ body string }

func (f *fakeDocker) RoundTrip(request *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(request.Body)
	f.body = string(raw)
	return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, err
}

func sendToProxy(t *testing.T, path, body string) (*fakeDocker, int) {
	t.Helper()
	docker := &fakeDocker{}
	recorder := httptest.NewRecorder()
	NewProxy(docker, "127.0.0.1").ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return docker, recorder.Code
}

func TestProxyMovesAllPortsToLoopback(t *testing.T) {
	docker, _ := sendToProxy(t, "/v1.51/containers/create", createRequest)
	var got struct {
		Tty        bool
		HostConfig struct {
			Privileged, PublishAllPorts bool
			PortBindings                map[string][]struct{ HostIp string }
		}
	}
	if err := json.Unmarshal([]byte(docker.body), &got); err != nil {
		t.Fatal(err)
	}
	if got.HostConfig.PublishAllPorts || len(got.HostConfig.PortBindings) != 2 {
		t.Fatalf("got %s, expected two bindings and no PublishAllPorts", docker.body)
	}
	for port, bindings := range got.HostConfig.PortBindings {
		if bindings[0].HostIp != "127.0.0.1" {
			t.Errorf("port %s uses %q, expected 127.0.0.1", port, bindings[0].HostIp)
		}
	}
	if !got.Tty || !got.HostConfig.Privileged {
		t.Errorf("got %s, expected the other fields without changes", docker.body)
	}
}

func TestProxyDoesNotChangeOtherRequests(t *testing.T) {
	docker, _ := sendToProxy(t, "/v1.51/containers/abc/start", createRequest)
	if docker.body != createRequest {
		t.Errorf("got %s, expected the original body", docker.body)
	}
}

func TestProxyRejectsInvalidRequest(t *testing.T) {
	docker, code := sendToProxy(t, "/v1.51/containers/create", "not json")
	if code != http.StatusBadRequest || docker.body != "" {
		t.Errorf("got status %d and body %q, expected 400 and no Docker request", code, docker.body)
	}
}

func TestRestrictPortsWithoutHostConfig(t *testing.T) {
	for _, body := range []string{`{"Image":"a"}`, `{"HostConfig":null}`} {
		got, err := RestrictPorts([]byte(body), "127.0.0.1")
		if err != nil || string(got) != body {
			t.Errorf("got %s and error %v, expected %s", got, err, body)
		}
	}
}
