package guard

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"strings"
)

// NewProxy returns a Docker API proxy that restricts published ports.
//
//	proxy := guard.NewProxy(dockerapi.SocketTransport("/var/run/docker.sock"), "127.0.0.1")
func NewProxy(docker http.RoundTripper, hostAddress string) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport:     docker,
		FlushInterval: -1,
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme = "http"
			request.Out.URL.Host = "docker"
		},
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := restrictRequest(request, hostAddress); err != nil {
			http.Error(writer, fmt.Sprintf(`{"message":%q}`, err), http.StatusBadRequest)
			return
		}
		proxy.ServeHTTP(writer, request)
	})
}

func restrictRequest(request *http.Request, hostAddress string) error {
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/containers/create") {
		return nil
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return err
	}
	if body, err = RestrictPorts(body, hostAddress); err != nil {
		return err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	request.ContentLength = int64(len(body))
	request.Header.Set("Content-Length", fmt.Sprint(len(body)))
	return nil
}
