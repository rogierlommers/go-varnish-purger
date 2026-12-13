package varnish

import (
	"net"
	"net/http"
	"strconv"
	"strings"
)

// setHeaders adds HTTP headers to a request.
func (i *Invalidator) setHeaders(req *http.Request) {
	if i.beforeRequestFunc != nil {
		i.beforeRequestFunc(req)
	}
}

// buildFullPath returns the URL to purge. targetPath is used as given (no
// cleaning), because varnish matches the exact URL: "/dir/" and "/dir" are
// different cache objects.
func (i *Invalidator) buildFullPath(targetPath string) string {
	hostPort := net.JoinHostPort(i.hostname, strconv.FormatInt(i.port, 10))
	return i.protocol + "://" + hostPort + i.pathPrefix + "/" + strings.TrimPrefix(targetPath, "/")
}
