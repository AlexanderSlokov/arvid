package dockerapi

import (
	"archive/tar"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// fakeEngine is a Docker Engine that records requests on a real Unix socket.
type fakeEngine struct {
	requests    []string
	startStatus int
}

func (f *fakeEngine) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	path := strings.TrimPrefix(request.URL.Path, apiVersion)
	f.requests = append(f.requests, request.Method+" "+path)
	switch {
	case strings.HasSuffix(path, "/archive"):
		archive := tar.NewWriter(writer)
		_ = archive.WriteHeader(&tar.Header{Name: "admin.conf", Size: 4, Mode: 0o600})
		_, _ = archive.Write([]byte("conf"))
		_ = archive.Close()
	case strings.HasSuffix(path, "/start"):
		http.Error(writer, `{"message":"ports are not available"}`, f.startStatus)
	case request.Method == http.MethodDelete:
		http.Error(writer, `{"message":"no such container"}`, http.StatusNotFound)
	case path == "/containers/node/json":
		_, _ = writer.Write([]byte(`{"State":{"StartedAt":"2026-12-22T11:23:00.123456789Z"}}`))
	default:
		_, _ = writer.Write([]byte(`[{"Id":"1","Names":["/node"]}]`))
	}
}

func startEngine(t *testing.T, engine *fakeEngine) *Client {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "d.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: engine}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return New(socket)
}

func TestListContainersAndReadFile(t *testing.T) {
	client := startEngine(t, &fakeEngine{})
	containers, err := client.ListContainers(t.Context(), "a=b", true)
	if err != nil || len(containers) != 1 || containers[0].Name() != "node" {
		t.Fatalf("got %v and error %v, expected container node", containers, err)
	}
	contents, err := client.ReadFile(t.Context(), "1", "/etc/admin.conf")
	if err != nil || string(contents) != "conf" {
		t.Fatalf("got %q and error %v, expected conf", contents, err)
	}
}

func TestRunContainerRemovesContainerThatCannotStart(t *testing.T) {
	engine := &fakeEngine{startStatus: http.StatusInternalServerError}
	err := startEngine(t, engine).RunContainer(t.Context(), "demo", ContainerSpec{})
	if err == nil || !strings.Contains(err.Error(), "ports are not available") {
		t.Fatalf("got error %v, expected the Docker message", err)
	}
	if last := engine.requests[len(engine.requests)-1]; last != "DELETE /containers/demo" {
		t.Errorf("got last request %q, expected DELETE /containers/demo", last)
	}
}

func TestStartedAt(t *testing.T) {
	started, err := startEngine(t, &fakeEngine{}).StartedAt(t.Context(), "node")
	if err != nil || started.Nanosecond() != 123456789 || started.Hour() != 11 {
		t.Fatalf("got %v and error %v, expected 2026-12-22T11:23:00.123456789Z", started, err)
	}
}
