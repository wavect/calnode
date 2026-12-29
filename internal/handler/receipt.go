package handler

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed assets/receipt.js
var receiptJS string

// Only these public fields leave the server. No user-supplied markup, URLs,
// filenames, tracking identifiers or booking data belong in the panel.
type receiptMark struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}
type receiptCopy struct {
	Confirmed string `json:"confirmed"`
	Back      string `json:"back"`
	Clients   string `json:"clients"`
	Ranking   string `json:"ranking"`
}
type receiptEvidence struct {
	Quote       string `json:"quote"`
	QuoteLang   string `json:"quote_lang"`
	Attribution string `json:"attribution"`
}
type receiptEvent struct {
	receiptEvidence
	Locales map[string]receiptCopy `json:"locales"`
}
type receiptPack struct {
	Marks  []receiptMark           `json:"marks"`
	Events map[string]receiptEvent `json:"events"`
}
type receiptPanel struct {
	receiptEvidence
	receiptCopy
	Marks   []receiptMark `json:"marks"`
	Lang    string        `json:"lang"`
	EventID string        `json:"event_id"`
}

var receiptSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,79}$`)
var receiptLang = regexp.MustCompile(`^[a-z]{2,3}$`)
var errReceipt = errors.New("invalid booking receipt file")

func receiptText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsAny(s, "<>") && strings.IndexFunc(s, unicode.IsControl) < 0
}

// LoadReceiptFile runs once before serving. A failure only disables this
// optional panel. The deployment owns the file and must approve its contents.
func (h *Handler) LoadReceiptFile(path string) error {
	h.receipts = nil
	if path == "" {
		return nil
	}
	const maxSize = 384 << 10
	if !filepath.IsAbs(path) {
		return errReceipt
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return errReceipt
	}
	f, err := os.Open(path)
	if err != nil {
		return errReceipt
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(raw) > maxSize || !utf8.Valid(raw) {
		return errReceipt
	}
	var pack receiptPack
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&pack) != nil || dec.Decode(new(any)) != io.EOF || len(pack.Marks) < 3 || len(pack.Marks) > 5 || len(pack.Events) == 0 || len(pack.Events) > 32 {
		return errReceipt
	}
	for i, m := range pack.Marks {
		if !receiptText(m.Name, 80) || len(m.PNG) > 48<<10 {
			return errReceipt
		}
		header, err := png.DecodeConfig(bytes.NewReader(m.PNG))
		if err != nil || header.Width > 1024 || header.Height > 512 {
			return errReceipt
		}
		img, err := png.Decode(bytes.NewReader(m.PNG))
		if err != nil {
			return errReceipt
		}
		// Strip ancillary chunks and trailing bytes, keeping the original pixels.
		var out bytes.Buffer
		if png.Encode(&out, img) != nil || out.Len() > 64<<10 {
			return errReceipt
		}
		pack.Marks[i].PNG = out.Bytes()
	}
	for slug, event := range pack.Events {
		if !receiptSlug.MatchString(slug) || !receiptLang.MatchString(event.QuoteLang) || !receiptText(event.Quote, 280) || !receiptText(event.Attribution, 140) || len(event.Locales) == 0 || len(event.Locales) > 32 {
			return errReceipt
		}
		for lang, c := range event.Locales {
			if !receiptLang.MatchString(lang) || !receiptText(c.Confirmed, 64) || !receiptText(c.Back, 64) || !receiptText(c.Ranking, 160) || !receiptText(c.Clients, 64) {
				return errReceipt
			}
		}
	}
	h.receipts = &pack
	return nil
}

func (h *Handler) receipt(slug, id, lang string, price int) *receiptPanel {
	if h.receipts == nil || price != 0 {
		return nil
	}
	e := h.receipts.Events[slug]
	c, ok := e.Locales[lang]
	if !ok {
		return nil
	}
	return &receiptPanel{e.receiptEvidence, c, h.receipts.Marks, lang, id}
}
