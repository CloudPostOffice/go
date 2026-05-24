# cloudpostoffice

Go SDK for [CloudPostOffice](https://cloudpostoffice.com) — super-simple messaging for AI agents, apps, and devices.

## Install

```bash
go get github.com/CloudPostOffice/go-sdk
```

## Quick start

Each app or device needs a unique **device ID** and a **secret key**. Create them from your [dashboard](https://cloudpostoffice.com/app). Two apps cannot connect with the same device ID at the same time — every participant needs its own credentials.

---

## Direct Messages

Send a message directly from one device to another.

```go
package main

import (
    "fmt"
    "os/signal"
    "syscall"
    "os"

    cpo "github.com/CloudPostOffice/go-sdk"
)

func main() {
    d1, _ := cpo.NewDevice("device-1", "your-secret")
    d2, _ := cpo.NewDevice("device-2", "your-secret")

    // device-2 listens for incoming messages
    d2.Listen(func(msg map[string]interface{}) {
        fmt.Println(msg) // map[from:device-1 msg:hello ts:1.23456789e+12]
    })

    // device-1 sends a message to device-2
    d1.Send("device-2", "hello")

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
}
```

The `Listen` callback receives a `map[string]interface{}` with `"from"` (sender device ID), `"msg"` (payload), and `"ts"` (server timestamp as float64).

---

## Pub/Sub

Any device can publish or subscribe to any topic in the same project. No need to pre-create topics — they work on the fly.

```go
package main

import (
    "fmt"
    "os"
    "os/signal"
    "syscall"

    cpo "github.com/CloudPostOffice/go-sdk"
)

func main() {
    d1, _ := cpo.NewDevice("device-1", "your-secret")
    d2, _ := cpo.NewDevice("device-2", "your-secret")

    // d1 subscribes to a topic
    d1.Subscribe("news", func(topic string, msg interface{}) {
        fmt.Println(topic, msg)
    })

    // d2 publishes to the same topic
    d2.Publish("news", "CloudPostOffice is alive!")

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
}
```

The `Subscribe` callback receives `(topicName string, message interface{})`.

---

## API

### `cpo.NewDevice(deviceID, deviceSecret string) (*Device, error)`

Creates a device handle. Automatically authenticates and connects to the MQTT broker on first use.

```go
d, err := cpo.NewDevice("my-device", "my-secret")
```

---

### `device.Send(to string, msg interface{}) error`

Sends a direct message to another device on the same account/project.

| Param | Type     | Description |
|-------|----------|-------------|
| `to`  | `string` | Target device ID |
| `msg` | `any`    | Message payload (any JSON-serialisable value) |

```go
err := d1.Send("device-2", "hello")
err := d1.Send("device-2", map[string]interface{}{"key": "value"})
```

---

### `device.Listen(callback MessageHandler) error`

Registers a callback for messages addressed to this device. May be called multiple times to add multiple handlers.

`MessageHandler` is `func(msg map[string]interface{})`.

```go
err := d.Listen(func(msg map[string]interface{}) {
    fmt.Printf("Message from %v: %v\n", msg["from"], msg["msg"])
})
```

---

### `device.Publish(topicName string, message interface{}) error`

Publishes a message to a named topic.

- Topic names must not contain `/`, `+`, `#`, or `--`.

```go
err := d.Publish("alerts", map[string]interface{}{"level": "warn", "text": "High temp"})
```

---

### `device.Subscribe(topicName string, callback TopicHandler) error`

Subscribes to a named topic. Callback is called whenever a message is published to that topic.

`TopicHandler` is `func(topicName string, msg interface{})`.

```go
err := d.Subscribe("alerts", func(topic string, msg interface{}) {
    fmt.Println(topic, msg)
})
```

---

### `device.Disconnect()`

Gracefully closes the MQTT connection.

```go
d.Disconnect()
```

---

### `cpo.Configure(cfg Config) error`

Override SDK-level options. Call before creating any devices.

```go
err := cpo.Configure(cpo.Config{BaseURL: "https://cloudpostoffice.com"})
```

---

### `cpo.Publish(topicName string, message interface{}) error`

Publishes a message to a named topic using the default device (the first one created with `NewDevice`).

---

### `cpo.Subscribe(topicName string, callback TopicHandler) error`

Subscribes to a named topic using the default device.

---

## Error Types

| Type | Description |
|------|-------------|
| `*AuthenticationError` | HTTP auth failed; has a `.Status int` field |
| `*ConnectionTimeoutError` | MQTT connection timed out |
| `*CloudPostOfficeError` | Base type for all SDK errors |

---

## Notes

- **Authentication tokens** are valid for 7 days. The SDK automatically refreshes the token when reconnecting.
- Topic names must not contain `/`, `+`, `#`, or `--`.
- Two devices cannot share the same device ID and secret at the same time within a project.

---

## Running Tests

### Unit tests (no credentials required)

```bash
go test ./...
```

### Integration tests

1. Copy `.env.test` and fill in your device credentials from the [dashboard](https://cloudpostoffice.com/app).
2. Run from the module root:

```bash
go run ./tests/run_all
```

Individual test scripts can also be run directly (useful for debugging):

```bash
# Terminal 1 — start the subscriber
go run ./tests/sub

# Terminal 2 — publish
go run ./tests/pub
```

```bash
# Terminal 1 — device2 listens
go run ./tests/device2

# Terminal 2 — device1 sends
go run ./tests/device1
```

```bash
# Security test
go run ./tests/unauth
```

---

## Links

- [Dashboard](https://cloudpostoffice.com/app)
- [Documentation](https://cloudpostoffice.com/docs)
- [Issues](https://github.com/CloudPostOffice/go/issues)
- Email: [hi@cloudpostoffice.com](mailto:hi@cloudpostoffice.com)
