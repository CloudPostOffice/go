package cloudpostoffice

import (
	"testing"
)

// ── validateTopicName ─────────────────────────────────────────────────────────

func TestValidateTopicName_Valid(t *testing.T) {
	p := &Postbox{}
	validNames := []string{"news", "topic-abc", "sensor1", "hello_world", "a", "abc123"}
	for _, name := range validNames {
		if err := p.validateTopicName(name); err != nil {
			t.Errorf("validateTopicName(%q): expected valid, got error: %v", name, err)
		}
	}
}

func TestValidateTopicName_Empty(t *testing.T) {
	p := &Postbox{}
	if err := p.validateTopicName(""); err == nil {
		t.Error("validateTopicName empty string: expected error, got nil")
	}
}

func TestValidateTopicName_ReservedChars(t *testing.T) {
	p := &Postbox{}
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
		if err := p.validateTopicName(tc.name); err == nil {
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
		{"acct1:proj-abc:proj-abc--postbox-1", "acct1", "proj-abc", false},
		// Realistic values matching the live API format
		{"a1b2c3:proj-djsa1qqo:proj-djsa1qqo--postbox-1", "a1b2c3", "proj-djsa1qqo", false},
		// Extra colons in the postboxId part must not pollute account_ref or projectId
		{"acct:proj:postbox:with:extra:colons", "acct", "proj", false},
		// Short but valid
		{"ref99:projX:projX--postbox-1", "ref99", "projX", false},
		// Invalid: only one segment
		{"only-one-part", "", "", true},
		// Invalid: empty string
		{"", "", "", true},
		// Invalid: empty first segment
		{":proj:postbox", "", "", true},
		// Invalid: empty second segment
		{"acct::postbox", "", "", true},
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
	_ = Configure(Config{BaseURL: "https://cloudpostoffice.com"})
}

func TestConfigure_InvalidURLs(t *testing.T) {
	invalidURLs := []string{
		"http://cloudpostoffice.com",
		"http://example.com",
		"ftp://example.com",
		"cloudpostoffice.com",
		"//cloudpostoffice.com",
	}
	for _, url := range invalidURLs {
		if err := Configure(Config{BaseURL: url}); err == nil {
			t.Errorf("Configure(%q): expected error, got nil", url)
		}
	}
}

func TestConfigure_EmptyBaseURL(t *testing.T) {
	if err := Configure(Config{}); err != nil {
		t.Errorf("Configure({}): unexpected error: %v", err)
	}
}

// ── NewPostbox ────────────────────────────────────────────────────────────────

func TestNewPostbox_MissingCredentials(t *testing.T) {
	cases := []struct{ id, secret string }{
		{"", "secret"},
		{"proj-xxx--postbox-1", ""},
		{"", ""},
	}
	for _, tc := range cases {
		_, err := NewPostbox(tc.id, tc.secret)
		if err == nil {
			t.Errorf("NewPostbox(%q, %q): expected error, got nil", tc.id, tc.secret)
		}
	}
}

func TestNewPostbox_ValidCredentials(t *testing.T) {
	p, err := NewPostbox("proj-xxx--postbox-1", "secret-123")
	if err != nil {
		t.Fatalf("NewPostbox: unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("NewPostbox: returned nil postbox")
	}
}

// ── buildTopic ────────────────────────────────────────────────────────────────

func TestBuildTopic(t *testing.T) {
	p := &Postbox{
		accountRef: "ref99",
		projectID:  "projX",
	}
	cases := []struct {
		subtopic string
		want     string
	}{
		{"postboxes/proj-xxx--postbox-1", "ref99/projX/postboxes/proj-xxx--postbox-1"},
		{"topic/news", "ref99/projX/topic/news"},
		{"topic/alerts", "ref99/projX/topic/alerts"},
	}
	for _, tc := range cases {
		got := p.buildTopic(tc.subtopic)
		if got != tc.want {
			t.Errorf("buildTopic(%q) = %q, want %q", tc.subtopic, got, tc.want)
		}
	}
}

// ── Send validation ───────────────────────────────────────────────────────────

func TestSend_EmptyTo(t *testing.T) {
	p := &Postbox{}
	err := p.Send("", "hello")
	if err == nil {
		t.Error("Send(\"\", ...) expected error, got nil")
	}
}

// ── Publish validation ────────────────────────────────────────────────────────

func TestPublish_InvalidTopicName(t *testing.T) {
	p := &Postbox{}
	invalidTopics := []string{"", "a/b", "a+b", "a#b", "a--b"}
	for _, topic := range invalidTopics {
		if err := p.Publish(topic, "message"); err == nil {
			t.Errorf("Publish(%q, ...) expected error, got nil", topic)
		}
	}
}

// ── Subscribe validation ──────────────────────────────────────────────────────

func TestSubscribe_InvalidTopicName(t *testing.T) {
	p := &Postbox{}
	invalidTopics := []string{"", "a/b", "a+b", "a#b", "a--b"}
	for _, topic := range invalidTopics {
		if err := p.Subscribe(topic, func(string, interface{}) {}); err == nil {
			t.Errorf("Subscribe(%q, ...) expected error, got nil", topic)
		}
	}
}
