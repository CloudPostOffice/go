// Package cloudpostoffice is the Go SDK for CloudPostOffice — super-simple
// messaging for AI agents, apps, and devices.
//
// Quick start:
//
//	d1, _ := cloudpostoffice.NewDevice("device-1", "your-secret")
//	d2, _ := cloudpostoffice.NewDevice("device-2", "your-secret")
//
//	// Direct messaging
//	d2.Listen(func(msg map[string]interface{}) { fmt.Println(msg) })
//	d1.Send("device-2", "hello")
//
//	// Pub/Sub
//	d1.Subscribe("news", func(topic string, msg interface{}) { fmt.Println(topic, msg) })
//	d2.Publish("news", "CloudPostOffice is alive!")
package cloudpostoffice

import (
	"fmt"
	"regexp"
	"sync"
)

// Config holds SDK-level configuration options.
type Config struct {
	// BaseURL is the base URL of the CloudPostOffice API.
	// Must use https:// (http:// is only allowed for localhost).
	// Defaults to "https://cloudpostoffice.com".
	BaseURL string
}

var (
	mu             sync.Mutex
	sdkBaseURL     = "https://cloudpostoffice.com"
	defaultDevice  *Device
	localhostRE    = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1)(:\d+)?`)
)

// NewDevice creates a device handle. Automatically authenticates and connects
// to the MQTT broker on first use — no manual setup required.
//
// The first device created becomes the default for top-level
// Publish() / Subscribe() calls.
func NewDevice(deviceID, deviceSecret string) (*Device, error) {
	if deviceID == "" || deviceSecret == "" {
		return nil, fmt.Errorf("NewDevice() requires both a deviceID and a deviceSecret")
	}
	mu.Lock()
	baseURL := sdkBaseURL
	mu.Unlock()

	d := newDevice(deviceID, deviceSecret, baseURL)

	mu.Lock()
	if defaultDevice == nil {
		defaultDevice = d
	}
	mu.Unlock()
	return d, nil
}

// Publish publishes a message to a named topic using the default device.
// Call NewDevice() at least once before using this function.
func Publish(topicName string, message interface{}) error {
	mu.Lock()
	d := defaultDevice
	mu.Unlock()
	if d == nil {
		return fmt.Errorf("call NewDevice() before Publish()")
	}
	return d.Publish(topicName, message)
}

// Subscribe subscribes to a named topic using the default device.
// Call NewDevice() at least once before using this function.
func Subscribe(topicName string, callback TopicHandler) error {
	mu.Lock()
	d := defaultDevice
	mu.Unlock()
	if d == nil {
		return fmt.Errorf("call NewDevice() before Subscribe()")
	}
	return d.Subscribe(topicName, callback)
}

// Configure overrides SDK-level options. Call before creating any devices.
func Configure(cfg Config) error {
	if cfg.BaseURL == "" {
		return nil
	}
	isLocalhost := localhostRE.MatchString(cfg.BaseURL)
	if !isLocalhost && (len(cfg.BaseURL) < 8 || cfg.BaseURL[:8] != "https://") {
		return fmt.Errorf("BaseURL must use https:// (http:// is only allowed for localhost)")
	}
	mu.Lock()
	sdkBaseURL = cfg.BaseURL
	mu.Unlock()
	return nil
}
