// sub subscribes to a named topic and prints incoming messages.
// Run this before tests/pub.
//
// Usage:
//
//	go run ./tests/sub
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	cpo "github.com/CloudPostOffice/go"
)

func main() {
	baseURL := envOrDefault("CPO_BASE_URL", "http://localhost:3000")
	postboxID := requireEnv("CPO_TEST_POSTBOX_2_ID")
	postboxSecret := requireEnv("CPO_TEST_POSTBOX_2_SECRET")

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	fmt.Printf("Connecting as postbox: %s\n", postboxID)
	p2, err := cpo.NewPostbox(postboxID, postboxSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewPostbox error:", err)
		os.Exit(1)
	}

	fmt.Println("Authenticating and subscribing...")
	if err := p2.Subscribe("topic-news", func(topic string, msg interface{}) {
		fmt.Printf("%s :-> %v\n", topic, msg)
	}); err != nil {
		fmt.Fprintln(os.Stderr, "Subscribe failed:", err)
		os.Exit(1)
	}
	fmt.Println("Subscribed to topic: news — waiting for messages...")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	p2.Disconnect()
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
