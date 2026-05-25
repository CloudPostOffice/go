// pub publishes a message to a named topic.
// Run tests/sub first so the subscriber is ready.
//
// Usage:
//
//	go run ./tests/pub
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

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	p1, err := cpo.NewPostbox(postboxID, postboxSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewPostbox error:", err)
		os.Exit(1)
	}

	if err := p1.Publish("topic-news", "pub sub message from postbox 1"); err != nil {
		fmt.Fprintln(os.Stderr, "Publish failed:", err)
		os.Exit(1)
	}
	p1.Disconnect()
	fmt.Println("Published to topic: news")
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
