// postbox1 sends a direct message to postbox2.
// Run tests/postbox2 first so postbox2 is already listening.
//
// Usage (env vars loaded from .env.test by run_all, or set manually):
//
//	go run ./tests/postbox1
package main

import (
	"fmt"
	"os"

	cpo "github.com/CloudPostOffice/go"
)

func main() {
	baseURL := envOrDefault("CPO_BASE_URL", "http://localhost:3000")
	postboxID := requireEnv("CPO_TEST_POSTBOX_1_ID")
	postboxSecret := requireEnv("CPO_TEST_POSTBOX_1_SECRET")
	targetID := requireEnv("CPO_TEST_POSTBOX_2_ID")

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	p1, err := cpo.NewPostbox(postboxID, postboxSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewPostbox error:", err)
		os.Exit(1)
	}

	if err := p1.Send(targetID, "Hello from Postbox 1!"); err != nil {
		fmt.Fprintln(os.Stderr, "Failed to send:", err)
		os.Exit(1)
	}
	p1.Disconnect()
	fmt.Println("Message sent.")
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "Required env var %s is not set\n", key)
		os.Exit(1)
	}
	return v
}
