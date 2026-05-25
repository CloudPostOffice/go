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

// MessageHandler is a callback for direct postbox messages.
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

// Postbox is a handle for a single CloudPostOffice postbox.
//
// Authenticates automatically on first use and maintains a persistent MQTT
// connection with automatic reconnection and token refresh.
type Postbox struct {
	id      string
	secret  string
	baseURL string

	mu                    sync.Mutex
	mqttClient            mqtt.Client
	auth                  *authResponse
	accountRef            string
	projectID             string
	subscriptions         []subscription
	intentionalDisconnect bool

	connStarted bool
	connReady   chan struct{}
	connErr     error
}

// Device is a backward-compatible alias for Postbox.
type Device = Postbox

func newPostbox(id, secret, baseURL string) *Postbox {
	return &Postbox{
		id:        id,
		secret:    secret,
		baseURL:   strings.TrimRight(baseURL, "/"),
		connReady: make(chan struct{}),
	}
}

// newDevice is a backward-compatible alias for newPostbox.
func newDevice(id, secret, baseURL string) *Postbox {
	return newPostbox(id, secret, baseURL)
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
func (p *Postbox) validateTopicName(name string) error {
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

// Send sends a direct message to another postbox on the same account/project.
// msg can be any JSON-serialisable value.
func (p *Postbox) Send(to string, msg interface{}) error {
	if to == "" {
		return fmt.Errorf(`Send() requires a non-empty "to" postbox ID`)
	}
	if err := p.ensureConnected(); err != nil {
		return err
	}
	topic := p.buildTopic("postboxes/" + to)
	payload, err := json.Marshal(map[string]interface{}{
		"from": p.id,
		"msg":  msg,
		"ts":   time.Now().UnixMilli(),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}
	return p.mqttPublish(topic, string(payload))
}

// Listen registers a callback for messages addressed to this postbox.
// The callback receives a map with "from", "msg", and "ts" keys.
// May be called multiple times to add multiple handlers.
func (p *Postbox) Listen(callback MessageHandler) error {
	if err := p.ensureConnected(); err != nil {
		return err
	}
	topic := p.buildTopic("postboxes/" + p.id)
	return p.mqttSubscribe(topic, func(msg interface{}) {
		if m, ok := msg.(map[string]interface{}); ok {
			callback(m)
		}
	})
}

// Publish publishes a message to a named topic.
// Topic names must not contain "/", "+", "#", or "--".
func (p *Postbox) Publish(topicName string, message interface{}) error {
	if err := p.validateTopicName(topicName); err != nil {
		return err
	}
	if err := p.ensureConnected(); err != nil {
		return err
	}
	topic := p.buildTopic("topic/" + topicName)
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
	return p.mqttPublish(topic, payload)
}

// Subscribe subscribes to a named topic.
// The callback receives (topicName, message).
// May be called multiple times to add multiple handlers.
func (p *Postbox) Subscribe(topicName string, callback TopicHandler) error {
	if err := p.validateTopicName(topicName); err != nil {
		return err
	}
	if err := p.ensureConnected(); err != nil {
		return err
	}
	topic := p.buildTopic("topic/" + topicName)
	return p.mqttSubscribe(topic, func(msg interface{}) {
		callback(topicName, msg)
	})
}

// Disconnect gracefully closes the MQTT connection.
func (p *Postbox) Disconnect() {
	p.mu.Lock()
	p.intentionalDisconnect = true
	client := p.mqttClient
	p.mu.Unlock()
	if client != nil {
		client.Disconnect(250)
	}
}

// ── Internals ──────────────────────────────────────────────────────────────────

func (p *Postbox) ensureConnected() error {
	p.mu.Lock()
	if !p.connStarted {
		p.connStarted = true
		go p.doConnect()
	}
	ready := p.connReady
	p.mu.Unlock()

	select {
	case <-ready:
	case <-time.After(connTimeout):
		return newConnectionTimeoutError(p.id)
	}

	p.mu.Lock()
	err := p.connErr
	p.mu.Unlock()
	return err
}

func (p *Postbox) doConnect() {
	auth, err := p.authenticate()
	if err != nil {
		p.mu.Lock()
		p.connErr = err
		p.mu.Unlock()
		close(p.connReady)
		return
	}

	accountRef, projectID, err := parseClientID(auth.ClientID)
	if err != nil {
		p.mu.Lock()
		p.connErr = err
		p.mu.Unlock()
		close(p.connReady)
		return
	}

	p.mu.Lock()
	p.auth = auth
	p.accountRef = accountRef
	p.projectID = projectID
	p.mu.Unlock()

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

	opts.SetCredentialsProvider(func() (string, string) {
		p.mu.Lock()
		client := p.mqttClient
		currentAuth := p.auth
		p.mu.Unlock()

		if client != nil {
			if newAuth, authErr := p.authenticate(); authErr == nil {
				p.mu.Lock()
				p.auth = newAuth
				p.mu.Unlock()
				return p.id, newAuth.Token
			}
		}
		if currentAuth != nil {
			return p.id, currentAuth.Token
		}
		return p.id, ""
	})

	opts.SetOnConnectHandler(func(c mqtt.Client) {
		p.mu.Lock()
		subs := make([]subscription, len(p.subscriptions))
		copy(subs, p.subscriptions)
		p.mu.Unlock()
		for _, sub := range subs {
			c.Subscribe(sub.topicFilter, 1, nil) //nolint:errcheck
		}
	})

	opts.SetConnectionLostHandler(func(_ mqtt.Client, connErr error) {
		p.mu.Lock()
		intentional := p.intentionalDisconnect
		p.mu.Unlock()
		if !intentional {
			log.Printf("[cloudpostoffice] connection lost: %v; reconnecting...", connErr)
		}
	})

	opts.SetDefaultPublishHandler(func(_ mqtt.Client, m mqtt.Message) {
		p.dispatch(m)
	})

	client := mqtt.NewClient(opts)
	token := client.Connect()
	if !token.WaitTimeout(connTimeout) {
		p.mu.Lock()
		p.connErr = newConnectionTimeoutError(p.id)
		p.mu.Unlock()
		close(p.connReady)
		return
	}
	if connectErr := token.Error(); connectErr != nil {
		p.mu.Lock()
		p.connErr = connectErr
		p.mu.Unlock()
		close(p.connReady)
		return
	}

	p.mu.Lock()
	p.mqttClient = client
	p.mu.Unlock()
	close(p.connReady)
}

func (p *Postbox) authenticate() (*authResponse, error) {
	bodyBytes, err := json.Marshal(map[string]string{
		"postboxId":     p.id,
		"postboxSecret": p.secret,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal auth request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, p.baseURL+"/api/authenticate", bytes.NewReader(bodyBytes))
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

func (p *Postbox) dispatch(m mqtt.Message) {
	incomingTopic := m.Topic()
	var payload interface{}
	if err := json.Unmarshal(m.Payload(), &payload); err != nil {
		payload = string(m.Payload())
	}

	p.mu.Lock()
	subs := make([]subscription, len(p.subscriptions))
	copy(subs, p.subscriptions)
	p.mu.Unlock()

	for _, sub := range subs {
		if sub.topicFilter == incomingTopic {
			sub.callback(payload)
		}
	}
}

func (p *Postbox) buildTopic(subtopic string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.accountRef + "/" + p.projectID + "/" + subtopic
}

func (p *Postbox) mqttPublish(topic, payload string) error {
	p.mu.Lock()
	client := p.mqttClient
	p.mu.Unlock()
	if client == nil {
		return fmt.Errorf("not connected to MQTT broker")
	}
	token := client.Publish(topic, 1, false, payload)
	token.Wait()
	return token.Error()
}

func (p *Postbox) mqttSubscribe(topicFilter string, callback func(interface{})) error {
	p.mu.Lock()
	p.subscriptions = append(p.subscriptions, subscription{topicFilter, callback})
	client := p.mqttClient
	p.mu.Unlock()

	if client != nil {
		token := client.Subscribe(topicFilter, 1, nil)
		token.Wait()
		return token.Error()
	}
	return nil
}
