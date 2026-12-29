package db_test

import (
	"os"
	"testing"

	"github.com/calnode/calnode/internal/db"
	"github.com/pressly/goose/v3"
)

func TestHandoffChoiceMigration(t *testing.T) {
	database, err := db.Open("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	goose.SetBaseFS(os.DirFS("."))
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "migrations", 74); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO booking_handoff(booking_id,kind,revision,expires_at,consent_version,consent_lang,consent_revision)
 VALUES ('sample','intro',1,2000000000,'example-v1','de',1)`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "migrations", 75); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM booking_handoff WHERE consent_accepted IS NULL AND consent_revision=0 AND consent_version='' AND revision=1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy checkbox became a decision: %d, %v", count, err)
	}
	if _, err := database.Exec(`UPDATE booking_handoff SET consent_version='example-v2',consent_lang='de',consent_revision=1,consent_accepted=0`); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownTo(database, "migrations", 74); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT count(*) FROM booking_handoff WHERE consent_revision=0 AND consent_version='' AND revision=1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("downgrade reinterpreted decline: %d, %v", count, err)
	}
}

func TestOptionalHandoffRollback(t *testing.T) {
	database, err := db.Open("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	goose.SetBaseFS(os.DirFS("."))
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "migrations", 76); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO booking_handoff (booking_id,kind,expires_at,consent_version,consent_revision,consent_accepted) VALUES('legacy','intro',2000000000,'example-v2',1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "migrations", 77); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO booking_handoff (booking_id,kind,expires_at,consent_version,consent_revision,consent_accepted,presentation_hash) VALUES('new','intro',2000000000,'example-v3',1,1,zeroblob(32))`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(database, "migrations", 78); err != nil {
		t.Fatal(err)
	}
	var active int
	if err := database.QueryRow("SELECT count(*) FROM booking_handoff WHERE booking_id='new' AND consent_revision<>0").Scan(&active); err != nil || active != 0 {
		t.Fatal("pre-binding choice survived upgrade", err)
	}
	if err := goose.DownTo(database, "migrations", 76); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM booking_handoff WHERE
 (booking_id='new' AND retired=1 AND consent_revision=0 AND consent_accepted IS NULL) OR
 (booking_id='legacy' AND retired=0 AND consent_revision=1 AND consent_accepted=1)`).Scan(&count); err != nil || count != 2 {
		t.Fatal("unsafe rollback", count, err)
	}
	if err := goose.UpTo(database, "migrations", 77); err != nil {
		t.Fatal(err)
	}
}
