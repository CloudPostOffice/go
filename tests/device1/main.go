// device1 sends a direct message to device2.
// Run tests/device2 first so device2 is already listening.
//
// Usage (env vars loaded from .env.test by run_all, or set manually):
//
//	go run ./tests/device1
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
	targetID := requireEnv("CPO_TEST_DEVICE_2_ID")

	if err := cpo.Configure(cpo.Config{BaseURL: baseURL}); err != nil {
		fmt.Fprintln(os.Stderr, "Configure error:", err)
		os.Exit(1)
	}

	d1, err := cpo.NewDevice(deviceID, deviceSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewDevice error:", err)
		os.Exit(1)
	}

	if err := d1.Send(targetID, "Hello from Device 1!"); err != nil {
		fmt.Fprintln(os.Stderr, "Failed to send:", err)
		os.Exit(1)
	}
	d1.Disconnect()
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
