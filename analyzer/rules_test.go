package analyzer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLowerFirst(t *testing.T) {
	t.Parallel()
	got, changed := lowerFirst("Starting server")
	if !changed {
		t.Fatal("expected change")
	}
	if got != "starting server" {
		t.Fatalf("unexpected result: %q", got)
	}
}

func TestContainsNonEnglishLetters(t *testing.T) {
	t.Parallel()
	if !containsNonEnglishLetters("ошибка подключения") {
		t.Fatal("expected russian letters to be detected")
	}
	if containsNonEnglishLetters("server started") {
		t.Fatal("did not expect english text to fail")
	}
}

func TestStripDisallowedSpecials(t *testing.T) {
	t.Parallel()
	got, changed := stripDisallowedSpecials("server started!!! 🚀", " ")
	if !changed {
		t.Fatal("expected change")
	}
	if got != "server started" {
		t.Fatalf("unexpected cleaned message: %q", got)
	}
}

func TestTextMatchesSensitive(t *testing.T) {
	t.Parallel()
	cfg := compiledSettings{Settings: DefaultSettings()}
	if !textMatchesSensitive("apiKey", cfg) {
		t.Fatal("expected camelCase sensitive key to match")
	}
	if textMatchesSensitive("tokenizer", cfg) {
		t.Fatal("did not expect tokenizer to match token")
	}
}

func TestLoadSettingsFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".loglint.yml")
	content := []byte(`check_lowercase: false
allowed_runes: " -"
sensitive_keywords:
  - session_id
sensitive_patterns:
  - '(?i)private[ _-]?key'
`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadSettingsFile(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.CheckLowercase {
		t.Fatal("expected lowercase rule to be disabled")
	}
	if cfg.AllowedRunes != " -" {
		t.Fatalf("unexpected allowed runes: %q", cfg.AllowedRunes)
	}
	if len(cfg.SensitiveKeywords) != 1 || cfg.SensitiveKeywords[0] != "session id" {
		t.Fatalf("unexpected keywords: %#v", cfg.SensitiveKeywords)
	}
}
