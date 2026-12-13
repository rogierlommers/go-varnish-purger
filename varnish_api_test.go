package varnish

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewInvalidator(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		port     int64
		wantHost string
		wantPort int64
		wantErr  bool
	}{
		{name: "explicit port", address: "http://localhost", port: 6081, wantHost: "localhost", wantPort: 6081},
		{name: "port from address", address: "http://localhost:6081", wantHost: "localhost", wantPort: 6081},
		{name: "same port twice", address: "http://localhost:6081", port: 6081, wantHost: "localhost", wantPort: 6081},
		{name: "http default port", address: "http://localhost", wantHost: "localhost", wantPort: 80},
		{name: "https default port", address: "https://cache.example.com", wantHost: "cache.example.com", wantPort: 443},
		{name: "ipv6", address: "http://[::1]", port: 6081, wantHost: "::1", wantPort: 6081},
		{name: "conflicting ports", address: "http://localhost:6081", port: 80, wantErr: true},
		{name: "no scheme", address: "localhost", port: 80, wantErr: true},
		{name: "unsupported scheme", address: "ftp://localhost", port: 80, wantErr: true},
		{name: "no host", address: "http://", port: 80, wantErr: true},
		{name: "port out of range", address: "http://localhost", port: 70000, wantErr: true},
		{name: "unparsable", address: "http://local host:%", port: 80, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv, err := NewInvalidator(tt.address, tt.port, true)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got none")
				}
				if inv != nil {
					t.Errorf("expected nil Invalidator on error, got %+v", inv)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if inv.GetHostname() != tt.wantHost {
				t.Errorf("hostname = %q, want %q", inv.GetHostname(), tt.wantHost)
			}
			if inv.port != tt.wantPort {
				t.Errorf("port = %d, want %d", inv.port, tt.wantPort)
			}
		})
	}
}

func TestBuildFullPath(t *testing.T) {
	tests := []struct {
		address string
		port    int64
		target  string
		want    string
	}{
		{"http://localhost", 80, "static/a.jpg", "http://localhost:80/static/a.jpg"},
		{"http://localhost", 80, "/static/a.jpg", "http://localhost:80/static/a.jpg"},
		{"http://localhost", 80, "/dir/", "http://localhost:80/dir/"},
		{"http://localhost", 80, "/", "http://localhost:80/"},
		{"http://localhost", 80, "", "http://localhost:80/"},
		{"http://localhost", 80, "/a/../b?x=1", "http://localhost:80/a/../b?x=1"},
		{"http://[::1]", 6081, "/x", "http://[::1]:6081/x"},
		{"http://localhost:6081/prefix", 0, "/x", "http://localhost:6081/prefix/x"},
		{"http://localhost/prefix/", 80, "x", "http://localhost:80/prefix/x"},
		{"https://cache.example.com", 0, "/x", "https://cache.example.com:443/x"},
	}

	for _, tt := range tests {
		t.Run(tt.address+"|"+tt.target, func(t *testing.T) {
			inv, err := NewInvalidator(tt.address, tt.port, true)
			if err != nil {
				t.Fatalf("NewInvalidator: %v", err)
			}
			if got := inv.buildFullPath(tt.target); got != tt.want {
				t.Errorf("buildFullPath(%q) = %q, want %q", tt.target, got, tt.want)
			}
		})
	}
}

// newTestInvalidator returns an Invalidator pointed at srv.
func newTestInvalidator(t *testing.T, srv *httptest.Server, keepAlive bool) *Invalidator {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseInt(u.Port(), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := NewInvalidator("http://"+u.Hostname(), port, keepAlive)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestInvalidatePathRequest(t *testing.T) {
	var gotMethod, gotURI, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotURI, gotAuth = r.Method, r.RequestURI, r.Header.Get("Authorization")
	}))
	defer srv.Close()

	inv := newTestInvalidator(t, srv, true)
	inv.BeforeRequest(func(r *http.Request) { r.Header.Set("Authorization", "Bearer token") })

	if err := inv.InvalidatePath("/dir/page?x=1"); err != nil {
		t.Fatalf("InvalidatePath: %v", err)
	}
	if gotMethod != "PURGE" {
		t.Errorf("method = %q, want PURGE", gotMethod)
	}
	if gotURI != "/dir/page?x=1" {
		t.Errorf("request URI = %q, want /dir/page?x=1", gotURI)
	}
	if gotAuth != "Bearer token" {
		t.Errorf("Authorization = %q, want the header set in BeforeRequest", gotAuth)
	}
}

func TestInvalidatePathStatus(t *testing.T) {
	tests := []struct {
		status  int
		wantErr bool
	}{
		{http.StatusOK, false},
		{http.StatusNoContent, false},
		{http.StatusNotFound, true},
		{http.StatusMethodNotAllowed, true},
		{http.StatusInternalServerError, true},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			err := newTestInvalidator(t, srv, true).InvalidatePath("/x")
			if (err != nil) != tt.wantErr {
				t.Fatalf("status %d: err = %v, wantErr %v", tt.status, err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), strconv.Itoa(tt.status)) {
				t.Errorf("error %q does not mention status %d", err, tt.status)
			}
		})
	}
}

func TestKeepAlive(t *testing.T) {
	for _, keepAlive := range []bool{true, false} {
		t.Run(strconv.FormatBool(keepAlive), func(t *testing.T) {
			var gotClose bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotClose = r.Close
			}))
			defer srv.Close()

			if err := newTestInvalidator(t, srv, keepAlive).InvalidatePath("/x"); err != nil {
				t.Fatal(err)
			}
			if gotClose == keepAlive {
				t.Errorf("keepAlive=%v: request Connection: close = %v", keepAlive, gotClose)
			}
		})
	}
}

func TestRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	inv := newTestInvalidator(t, srv, true)
	inv.SetRetryConfig(time.Millisecond, 5*time.Millisecond, 3)

	if err := inv.InvalidatePath("/x"); err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("server saw %d requests, want 3", got)
	}
}

func TestTimeoutIndependentOfCallOrder(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	setups := map[string]func(*Invalidator){
		"timeout then retry": func(i *Invalidator) {
			i.SetHttpTimeout(50 * time.Millisecond)
			i.SetRetryConfig(time.Millisecond, time.Millisecond, 0)
		},
		"retry then timeout": func(i *Invalidator) {
			i.SetRetryConfig(time.Millisecond, time.Millisecond, 0)
			i.SetHttpTimeout(50 * time.Millisecond)
		},
	}

	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			inv := newTestInvalidator(t, srv, true)
			setup(inv)

			start := time.Now()
			if err := inv.InvalidatePath("/slow"); err == nil {
				t.Fatal("expected timeout error")
			}
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Errorf("request took %v, timeout was not applied", elapsed)
			}
		})
	}
}

func TestInvalidatePathContextCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := newTestInvalidator(t, srv, true).InvalidatePathContext(ctx, "/x")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
