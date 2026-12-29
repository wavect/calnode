package handoff

// Keep operator-specific notices out of the public translation dictionary,
// which is embedded even on pages where the handoff is disabled.
type Notice struct {
	Text, Label, URL string
}

func (c Config) Notice(lang string) *Notice {
	if lang == "de" {
		return &Notice{
			Text:  "Die Buchung allein ist keine Einwilligung. Eine Aufzeichnung mit " + c.ToolName + " ist bei Videoanrufen erst zulässig, wenn alle Anwesenden einzeln und freiwillig zugestimmt haben. Das gleiche Gespräch ist ohne Aufzeichnung möglich. Ein Widerruf ist jederzeit möglich.",
			Label: "Datenschutz und Widerruf",
			URL:   c.PrivacyDE,
		}
	}
	return &Notice{
		Text:  "Booking alone does not give consent. Recording video calls with " + c.ToolName + " requires a separate, voluntary opt-in from everyone present before recording starts. The same call is available without recording. You can withdraw at any time.",
		Label: "Privacy and withdrawal",
		URL:   c.PrivacyEN,
	}
}

func (n *Notice) String() string { return n.Text + " " + n.Label + " " + n.URL }
