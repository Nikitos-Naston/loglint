package analyzer

import (
	"fmt"
	"os"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"gopkg.in/yaml.v3"
)

type Settings struct {
	ConfigPath        string
	CheckLowercase    bool
	CheckEnglish      bool
	CheckSpecial      bool
	CheckSensitive    bool
	EnableAutofix     bool
	AllowedRunes      string
	SensitiveKeywords []string
	SensitivePatterns []string
}

type RawSettings struct {
	ConfigPath        string   `json:"config" yaml:"config" mapstructure:"config"`
	CheckLowercase    *bool    `json:"check_lowercase" yaml:"check_lowercase" mapstructure:"check_lowercase"`
	CheckEnglish      *bool    `json:"check_english" yaml:"check_english" mapstructure:"check_english"`
	CheckSpecial      *bool    `json:"check_special" yaml:"check_special" mapstructure:"check_special"`
	CheckSensitive    *bool    `json:"check_sensitive" yaml:"check_sensitive" mapstructure:"check_sensitive"`
	EnableAutofix     *bool    `json:"enable_autofix" yaml:"enable_autofix" mapstructure:"enable_autofix"`
	AllowedRunes      string   `json:"allowed_runes" yaml:"allowed_runes" mapstructure:"allowed_runes"`
	SensitiveKeywords []string `json:"sensitive_keywords" yaml:"sensitive_keywords" mapstructure:"sensitive_keywords"`
	SensitivePatterns []string `json:"sensitive_patterns" yaml:"sensitive_patterns" mapstructure:"sensitive_patterns"`
}

func DefaultSettings() Settings {
	return Settings{
		CheckLowercase: true,
		CheckEnglish:   true,
		CheckSpecial:   true,
		CheckSensitive: true,
		EnableAutofix:  true,
		AllowedRunes:   " ",
		SensitiveKeywords: []string{
			"password",
			"passwd",
			"pwd",
			"token",
			"api_key",
			"apikey",
			"secret",
			"client_secret",
			"access_token",
			"refresh_token",
			"authorization",
			"bearer",
		},
	}
}

func DecodeSettings(raw any) (Settings, error) {
	settings := DefaultSettings()
	if raw == nil {
		return settings, nil
	}

	decoded, err := register.DecodeSettings[RawSettings](raw)
	if err != nil {
		return Settings{}, err
	}

	if decoded.ConfigPath != "" {
		fromFile, err := LoadSettingsFile(decoded.ConfigPath)
		if err != nil {
			return Settings{}, fmt.Errorf("load config %q: %w", decoded.ConfigPath, err)
		}
		settings = fromFile
	}

	return decoded.merge(settings), nil
}

func LoadSettingsFile(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}

	var raw RawSettings
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Settings{}, err
	}

	settings := raw.merge(DefaultSettings())
	settings.ConfigPath = path
	return settings, nil
}

func (r RawSettings) merge(base Settings) Settings {
	if r.ConfigPath != "" {
		base.ConfigPath = r.ConfigPath
	}
	if r.CheckLowercase != nil {
		base.CheckLowercase = *r.CheckLowercase
	}
	if r.CheckEnglish != nil {
		base.CheckEnglish = *r.CheckEnglish
	}
	if r.CheckSpecial != nil {
		base.CheckSpecial = *r.CheckSpecial
	}
	if r.CheckSensitive != nil {
		base.CheckSensitive = *r.CheckSensitive
	}
	if r.EnableAutofix != nil {
		base.EnableAutofix = *r.EnableAutofix
	}
	if r.AllowedRunes != "" {
		base.AllowedRunes = r.AllowedRunes
	}
	if len(r.SensitiveKeywords) > 0 {
		base.SensitiveKeywords = cloneStrings(r.SensitiveKeywords)
	}
	if len(r.SensitivePatterns) > 0 {
		base.SensitivePatterns = cloneStrings(r.SensitivePatterns)
	}

	base.AllowedRunes = dedupeRunes(base.AllowedRunes)
	base.SensitiveKeywords = normalizeKeywords(base.SensitiveKeywords)
	base.SensitivePatterns = trimNonEmpty(base.SensitivePatterns)
	return base
}

func cloneStrings(items []string) []string {
	out := make([]string, len(items))
	copy(out, items)
	return out
}

func trimNonEmpty(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func normalizeKeywords(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		item = normalizePhrase(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func dedupeRunes(value string) string {
	seen := map[rune]struct{}{}
	var b strings.Builder
	for _, r := range value {
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		b.WriteRune(r)
	}
	return b.String()
}
