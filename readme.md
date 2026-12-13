# go-varnish-purger
Use this package to invalidate (by using `purge`) a varnish-cached path.

```go
inv, err := varnish.NewInvalidator("http://localhost", 6081, true)
if err != nil {
	log.Fatal(err)
}

if err := inv.InvalidatePath("/static-content/myfile.jpg"); err != nil {
	log.Fatal(err)
}
```

- The path is sent exactly as given (no cleaning), because varnish caches by exact URL: `/dir/` and `/dir` are different objects.
- A path in the address (`http://host/prefix`) is prepended to every purged path.
- Pass port `0` to use the port from the address, or the scheme's default.
- Any `2xx` response counts as success.
- `keepAlive: false` closes the connection after each purge.
- `SetHttpTimeout` sets the timeout per attempt; `SetRetryConfig` adds retries with exponential backoff. They can be called in either order.
- `InvalidatePathContext` accepts a `context.Context` for cancellation and deadlines.
- `BeforeRequest` lets you modify each request, for example to add an auth header.
