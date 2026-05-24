package cloudpostoffice

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const (
	brokerPort  = 8883
	connTimeout = 15 * time.Second
	backoffInit = 1 * time.Second
	backoffMax  = 60 * time.Second
)

// MessageHandler is a callback for direct device messages.
// The map contains "from" (string), "msg" (any), and "ts" (float64).
type MessageHandler func(msg map[string]interface{})

// TopicHandler is a callback for pub/sub topic messages.
// topicName is the user-facing name (without the internal prefix).
type TopicHandler func(topicName string, msg interface{})

type subscription struct {
	topicFilter string
	callback    func(interface{})
}

type authResponse struct {
	Token    string `json:"token"`
	Broker   string `json:"broker"`
	ClientID string `json:"clientId"`
}

// Device is a handle for a single CloudPostOffice device.
//
// Authenticates automatically on first use and maintains a persistent MQTT
// connection with automatic reconnection and token refresh.
type Device struct {
	id      string
	secret  string
	baseURL string

	mu            sync.Mutex
	mqttClient    mqtt.Client
	auth          *authResponse
	accountRef    string
	projectID     string
	subscriptions []subscription
	intentionalDisconnect bool

	// connReady is closed once the first MQTT connection is established
	// (or when a fatal connection error occurs).
	connStarted bool
	connReady   chan struct{}
	connErr     error
}

func newDevice(id, secret, baseURL string) *Device {
	return &Device{
		id:        id,
		secret:    secret,
		baseURL:   strings.TrimRight(baseURL, "/"),
		connReady: make(chan struct{}),
	}
}

// parseClientID splits "accountRef:projectId:..." into accountRef and projectID.
func parseClientID(clientID string) (accountRef, projectID string, err error) {
	parts := strings.SplitN(clientID, ":", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid clientId format %q: expected accountRef:projectId:...", clientID)
	}
	return parts[0], parts[1], nil
}

// validateTopicName checks that name doesn't contain reserved MQTT characters.
func (d *Device) validateTopicName(name string) error {
	if name == "" {
		return fmt.Errorf("topic name must be a non-empty string")
	}
	for _, ch := range []string{"/", "+", "#"} {
		if strings.Contains(name, ch) {
			return fmt.Errorf("topic name must not contain %q: %q", ch, name)
		}
	}
	if strings.Contains(name, "--") {
		return fmt.Errorf(`topic name must not contain "--": %q`, name)
	}
	return nil
}

// Send sends a direct message to another device on the same account/project.
// msg can be any JSON-serialisable value.
func (d *Device) Send(to string, msg interface{}) error {
	if to == "" {
		return fmt.Errorf(`Send() requires a non-empty "to" device ID`)
	}
	if err := d.ensureConnected(); err != nil {
		return err
	}
	topic := d.buildTopic("devices/" + to)
	payload, err := json.Marshal(map[string]interface{}{
		"from": d.id,
		"msg":  msg,
		"ts":   time.Now().UnixMilli(),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}
	return d.mqttPublish(topic, string(payload))
}

// Listen registers a callback for messages addressed to this device.
// The callback receives a map with "from", "msg", and "ts" keys.
// May be called multiple times to add multiple handlers.
func (d *Device) Listen(callback MessageHandler) error {
	if err := d.ensureConnected(); err != nil {
		return err
	}
	topic := d.buildTopic("devices/" + d.id)
	return d.mqttSubscribe(topic, func(msg interface{}) {
		if m, ok := msg.(map[string]interface{}); ok {
			callback(m)
		}
	})
}

// Publish publishes a message to a named topic.
// Topic names must not contain "/", "+", "#", or "--".
func (d *Device) Publish(topicName string, message interface{}) error {
	if err := d.validateTopicName(topicName); err != nil {
		return err
	}
	if err := d.ensureConnected(); err != nil {
		return err
	}
	topic := d.buildTopic("topic/" + topicName)
	var payload string
	if s, ok := message.(string); ok {
		payload = s
	} else {
		b, err := json.Marshal(message)
		if err != nil {
			return fmt.Errorf("failed to marshal message: %w", err)
		}
		payload = string(b)
	}
	return d.mqttPublish(topic, payload)
}

// Subscribe subscribes to a named topic.
// The callback receives (topicName, message).
// May be called multiple times to add multiple handlers.
func (d *Device) Subscribe(topicName string, callback TopicHandler) error {
	if err := d.validateTopicName(topicName); err != nil {
		return err
	}
	if err := d.ensureConnected(); err != nil {
		return err
	}
	topic := d.buildTopic("topic/" + topicName)
	return d.mqttSubscribe(topic, func(msg interface{}) {
		callback(topicName, msg)
	})
}

// Disconnect gracefully closes the MQTT connection.
func (d *Device) Disconnect() {
	d.mu.Lock()
	d.intentionalDisconnect = true
	client := d.mqttClient
	d.mu.Unlock()
	if client != nil {
		client.Disconnect(250)
	}
}

// ── Internals ──────────────────────────────────────────────────────────────────

func (d *Device) ensureConnected() error {
	d.mu.Lock()
	if !d.connStarted {
		d.connStarted = true
		go d.doConnect()
	}
	ready := d.connReady
	d.mu.Unlock()

	select {
	case <-ready:
	case <-time.After(connTimeout):
		return newConnectionTimeoutError(d.id)
	}

	d.mu.Lock()
	err := d.connErr
	d.mu.Unlock()
	return err
}

func (d *Device) doConnect() {
	auth, err := d.authenticate()
	if err != nil {
		d.mu.Lock()
		d.connErr = err
		d.mu.Unlock()
		close(d.connReady)
		return
	}

	accountRef, projectID, err := parseClientID(auth.ClientID)
	if err != nil {
		d.mu.Lock()
		d.connErr = err
		d.mu.Unlock()
		close(d.connReady)
		return
	}

	d.mu.Lock()
	d.auth = auth
	d.accountRef = accountRef
	d.projectID = projectID
	d.mu.Unlock()

	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("ssl://%s:%d", auth.Broker, brokerPort))
	opts.SetClientID(auth.ClientID)
	opts.SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12})
	opts.SetCleanSession(false)
	opts.SetAutoReconnect(true)
	opts.SetConnectRetryInterval(backoffInit)
	opts.SetMaxReconnectInterval(backoffMax)
	opts.SetConnectTimeout(connTimeout)
	opts.SetKeepAlive(30 * time.Second)

	// CredentialsProvider is called before every MQTT connect attempt.
	// For the initial connection, d.mqttClient is nil — return the stored token.
	// For reconnects (d.mqttClient is set), refresh the token in case it expired.
	opts.SetCredentialsProvider(func() (string, string) {
		d.mu.Lock()
		client := d.mqttClient
		currentAuth := d.auth
		d.mu.Unlock()

		if client != nil {
			// Reconnecting — attempt a token refresh.
			if newAuth, authErr := d.authenticate(); authErr == nil {
				d.mu.Lock()
				d.auth = newAuth
				d.mu.Unlock()
				return d.id, newAuth.Token
			}
		}
		// Initial connection or token refresh failed — use the stored token.
		if currentAuth != nil {
			return d.id, currentAuth.Token
		}
		return d.id, ""
	})

	// Re-subscribe all registered topics on every (re)connect.
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		d.mu.Lock()
		subs := make([]subscription, len(d.subscriptions))
		copy(subs, d.subscriptions)
		d.mu.Unlock()
		for _, sub := range subs {
			c.Subscribe(sub.topicFilter, 1, nil) //nolint:errcheck
		}
	})

	opts.SetConnectionLostHandler(func(_ mqtt.Client, connErr error) {
		d.mu.Lock()
		intentional := d.intentionalDisconnect
		d.mu.Unlock()
		if !intentional {
			log.Printf("[cloudpostoffice] connection lost: %v; reconnecting...", connErr)
		}
	})

	// All incoming messages are routed through dispatch().
	opts.SetDefaultPublishHandler(func(_ mqtt.Client, m mqtt.Message) {
		d.dispatch(m)
	})

	client := mqtt.NewClient(opts)
	token := client.Connect()
	if !token.WaitTimeout(connTimeout) {
		d.mu.Lock()
		d.connErr = newConnectionTimeoutError(d.id)
		d.mu.Unlock()
		close(d.connReady)
		return
	}
	if connectErr := token.Error(); connectErr != nil {
		d.mu.Lock()
		d.connErr = connectErr
		d.mu.Unlock()
		close(d.connReady)
		return
	}

	// Store the client before closing connReady so callers see it immediately.
	d.mu.Lock()
	d.mqttClient = client
	d.mu.Unlock()
	close(d.connReady)
}

func (d *Device) authenticate() (*authResponse, error) {
	bodyBytes, err := json.Marshal(map[string]string{
		"deviceId":     d.id,
		"deviceSecret": d.secret,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal auth request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, d.baseURL+"/api/authenticate", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Timeout: 15 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error during authentication: %w", err)
	}
	defer resp.Body.Close()

	var raw map[string]interface{}
	if decodeErr := json.NewDecoder(resp.Body).Decode(&raw); decodeErr != nil {
		if resp.StatusCode >= 400 {
			return nil, newAuthError(fmt.Sprintf("Authentication failed (HTTP %d)", resp.StatusCode), resp.StatusCode)
		}
		return nil, fmt.Errorf("failed to decode auth response: %w", decodeErr)
	}

	if resp.StatusCode >= 400 {
		msg := "Authentication failed"
		if e, ok := raw["error"].(string); ok && e != "" {
			msg = e
		}
		return nil, newAuthError(msg, resp.StatusCode)
	}

	auth := &authResponse{}
	auth.Token, _ = raw["token"].(string)
	auth.Broker, _ = raw["broker"].(string)
	auth.ClientID, _ = raw["clientId"].(string)
	return auth, nil
}

func (d *Device) dispatch(m mqtt.Message) {
	incomingTopic := m.Topic()
	var payload interface{}
	if err := json.Unmarshal(m.Payload(), &payload); err != nil {
		payload = string(m.Payload())
	}

	d.mu.Lock()
	subs := make([]subscription, len(d.subscriptions))
	copy(subs, d.subscriptions)
	d.mu.Unlock()

	for _, sub := range subs {
		if sub.topicFilter == incomingTopic {
			sub.callback(payload)
		}
	}
}

func (d *Device) buildTopic(subtopic string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.accountRef + "/" + d.projectID + "/" + subtopic
}

func (d *Device) mqttPublish(topic, payload string) error {
	d.mu.Lock()
	client := d.mqttClient
	d.mu.Unlock()
	if client == nil {
		return fmt.Errorf("not connected to MQTT broker")
	}
	token := client.Publish(topic, 1, false, payload)
	token.Wait()
	return token.Error()
}

func (d *Device) mqttSubscribe(topicFilter string, callback func(interface{})) error {
	d.mu.Lock()
	d.subscriptions = append(d.subscriptions, subscription{topicFilter, callback})
	client := d.mqttClient
	d.mu.Unlock()

	if client != nil {
		token := client.Subscribe(topicFilter, 1, nil)
		token.Wait()
		return token.Error()
	}
	return nil
}
