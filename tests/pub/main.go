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

	cpo "github.com/CloudPostOffice/go-sdk"
)

func main() {
	baseURL := envOrDefault("CPO_BASE_URL", "https://cloudpostoffice.com")
	deviceID := requireEnv("CPO_TEST_DEVICE_1_ID")
	deviceSecret := requireEnv("CPO_TEST_DEVICE_1_SECRET")

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	d1, err := cpo.NewDevice(deviceID, deviceSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewDevice error:", err)
		os.Exit(1)
	}

	if err := d1.Publish("topic-news", "pub sub message from device 1"); err != nil {
		fmt.Fprintln(os.Stderr, "Publish failed:", err)
		os.Exit(1)
	}
	d1.Disconnect()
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
