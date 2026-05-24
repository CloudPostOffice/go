package cloudpostoffice

import (
	"testing"
)

// ── validateTopicName ─────────────────────────────────────────────────────────

func TestValidateTopicName_Valid(t *testing.T) {
	d := &Device{}
	validNames := []string{"news", "topic-abc", "sensor1", "hello_world", "a", "abc123"}
	for _, name := range validNames {
		if err := d.validateTopicName(name); err != nil {
			t.Errorf("validateTopicName(%q): expected valid, got error: %v", name, err)
		}
	}
}

func TestValidateTopicName_Empty(t *testing.T) {
	d := &Device{}
	if err := d.validateTopicName(""); err == nil {
		t.Error("validateTopicName empty string: expected error, got nil")
	}
}

func TestValidateTopicName_ReservedChars(t *testing.T) {
	d := &Device{}
	cases := []struct {
		name string
		desc string
	}{
		{"a/b", "forward slash"},
		{"a+b", "plus sign"},
		{"a#b", "hash sign"},
		{"a--b", "double dash"},
		{"/", "only slash"},
		{"#", "only hash"},
		{"+", "only plus"},
		{"--", "only double dash"},
	}
	for _, tc := range cases {
		if err := d.validateTopicName(tc.name); err == nil {
			t.Errorf("validateTopicName(%q) [%s]: expected error, got nil", tc.name, tc.desc)
		}
	}
}

// ── parseClientID ─────────────────────────────────────────────────────────────

func TestParseClientID(t *testing.T) {
	cases := []struct {
		input      string
		accountRef string
		projectID  string
		wantErr    bool
	}{
		// Standard 3-part clientId
		{"acct1:proj-abc:device-1", "acct1", "proj-abc", false},
		// Realistic values matching the live API format
		{"a1b2c3:proj-djsa1qqo:proj-djsa1qqo--device-1", "a1b2c3", "proj-djsa1qqo", false},
		// Extra colons in the deviceId part must not pollute account_ref or projectId
		{"acct:proj:device:with:extra:colons", "acct", "proj", false},
		// Short but valid
		{"ref99:projX:devY", "ref99", "projX", false},
		// Invalid: only one segment
		{"only-one-part", "", "", true},
		// Invalid: empty string
		{"", "", "", true},
		// Invalid: empty first segment
		{":proj:dev", "", "", true},
		// Invalid: empty second segment
		{"acct::dev", "", "", true},
	}

	for _, tc := range cases {
		accountRef, projectID, err := parseClientID(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseClientID(%q): expected error, got nil", tc.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseClientID(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if accountRef != tc.accountRef {
			t.Errorf("parseClientID(%q): accountRef = %q, want %q", tc.input, accountRef, tc.accountRef)
		}
		if projectID != tc.projectID {
			t.Errorf("parseClientID(%q): projectID = %q, want %q", tc.input, projectID, tc.projectID)
		}
		// The topic prefix must never contain a colon
		prefix := accountRef + "/" + projectID
		for _, ch := range prefix {
			if ch == ':' {
				t.Errorf("parseClientID(%q): topic prefix %q contains colon", tc.input, prefix)
			}
		}
	}
}

// ── Configure ─────────────────────────────────────────────────────────────────

func TestConfigure_ValidURLs(t *testing.T) {
	validURLs := []string{
		"https://cloudpostoffice.com",
		"https://example.com",
		"http://localhost",
		"http://localhost:3000",
		"http://127.0.0.1",
		"http://127.0.0.1:8080",
	}
	for _, url := range validURLs {
		if err := Configure(Config{BaseURL: url}); err != nil {
			t.Errorf("Configure(%q): unexpected error: %v", url, err)
		}
	}
	// Reset to default
	_ = Configure(Config{BaseURL: "https://cloudpostoffice.com"})
}

func TestConfigure_InvalidURLs(t *testing.T) {
	invalidURLs := []string{
		"http://cloudpostoffice.com", // http:// but not localhost
		"http://example.com",
		"ftp://example.com",
		"cloudpostoffice.com", // no scheme
		"//cloudpostoffice.com",
	}
	for _, url := range invalidURLs {
		if err := Configure(Config{BaseURL: url}); err == nil {
			t.Errorf("Configure(%q): expected error, got nil", url)
		}
	}
}

func TestConfigure_EmptyBaseURL(t *testing.T) {
	// Empty BaseURL is a no-op — should not return an error
	if err := Configure(Config{}); err != nil {
		t.Errorf("Configure({}): unexpected error: %v", err)
	}
}

// ── NewDevice ─────────────────────────────────────────────────────────────────

func TestNewDevice_MissingCredentials(t *testing.T) {
	cases := []struct{ id, secret string }{
		{"", "secret"},
		{"device-1", ""},
		{"", ""},
	}
	for _, tc := range cases {
		_, err := NewDevice(tc.id, tc.secret)
		if err == nil {
			t.Errorf("NewDevice(%q, %q): expected error, got nil", tc.id, tc.secret)
		}
	}
}

func TestNewDevice_ValidCredentials(t *testing.T) {
	d, err := NewDevice("device-1", "secret-123")
	if err != nil {
		t.Fatalf("NewDevice: unexpected error: %v", err)
	}
	if d == nil {
		t.Fatal("NewDevice: returned nil device")
	}
}

// ── buildTopic ────────────────────────────────────────────────────────────────

func TestBuildTopic(t *testing.T) {
	d := &Device{
		accountRef: "ref99",
		projectID:  "projX",
	}
	cases := []struct {
		subtopic string
		want     string
	}{
		{"devices/device-1", "ref99/projX/devices/device-1"},
		{"topic/news", "ref99/projX/topic/news"},
		{"topic/alerts", "ref99/projX/topic/alerts"},
	}
	for _, tc := range cases {
		got := d.buildTopic(tc.subtopic)
		if got != tc.want {
			t.Errorf("buildTopic(%q) = %q, want %q", tc.subtopic, got, tc.want)
		}
	}
}

// ── Send validation ───────────────────────────────────────────────────────────

func TestSend_EmptyTo(t *testing.T) {
	d := &Device{}
	err := d.Send("", "hello")
	if err == nil {
		t.Error("Send(\"\", ...) expected error, got nil")
	}
}

// ── Publish validation ────────────────────────────────────────────────────────

func TestPublish_InvalidTopicName(t *testing.T) {
	d := &Device{}
	invalidTopics := []string{"", "a/b", "a+b", "a#b", "a--b"}
	for _, topic := range invalidTopics {
		if err := d.Publish(topic, "message"); err == nil {
			t.Errorf("Publish(%q, ...) expected error, got nil", topic)
		}
	}
}

// ── Subscribe validation ──────────────────────────────────────────────────────

func TestSubscribe_InvalidTopicName(t *testing.T) {
	d := &Device{}
	invalidTopics := []string{"", "a/b", "a+b", "a#b", "a--b"}
	for _, topic := range invalidTopics {
		if err := d.Subscribe(topic, func(string, interface{}) {}); err == nil {
			t.Errorf("Subscribe(%q, ...) expected error, got nil", topic)
		}
	}
}
