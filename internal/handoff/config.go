// Package handoff publishes optional booking metadata. It has no consent state.
package handoff

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

type Config struct {
	ToolName, PrivacyEN, PrivacyDE string
	Dir                            string
	Events                         map[string]string // immutable event type ID -> kind
}

func Load() (Config, error) {
	if os.Getenv("BOOKING_HANDOFF_ENABLED") != "true" {
		return Config{}, nil
	}
	c := Config{Dir: os.Getenv("BOOKING_HANDOFF_DIR"), Events: make(map[string]string)}
	c.ToolName = strings.TrimSpace(os.Getenv("BOOKING_HANDOFF_TOOL"))
	c.PrivacyEN = os.Getenv("BOOKING_HANDOFF_PRIVACY_EN")
	c.PrivacyDE = os.Getenv("BOOKING_HANDOFF_PRIVACY_DE")
	if c.ToolName == "" || len(c.ToolName) > 100 || strings.IndexFunc(c.ToolName, unicode.IsControl) >= 0 || strings.ContainsAny(c.ToolName, "<>") {
		return Config{}, errors.New("BOOKING_HANDOFF_TOOL requires a plain-text name")
	}
	for _, raw := range []string{c.PrivacyEN, c.PrivacyDE} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || strings.ContainsAny(raw, " <>\"") {
			return Config{}, errors.New("booking handoff requires public HTTPS privacy links in English and German")
		}
	}
	for _, entry := range strings.Split(os.Getenv("BOOKING_HANDOFF_EVENTS"), ",") {
		id, kind, _ := strings.Cut(strings.TrimSpace(entry), "=")
		if !uuid.MatchString(id) || c.Events[id] != "" || (kind != "intro" && kind != "technical") {
			return Config{}, errors.New("BOOKING_HANDOFF_EVENTS requires unique event UUIDs mapped to intro or technical")
		}
		c.Events[id] = kind
	}
	if err := checkDir(c.Dir); err != nil {
		return Config{}, err
	}
	return c, nil
}

func checkDir(dir string) error {
	info, err := os.Lstat(dir)
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return errors.New("BOOKING_HANDOFF_DIR must be an absolute path to a private 0700 directory")
	}
	return nil
}
