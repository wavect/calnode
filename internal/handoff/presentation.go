package handoff

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"time"
)

// A presentation token binds a client response to one recent server-issued
// offer. It authenticates neither a human viewer nor an email address.
// The single publisher keeps its signing key in memory. A restart expires
// outstanding offers without affecting existing bookings or idempotent retries.
var presentationKey = []byte(rand.Text())

func (c Config) Optional() bool {
	return (strings.HasSuffix(c.Version, "-v3") || strings.HasSuffix(c.Version, "-v4")) && noticeVersion.MatchString(c.Version)
}

func (c Config) Present(eventID, lang string) *Offer {
	offer := c.Offer(lang)
	if offer != nil && c.Optional() {
		prefix := make([]byte, 24)
		binary.BigEndian.PutUint64(prefix, uint64(time.Now().Unix()))
		rand.Read(prefix[8:])
		offer.PresentationToken = signedOffer(eventID, offer, prefix)
	}
	return offer
}

// OfferHash binds stored answers to the exact notice, including privacy link.
// Presentation tokens are intentionally absent so retries and restarts are stable.
func (c Config) OfferHash(lang string) []byte {
	if !c.Optional() {
		return nil
	}
	offer := c.Offer(lang)
	if offer == nil {
		return nil
	}
	return hashOffer(offer)
}

// MatchesStoredOffer checks existing bookings only. The previous v4
// caption described the same terms. Reconstruct that exact offer, retaining
// the operator, details, privacy URL and version. Never accept old form tokens.
func (c Config) MatchesStoredOffer(lang string, stored []byte) bool {
	if len(stored) != sha256.Size || !c.Optional() {
		return false
	}
	o := c.Offer(lang)
	if o == nil {
		return false
	}
	if hmac.Equal(stored, hashOffer(o)) {
		return true
	}
	if !o.Checkbox() {
		return false
	}
	switch lang {
	case "de":
		o.Label, o.PrivacyLabel = "Gespräch für eine kostenlose KI-Zusammenfassung aufzeichnen", "Details & Datenschutz"
	case "en":
		o.Label, o.PrivacyLabel = "Record this meeting for a free AI summary", "Details & privacy"
	case "es":
		o.Label, o.PrivacyLabel = "Grabar la reunión para obtener un resumen gratuito con IA", "Detalles y privacidad"
	case "zh":
		o.Label, o.PrivacyLabel = "录制本次会议以生成免费 AI 摘要", "详情与隐私"
	default:
		return false
	}
	return hmac.Equal(stored, hashOffer(o))
}

func hashOffer(offer *Offer) []byte {
	data, err := json.Marshal(offer)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(data)
	return sum[:]
}

func signedOffer(eventID string, o *Offer, prefix []byte) string {
	h := hmac.New(sha256.New, presentationKey)
	h.Write(prefix)
	// Encode the whole localized offer before adding the token.
	_ = json.NewEncoder(h).Encode([]any{eventID, o})
	return base64.RawURLEncoding.EncodeToString(h.Sum(prefix))
}

func (c Config) PresentedChoice(eventID string, raw json.RawMessage) (string, string, *bool, []byte) {
	if !c.Optional() {
		version, lang, answer := c.Choice(raw)
		return version, lang, answer, nil
	}
	if !UnambiguousObject(raw) {
		return "", "", nil, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 4 {
		return "", "", nil, nil
	}
	var version, lang, token string
	if json.Unmarshal(fields["notice_version"], &version) != nil || version != c.Version ||
		json.Unmarshal(fields["lang"], &lang) != nil || json.Unmarshal(fields["presentation_token"], &token) != nil || len(token) != 75 {
		return "", "", nil, nil
	}
	var answer *bool
	if json.Unmarshal(fields["accepted"], &answer) != nil {
		return "", "", nil, nil
	}
	offer := c.Offer(lang)
	data, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(data) != 56 || offer == nil || !hmac.Equal([]byte(token), []byte(signedOffer(eventID, offer, data[:24]))) {
		return "", "", nil, nil
	}
	issued := int64(binary.BigEndian.Uint64(data))
	now := time.Now().Unix()
	if issued > now || now-issued >= 3600 {
		return "", "", nil, nil
	}
	digest := sha256.Sum256(data)
	return version, lang, answer, digest[:]
}
