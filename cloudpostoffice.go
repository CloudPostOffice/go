// Package cloudpostoffice is the Go SDK for CloudPostOffice — super-simple
// messaging for AI agents, apps, and IoT devices.
//
// Quick start:
//
//	p1, _ := cloudpostoffice.NewPostbox("proj-xxx--postbox-1", "your-secret")
//	p2, _ := cloudpostoffice.NewPostbox("proj-xxx--postbox-2", "your-secret")
//
//	// Direct messaging
//	p2.Listen(func(msg map[string]interface{}) { fmt.Println(msg) })
//	p1.Send("proj-xxx--postbox-2", "hello")
//
//	// Pub/Sub
//	p1.Subscribe("news", func(topic string, msg interface{}) { fmt.Println(topic, msg) })
//	p2.Publish("news", "CloudPostOffice is alive!")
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
	defaultPostbox *Postbox
	localhostRE    = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1)(:\d+)?`)
)

// NewPostbox creates a postbox handle. Automatically authenticates and connects
// to the MQTT broker on first use — no manual setup required.
//
// The first postbox created becomes the default for top-level
// Publish() / Subscribe() calls.
func NewPostbox(postboxID, postboxSecret string) (*Postbox, error) {
	if postboxID == "" || postboxSecret == "" {
		return nil, fmt.Errorf("NewPostbox() requires both a postboxID and a postboxSecret")
	}
	mu.Lock()
	baseURL := sdkBaseURL
	mu.Unlock()

	p := newPostbox(postboxID, postboxSecret, baseURL)

	mu.Lock()
	if defaultPostbox == nil {
		defaultPostbox = p
	}
	mu.Unlock()
	return p, nil
}

// NewDevice is a backward-compatible alias for NewPostbox.
func NewDevice(deviceID, deviceSecret string) (*Postbox, error) {
	return NewPostbox(deviceID, deviceSecret)
}

// Publish publishes a message to a named topic using the default postbox.
// Call NewPostbox() at least once before using this function.
func Publish(topicName string, message interface{}) error {
	mu.Lock()
	p := defaultPostbox
	mu.Unlock()
	if p == nil {
		return fmt.Errorf("call NewPostbox() before Publish()")
	}
	return p.Publish(topicName, message)
}

// Subscribe subscribes to a named topic using the default postbox.
// Call NewPostbox() at least once before using this function.
func Subscribe(topicName string, callback TopicHandler) error {
	mu.Lock()
	p := defaultPostbox
	mu.Unlock()
	if p == nil {
		return fmt.Errorf("call NewPostbox() before Subscribe()")
	}
	return p.Subscribe(topicName, callback)
}

// Configure overrides SDK-level options. Call before creating any postboxes.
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
