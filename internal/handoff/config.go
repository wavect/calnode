// Package handoff publishes optional booking metadata. A booking never authorizes recording.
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

var noticeVersion = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,60}-v[234]$`)

var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

type Config struct {
	schedule                                *schedule
	Operator, Version, PrivacyES, PrivacyZH string
	ToolName, PrivacyEN, PrivacyDE          string
	Dir                                     string
	Events                                  map[string]string // immutable event type ID -> kind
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
	links := []string{c.PrivacyEN, c.PrivacyDE}
	// An old or missing disclosure disables the offer, never the booking service.
	if os.Getenv("BOOKING_HANDOFF_LOCAL_CONSENT") == "true" && noticeVersion.MatchString(os.Getenv("BOOKING_HANDOFF_CONSENT_VERSION")) {
		c.Operator = strings.TrimSpace(os.Getenv("BOOKING_HANDOFF_OPERATOR"))
		c.Version = os.Getenv("BOOKING_HANDOFF_CONSENT_VERSION")
		c.PrivacyES = os.Getenv("BOOKING_HANDOFF_PRIVACY_ES")
		c.PrivacyZH = os.Getenv("BOOKING_HANDOFF_PRIVACY_ZH")
		if c.Operator == "" || len(c.Operator) > 100 || strings.ContainsAny(c.Operator, "<>") || strings.IndexFunc(c.Operator, unicode.IsControl) >= 0 {
			return Config{}, errors.New("local consent requires a plain-text operator")
		}
		links = append(links, c.PrivacyES, c.PrivacyZH)
	}
	for _, raw := range links {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || strings.ContainsAny(raw, " <>\"") {
			return Config{}, errors.New("booking handoff requires public HTTPS privacy links for each enabled language")
		}
	}
	for _, entry := range strings.Split(os.Getenv("BOOKING_HANDOFF_EVENTS"), ",") {
		id, kind, _ := strings.Cut(strings.TrimSpace(entry), "=")
		if !uuid.MatchString(id) || c.Events[id] != "" || (kind != "intro" && kind != "technical") {
			return Config{}, errors.New("BOOKING_HANDOFF_EVENTS requires unique event UUIDs mapped to intro or technical")
		}
		c.Events[id] = kind
	}
	// Do not silently downgrade a misconfigured offer to a legacy export.
	if os.Getenv("BOOKING_HANDOFF_LOCAL_CONSENT") == "true" && c.Version == "" {
		clear(c.Events)
	}
	if err := checkDir(c.Dir); err != nil {
		return Config{}, err
	}
	if os.Getenv("BOOKING_HANDOFF_LISTEN") != "" {
		if !c.Optional() {
			return Config{}, errSchedule
		}
		var err error
		c.schedule, err = loadSchedule(c.Dir)
		if err != nil {
			return Config{}, err
		}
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
