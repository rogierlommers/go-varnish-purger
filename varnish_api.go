package varnish

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

const defaultHTTPTimeout = 10 * time.Second

// Invalidator is the API to varnish
type Invalidator struct {
	hostname   string
	port       int64
	protocol   string
	pathPrefix string
	keepAlive  bool

	httpTimeout time.Duration
	retry       *retryConfig

	httpClient        *http.Client
	beforeRequestFunc func(*http.Request)
}

type retryConfig struct {
	waitMin, waitMax time.Duration
	max              int
}

// NewInvalidator creates an Invalidator for the varnish instance at varnishAddress,
// for example "http://localhost" or "https://cache.example.com:6081/prefix".
//
// port is the port to send purge requests to. Pass 0 to use the port from
// varnishAddress (or the scheme's default port if the address has none).
// If the address contains a port and port is non-zero, both must match.
// A path in varnishAddress is used as a prefix for every purged path.
//
// When keepAlive is false, every purge request closes its connection.
func NewInvalidator(varnishAddress string, port int64, keepAlive bool) (*Invalidator, error) {
	addr, err := url.Parse(varnishAddress)
	if err != nil {
		return nil, fmt.Errorf("error parsing varnish address: %w", err)
	}

	if !addr.IsAbs() || (addr.Scheme != "http" && addr.Scheme != "https") {
		return nil, fmt.Errorf("no valid protocol supplied (varnish address should start with http or https)")
	}

	if addr.Hostname() == "" {
		return nil, fmt.Errorf("no hostname in varnish address %q", varnishAddress)
	}

	if p := addr.Port(); p != "" {
		addrPort, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid port in varnish address %q: %w", varnishAddress, err)
		}
		if port != 0 && port != addrPort {
			return nil, fmt.Errorf("port %d conflicts with port %d in varnish address %q", port, addrPort, varnishAddress)
		}
		port = addrPort
	}

	if port == 0 {
		port = 80
		if addr.Scheme == "https" {
			port = 443
		}
	}

	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d", port)
	}

	invalidator := &Invalidator{
		hostname:    addr.Hostname(),
		port:        port,
		protocol:    addr.Scheme,
		pathPrefix:  strings.TrimSuffix(addr.EscapedPath(), "/"),
		keepAlive:   keepAlive,
		httpTimeout: defaultHTTPTimeout,
	}
	invalidator.buildClient()

	return invalidator, nil
}

// SetHttpTimeout can be used to set a custom http timeout.
// The timeout applies to each attempt, also when retries are configured.
func (i *Invalidator) SetHttpTimeout(httpTimeout time.Duration) {
	i.httpTimeout = httpTimeout
	i.buildClient()
}

// SetRetryConfig can be used to inject a retry configuration to the http client
// The retry policy is exponential backoff
func (i *Invalidator) SetRetryConfig(retryWaitMin, retryWaitMax time.Duration, retryMax int) {
	i.retry = &retryConfig{waitMin: retryWaitMin, waitMax: retryWaitMax, max: retryMax}
	i.buildClient()
}

// buildClient (re)creates the http client from the current settings, so the
// order in which SetHttpTimeout and SetRetryConfig are called does not matter.
func (i *Invalidator) buildClient() {
	if i.retry == nil {
		i.httpClient = &http.Client{Timeout: i.httpTimeout}
		return
	}

	retryClient := retryablehttp.NewClient()
	retryClient.Logger = nil // the default logger writes a DEBUG line per request to stderr
	retryClient.HTTPClient.Timeout = i.httpTimeout
	retryClient.RetryWaitMin = i.retry.waitMin
	retryClient.RetryWaitMax = i.retry.waitMax
	retryClient.RetryMax = i.retry.max

	i.httpClient = retryClient.StandardClient()
}

// BeforeRequest can be used to inject behavior before sending a request to the client
// for example: setting specific headers
func (i *Invalidator) BeforeRequest(f func(*http.Request)) {
	i.beforeRequestFunc = f
}

// GetHostname can be used to retrieve the varnish cache hostname
func (i *Invalidator) GetHostname() string {
	return i.hostname
}
