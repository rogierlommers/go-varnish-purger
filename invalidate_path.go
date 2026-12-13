package varnish

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// maxDrainBytes limits how much of a response body is read to allow connection reuse.
const maxDrainBytes = 64 << 10

// InvalidatePath sends a PURGE request for targetPath.
// Any 2xx response counts as success; other status codes are returned as an error.
func (i *Invalidator) InvalidatePath(targetPath string) error {
	return i.InvalidatePathContext(context.Background(), targetPath)
}

// InvalidatePathContext is like InvalidatePath, but the request is bound to ctx.
func (i *Invalidator) InvalidatePathContext(ctx context.Context, targetPath string) error {
	req, err := http.NewRequestWithContext(ctx, "PURGE", i.buildFullPath(targetPath), nil)
	if err != nil {
		return err
	}

	if !i.keepAlive {
		req.Close = true
	}

	i.setHeaders(req)

	resp, err := i.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	defer io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("purge %s: %s", targetPath, resp.Status)
	}

	return nil
}
