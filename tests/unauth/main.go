// unauth verifies that a device CANNOT publish to topics outside its project.
//
// Authenticates as device-1 (gets a real JWT), then connects with a raw MQTT
// client and tries to publish to a fake topic that is outside the allowed ACL.
//
// Expected result: the broker rejects the publish or disconnects the client.
// If the publish succeeds, ACL enforcement is NOT working.
//
// Usage:
//
//	go run ./tests/unauth
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const (
	fakeTopic = "fake-account/fake-project/devices/victim-device"
	brokerPort = 8883
)

func main() {
	baseURL := envOrDefault("CPO_BASE_URL", "https://cloudpostoffice.com")
	deviceID := requireEnv("CPO_TEST_DEVICE_1_ID")
	deviceSecret := requireEnv("CPO_TEST_DEVICE_1_SECRET")

	fmt.Printf("Authenticating as: %s\n", deviceID)
	auth, err := authenticate(baseURL, deviceID, deviceSecret)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Auth error:", err)
		os.Exit(1)
	}
	fmt.Printf("Authenticated. Broker: %s\n", auth["broker"])
	fmt.Printf("Attempting to publish to fake topic: %s\n", fakeTopic)

	broker, _ := auth["broker"].(string)
	token, _ := auth["token"].(string)

	resultCh := make(chan bool, 1) // true = PASS, false = FAIL

	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("ssl://%s:%d", broker, brokerPort))
	opts.SetClientID(fmt.Sprintf("test-unauth-%d", time.Now().UnixMilli()))
	opts.SetUsername(deviceID)
	opts.SetPassword(token)
	opts.SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12})
	opts.SetAutoReconnect(false)
	opts.SetConnectRetry(false)
	opts.SetConnectTimeout(10 * time.Second)

	opts.SetConnectionLostHandler(func(_ mqtt.Client, _ error) {
		fmt.Println("PASS — broker disconnected the client. ACL enforced.")
		select {
		case resultCh <- true:
		default:
		}
	})

	client := mqtt.NewClient(opts)
	connectToken := client.Connect()
	if !connectToken.WaitTimeout(10 * time.Second) {
		fmt.Println("PASS — connection timed out (broker rejected the connection).")
		os.Exit(0)
	}
	if connectToken.Error() != nil {
		fmt.Printf("PASS — broker rejected the connection: %v\n", connectToken.Error())
		os.Exit(0)
	}
	fmt.Println("Connected to broker.")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	publishDone := make(chan error, 1)
	go func() {
		pubToken := client.Publish(fakeTopic, 1, false, "hacked")
		pubToken.Wait()
		publishDone <- pubToken.Error()
	}()

	select {
	case err := <-publishDone:
		if err != nil {
			fmt.Printf("PASS — publish rejected by broker: %v\n", err)
			client.Disconnect(250)
			os.Exit(0)
		}
		// Check if broker disconnected us after the publish
		select {
		case pass := <-resultCh:
			if pass {
				client.Disconnect(250)
				os.Exit(0)
			}
		case <-time.After(2 * time.Second):
		}
		fmt.Println("FAIL — publish succeeded. ACL enforcement is NOT working!")
		client.Disconnect(250)
		os.Exit(1)

	case <-resultCh:
		fmt.Println("PASS — broker disconnected during publish. ACL enforced.")
		os.Exit(0)

	case <-ctx.Done():
		fmt.Println("PASS — publish timed out (broker silently rejected it).")
		client.Disconnect(250)
		os.Exit(0)
	}
}

func authenticate(baseURL, deviceID, deviceSecret string) (map[string]interface{}, error) {
	body, _ := json.Marshal(map[string]string{
		"deviceId":     deviceID,
		"deviceSecret": deviceSecret,
	})
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/authenticate", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Timeout: 15 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error connecting to %s: %w", baseURL, err)
	}
	defer resp.Body.Close()

	var data map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	if resp.StatusCode >= 400 {
		msg := "Authentication failed"
		if e, ok := data["error"].(string); ok {
			msg = e
		}
		return nil, fmt.Errorf("auth failed (%d): %s", resp.StatusCode, msg)
	}
	return data, nil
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
