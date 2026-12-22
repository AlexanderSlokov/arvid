package forward

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestParseMapping(t *testing.T) {
	want := Mapping{Protocol: "tcp", Port: "80", Upstream: "172.18.0.5:80"}
	got, err := ParseMapping(want.String())
	if err != nil || got != want {
		t.Fatalf("got %v and error %v, expected %v", got, err, want)
	}
	for _, invalid := range []string{"", "80", "tcp/80", "sctp/80=1.2.3.4:80", "tcp=1.2.3.4:80", "tcp/80=1.2.3.4"} {
		if _, err := ParseMapping(invalid); err == nil {
			t.Errorf("mapping %q passed, expected an error", invalid)
		}
	}
}

func startTCPEcho(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		request, _ := io.ReadAll(connection) // Waits for the half close.
		_, _ = connection.Write(append([]byte("echo:"), request...))
	}()
	return listener.Addr().String()
}

func TestServeTCPKeepsReplyAfterHalfClose(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go ServeTCP(t.Context(), listener, startTCPEcho(t))
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = client.Write([]byte("hello"))
	_ = client.(*net.TCPConn).CloseWrite()
	reply, err := io.ReadAll(client)
	if err != nil || string(reply) != "echo:hello" {
		t.Fatalf("got %q and error %v, expected echo:hello", reply, err)
	}
}

func startUDPEcho(t *testing.T) string {
	t.Helper()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		buffer := make([]byte, 100)
		for {
			size, client, err := listener.ReadFrom(buffer)
			if err != nil {
				return
			}
			_, _ = listener.WriteTo(buffer[:size], client)
		}
	}()
	return listener.LocalAddr().String()
}

func TestServeUDPReturnsReplyToCorrectClient(t *testing.T) {
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go ServeUDP(t.Context(), listener, startUDPEcho(t))
	for _, message := range []string{"first", "second"} {
		client, err := net.Dial("udp", listener.LocalAddr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = client.Write([]byte(message))
		buffer := make([]byte, 100)
		size, err := client.Read(buffer)
		if err != nil || string(buffer[:size]) != message {
			t.Fatalf("got %q and error %v, expected %q", buffer[:size], err, message)
		}
	}
}

func TestRunNeedsMappings(t *testing.T) {
	if err := Run(t.Context(), nil); err == nil {
		t.Fatal("got no error, expected an error for zero mappings")
	}
}
