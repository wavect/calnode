package handler

import (
	"context"
	"testing"

	"github.com/calnode/calnode/internal/db"
)

func TestCommittedReplaySurvivesDisconnect(t *testing.T) {
	store, err := db.Open("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = db.Migrate(store); err != nil {
		t.Fatal(err)
	}
	h := &Handler{db: store}
	const key = "test-retry"
	const body = `{"id":"test"}`
	if _, replay, err := h.claimIdempotencyKey(t.Context(), key, "hash"); err != nil || replay {
		t.Fatal("not reserved", err)
	}
	disconnected, cancel := context.WithCancel(t.Context())
	cancel()
	if err = h.finishIdempotencyKey(disconnected, key, 201, []byte(body), "test"); err != nil {
		t.Fatal(err)
	}
	r, replay, err := h.claimIdempotencyKey(t.Context(), key, "hash")
	if err != nil || !replay || r.StatusCode != 201 || r.ResponseBody != body {
		t.Fatal("lost committed result", err)
	}
}
