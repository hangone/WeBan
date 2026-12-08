package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCDPHealthAndResolutionIPv6(t *testing.T) {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	type request struct{ host, path string }
	requests := make(chan request, 2)
	server := &httptest.Server{
		Listener: listener,
		Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests <- request{r.Host, r.URL.Path}
			_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "test-browser"})
		})},
	}
	server.Start()
	defer server.Close()
	addr := listener.Addr().(*net.TCPAddr)
	if !cdpAlive("::1", addr.Port) {
		t.Fatal("IPv6 browser health endpoint was not reached")
	}
	path, host, port, err := resolveBrowser("", "::1", addr.Port)
	if err != nil || path != "" || host != "::1" || port != addr.Port {
		t.Fatalf("resolved IPv6 browser = %q, %q, %d, %v", path, host, port, err)
	}
	for range 2 {
		select {
		case request := <-requests:
			if request.host != addr.String() || request.path != "/json/version" {
				t.Fatalf("health request = %+v, want %s/json/version", request, addr)
			}
		case <-time.After(time.Second):
			t.Fatal("missing IPv6 health request")
		}
	}
}
