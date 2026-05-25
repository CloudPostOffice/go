# cloudpostoffice

Go SDK for [CloudPostOffice](https://cloudpostoffice.com) — super-simple messaging for AI agents, apps, and IoT devices.

## Install

```bash
go get github.com/CloudPostOffice/go
```

## Quick start

Each app or device needs a unique **postbox ID** and a **secret key**. Create them from your [dashboard](https://cloudpostoffice.com/app). Two clients cannot connect with the same postbox ID at the same time — every participant needs its own credentials.

---

## Direct Messages

Send a message directly from one postbox to another.

```go
package main

import (
    "fmt"
    "os/signal"
    "syscall"
    "os"

    cpo "github.com/CloudPostOffice/go"
)

func main() {
    p1, _ := cpo.NewPostbox("proj-xxx--postbox-1", "your-secret")
    p2, _ := cpo.NewPostbox("proj-xxx--postbox-2", "your-secret")

    // postbox-2 listens for incoming messages
    p2.Listen(func(msg map[string]interface{}) {
        fmt.Println(msg) // map[from:proj-xxx--postbox-1 msg:hello ts:1.23456789e+12]
    })

    // postbox-1 sends a message to postbox-2
    p1.Send("proj-xxx--postbox-2", "hello")

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
}
```

The `Listen` callback receives a `map[string]interface{}` with `"from"` (sender postbox ID), `"msg"` (payload), and `"ts"` (server timestamp as float64).

---

## Pub/Sub

Any postbox can publish or subscribe to any topic in the same project. No need to pre-create topics — they work on the fly.

```go
package main

import (
    "fmt"
    "os"
    "os/signal"
    "syscall"

    cpo "github.com/CloudPostOffice/go"
)

func main() {
    p1, _ := cpo.NewPostbox("proj-xxx--postbox-1", "your-secret")
    p2, _ := cpo.NewPostbox("proj-xxx--postbox-2", "your-secret")

    // p1 subscribes to a topic
    p1.Subscribe("news", func(topic string, msg interface{}) {
        fmt.Println(topic, msg)
    })

    // p2 publishes to the same topic
    p2.Publish("news", "CloudPostOffice is alive!")

    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit
}
```

The `Subscribe` callback receives `(topicName string, message interface{})`.

---

## API

### `cpo.NewPostbox(postboxID, postboxSecret string) (*Postbox, error)`

Creates a postbox handle. Automatically authenticates and connects to the MQTT broker on first use.

```go
p, err := cpo.NewPostbox("proj-xxx--postbox-1", "my-secret")
```

---

### `postbox.Send(to string, msg interface{}) error`

Sends a direct message to another postbox on the same account/project.

| Param | Type     | Description |
|-------|----------|-------------|
| `to`  | `string` | Target postbox ID |
| `msg` | `any`    | Message payload (any JSON-serialisable value) |

```go
err := p1.Send("proj-xxx--postbox-2", "hello")
```

---

### `postbox.Listen(callback MessageHandler) error`

Registers a callback for messages addressed to this postbox. May be called multiple times to add multiple handlers.

`MessageHandler` is `func(msg map[string]interface{})`.

```go
err := p.Listen(func(msg map[string]interface{}) {
    fmt.Printf("Message from %v: %v\n", msg["from"], msg["msg"])
})
```

---

### `postbox.Publish(topicName string, message interface{}) error`

Publishes a message to a named topic.

- Topic names must not contain `/`, `+`, `#`, or `--`.

```go
err := p.Publish("alerts", map[string]interface{}{"level": "warn", "text": "High temp"})
```

---

### `postbox.Subscribe(topicName string, callback TopicHandler) error`

Subscribes to a named topic. Callback is called whenever a message is published to that topic.

`TopicHandler` is `func(topicName string, msg interface{})`.

```go
err := p.Subscribe("alerts", func(topic string, msg interface{}) {
    fmt.Println(topic, msg)
})
```

---

### `postbox.Disconnect()`

Gracefully closes the MQTT connection.

```go
p.Disconnect()
```

---

### `cpo.Configure(cfg Config) error`

Override SDK-level options. Call before creating any postboxes.

```go
err := cpo.Configure(cpo.Config{BaseURL: "https://cloudpostoffice.com"})
```

---

### `cpo.Publish(topicName string, message interface{}) error`

Publishes a message to a named topic using the default postbox (the first one created with `NewPostbox`).

---

### `cpo.Subscribe(topicName string, callback TopicHandler) error`

Subscribes to a named topic using the default postbox.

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
- Two clients cannot share the same postbox ID and secret at the same time within a project.

---

## Running Tests

### Unit tests (no credentials required)

```bash
go test ./...
```

### Integration tests

1. Fill in `.env.test` at the repo root with your postbox credentials from the [dashboard](https://cloudpostoffice.com/app).
2. Run from the module root:

```bash
go run ./tests/run_all
```

Individual test scripts can also be run directly:

```bash
# Terminal 1 — start the subscriber
go run ./tests/sub

# Terminal 2 — publish
go run ./tests/pub
```

```bash
# Terminal 1 — postbox2 listens
go run ./tests/postbox2

# Terminal 2 — postbox1 sends
go run ./tests/postbox1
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
