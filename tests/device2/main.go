// device2 listens for direct messages.
// Start this before tests/device1.
//
// Usage:
//
//	go run ./tests/device2
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	cpo "github.com/CloudPostOffice/go-sdk"
)

func main() {
	baseURL := envOrDefault("CPO_BASE_URL", "https://cloudpostoffice.com")
	deviceID := requireEnv("CPO_TEST_DEVICE_2_ID")
	deviceSecret := requireEnv("CPO_TEST_DEVICE_2_SECRET")

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	fmt.Printf("Connecting as device: %s\n", deviceID)
	d2, err := cpo.NewDevice(deviceID, deviceSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewDevice error:", err)
		os.Exit(1)
	}

	fmt.Println("Authenticating...")
	if err := d2.Listen(func(msg map[string]interface{}) {
		fmt.Println("Received:", msg)
	}); err != nil {
		fmt.Fprintln(os.Stderr, "Listen error:", err)
		os.Exit(1)
	}
	fmt.Println("Device 2 listening for messages...")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	d2.Disconnect()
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
