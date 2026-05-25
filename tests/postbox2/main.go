// postbox2 listens for direct messages.
// Start this before tests/postbox1.
//
// Usage:
//
//	go run ./tests/postbox2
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

	fmt.Println("Authenticating...")
	if err := p2.Listen(func(msg map[string]interface{}) {
		fmt.Println("Received:", msg)
	}); err != nil {
		fmt.Fprintln(os.Stderr, "Listen error:", err)
		os.Exit(1)
	}
	fmt.Println("Postbox 2 listening for messages...")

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
