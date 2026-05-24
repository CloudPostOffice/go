// run_all is the integration test runner for the CloudPostOffice Go SDK.
//
// It mirrors the Node.js test/run-all.js and Python tests/run_all.py structure:
// spawns child processes (via `go run`) and checks their output for expected
// signals, then reports pass/fail.
//
// Setup:
//  1. Copy .env.test at the module root and fill in your credentials.
//  2. Run from the module root: go run ./tests/run_all
//
// Environment variables (loaded from .env.test):
//
//	CPO_BASE_URL
//	CPO_TEST_DEVICE_1_ID
//	CPO_TEST_DEVICE_1_SECRET
//	CPO_TEST_DEVICE_2_ID
//	CPO_TEST_DEVICE_2_SECRET
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	passed int
	failed int
)

func section(title string) {
	fmt.Printf("\n%s\n%s\n", title, strings.Repeat("-", len(title)))
}

func passTest(label string) {
	fmt.Printf("  PASS  %s\n", label)
	passed++
}

func failTest(label, reason string) {
	fmt.Printf("  FAIL  %s\n", label)
	if reason != "" {
		for _, line := range strings.Split(reason, "\n") {
			fmt.Printf("        %s\n", line)
		}
	}
	failed++
}

// moduleRoot finds the go.mod directory by walking up from this source file.
func moduleRoot() string {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	dir := filepath.Dir(filename)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

// loadEnvFile reads KEY=VALUE lines from path and sets missing env vars.
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if key != "" && val != "" && os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

// goRun returns an *exec.Cmd that runs `go run <pkgPath>` with inherited env.
func goRun(root, pkgPath string) *exec.Cmd {
	cmd := exec.Command("go", "run", pkgPath)
	cmd.Dir = root
	cmd.Env = os.Environ()
	return cmd
}

// spawnAndWaitFor starts cmd and blocks until readySignal appears in its
// combined output (or timeout elapses, which returns an error).
// Returns the running process and a live shared buffer of its output.
func spawnAndWaitFor(cmd *exec.Cmd, readySignal string, timeout time.Duration) (*exec.Cmd, *safeBuffer, error) {
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("stdout pipe: %w", err)
	}
	cmd.Stderr = cmd.Stdout // merge stderr into stdout pipe

	// For merged output, use a single combined pipe via StderrPipe workaround:
	// Actually, rebuild — use CombinedOutput pattern with goroutine.
	// Re-create the cmd to use a combined pipe approach.
	_ = pipe
	cmd.Stdout = nil
	cmd.Stderr = nil

	buf := &safeBuffer{}
	ready := make(chan struct{}, 1)

	pr, pw, _ := os.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return nil, nil, fmt.Errorf("failed to start process: %w", err)
	}
	pw.Close()

	go func() {
		scanner := bufio.NewScanner(pr)
		for scanner.Scan() {
			line := scanner.Text()
			buf.append(line + "\n")
			if strings.Contains(line, readySignal) {
				select {
				case ready <- struct{}{}:
				default:
				}
			}
		}
		pr.Close()
		// EOF — process exited; unblock caller if still waiting
		select {
		case ready <- struct{}{}:
		default:
		}
	}()

	select {
	case <-ready:
		if !strings.Contains(buf.string(), readySignal) {
			cmd.Process.Kill()
			return nil, buf, fmt.Errorf("process exited before signal %q\n%s", readySignal, buf.string())
		}
		return cmd, buf, nil
	case <-time.After(timeout):
		cmd.Process.Kill()
		return nil, buf, fmt.Errorf("timed out after %v waiting for %q\n%s", timeout, readySignal, buf.string())
	}
}

// spawnAndWaitExit runs cmd to completion and returns (exitCode, output).
func spawnAndWaitExit(cmd *exec.Cmd, timeout time.Duration) (int, string, error) {
	pr, pw, _ := os.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return -1, "", fmt.Errorf("failed to start process: %w", err)
	}
	pw.Close()

	var outBuf strings.Builder
	doneCh := make(chan struct{})
	go func() {
		io.Copy(&outBuf, pr) //nolint:errcheck
		pr.Close()
		close(doneCh)
	}()

	exitCh := make(chan int, 1)
	go func() {
		if err := cmd.Wait(); err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCh <- exitErr.ExitCode()
				return
			}
			exitCh <- -1
			return
		}
		exitCh <- 0
	}()

	select {
	case code := <-exitCh:
		<-doneCh
		return code, outBuf.String(), nil
	case <-time.After(timeout):
		cmd.Process.Kill()
		<-doneCh
		return -1, outBuf.String(), fmt.Errorf("process timed out after %v", timeout)
	}
}

// pollUntil polls buf every 500 ms until one of the signals appears or the
// timeout elapses.  Returns true if a signal was found, false on timeout.
func pollUntil(buf *safeBuffer, timeout time.Duration, signals ...string) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		s := buf.string()
		for _, sig := range signals {
			if strings.Contains(s, sig) {
				return true
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

// ── Test suites ────────────────────────────────────────────────────────────────

func testPubSub(root string) {
	section("Pub / Sub (topic bus)")

	subCmd, subBuf, err := spawnAndWaitFor(
		goRun(root, "./tests/sub"),
		"Subscribed to topic",
		20*time.Second,
	)
	if err != nil {
		failTest("sub — subscribe", err.Error())
		return
	}
	defer subCmd.Process.Kill()

	code, pubOut, err := spawnAndWaitExit(goRun(root, "./tests/pub"), 20*time.Second)
	if err != nil || code != 0 {
		reason := pubOut
		if err != nil {
			reason = err.Error() + "\n" + pubOut
		}
		failTest("pub — publish", strings.TrimSpace(reason))
		return
	}
	passTest("pub — published successfully")

	// Poll up to 15 s — handles cases where the subscriber reconnects after
	// a transient broker-side EOF before the message is delivered.
	if pollUntil(subBuf, 15*time.Second, "news", "topic-news") {
		passTest("sub — received message on correct topic")
	} else {
		failTest("sub — message not received", strings.TrimSpace(subBuf.string()))
	}
}

func testDeviceSendReceive(root string) {
	section("Device send / listen")

	d2Cmd, d2Buf, err := spawnAndWaitFor(
		goRun(root, "./tests/device2"),
		"Device 2 listening",
		20*time.Second,
	)
	if err != nil {
		failTest("device2 — listen", err.Error())
		return
	}
	defer d2Cmd.Process.Kill()

	code, d1Out, err := spawnAndWaitExit(goRun(root, "./tests/device1"), 20*time.Second)
	if err == nil && code == 0 && strings.Contains(d1Out, "Message sent") {
		passTest("device1 — message sent")
	} else {
		reason := d1Out
		if err != nil {
			reason = err.Error() + "\n" + d1Out
		}
		failTest("device1 — send failed", strings.TrimSpace(reason))
	}

	// Poll up to 15 s — device2 may be mid-reconnect when device1 sends;
	// with a persistent MQTT session (CleanSession=false) the broker queues
	// the QoS-1 message and delivers it once device2 reconnects.
	if pollUntil(d2Buf, 15*time.Second, "Received", "Hello") {
		passTest("device2 — message received")
	} else {
		failTest("device2 — message not received", strings.TrimSpace(d2Buf.string()))
	}
}

func testUnauthPublish(root string) {
	section("Security — unauthorized cross-project publish")

	code, output, err := spawnAndWaitExit(goRun(root, "./tests/unauth"), 25*time.Second)
	if err != nil {
		failTest("unauth — timeout", err.Error())
		return
	}
	if code == 0 && strings.Contains(output, "PASS") {
		passTest("unauth — broker rejected unauthorized publish")
	} else {
		failTest("unauth — unauthorized publish was NOT rejected", strings.TrimSpace(output))
	}
}

// ── Main ───────────────────────────────────────────────────────────────────────

func main() {
	root := moduleRoot()
	loadEnvFile(filepath.Join(root, ".env.test"))

	required := []string{
		"CPO_BASE_URL",
		"CPO_TEST_DEVICE_1_ID",
		"CPO_TEST_DEVICE_1_SECRET",
		"CPO_TEST_DEVICE_2_ID",
		"CPO_TEST_DEVICE_2_SECRET",
	}
	var missing []string
	for _, k := range required {
		if os.Getenv(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "Missing env vars in .env.test: %s\n", strings.Join(missing, ", "))
		os.Exit(1)
	}

	fmt.Println("CloudPostOffice Go SDK — Integration Tests")
	fmt.Printf("Base URL  : %s\n", os.Getenv("CPO_BASE_URL"))
	fmt.Printf("Device 1  : %s\n", os.Getenv("CPO_TEST_DEVICE_1_ID"))
	fmt.Printf("Device 2  : %s\n", os.Getenv("CPO_TEST_DEVICE_2_ID"))

	testPubSub(root)
	testDeviceSendReceive(root)
	testUnauthPublish(root)

	fmt.Printf("\nPassed: %d   Failed: %d\n\n", passed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// ── safeBuffer ────────────────────────────────────────────────────────────────

type safeBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *safeBuffer) append(s string) {
	b.mu.Lock()
	b.buf.WriteString(s)
	b.mu.Unlock()
}

func (b *safeBuffer) string() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
