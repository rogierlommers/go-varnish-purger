package varnish_test

import (
	"log"
	"net/http"

	varnish "github.com/rogierlommers/go-varnish-purger"
)

func Example() {
	varnishAPI, err := varnish.NewInvalidator("http://localhost", 6081, true)
	if err != nil {
		log.Fatal(err)
	}

	// Optional: retry with exponential backoff.
	// varnishAPI.SetRetryConfig(100*time.Millisecond, 2*time.Second, 3)

	varnishAPI.BeforeRequest(func(request *http.Request) {
		// for example, set an auth header for varnish
		request.Header.Set("Authorization", "Bearer my-special-token")
	})

	targetPath := "/static-content/myfile.jpg"
	if err := varnishAPI.InvalidatePath(targetPath); err != nil {
		log.Fatalf("error invalidating url: %s [url: %s]", err, targetPath)
	}
}
