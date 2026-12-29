package server

import (
	"context"
	"log/slog"
	"testing"

	"github.com/calnode/calnode/internal/config"
	"github.com/calnode/calnode/internal/db"
)

func TestAppointmentReminderSettings(t *testing.T) {
	database, err := db.Open("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users(id,email,name) VALUES('u','host@example.invalid','Host');
 INSERT INTO event_types(id,slug,user_id,name,duration_minutes) VALUES('a','intro','u','Intro',15),('b','review','u','Review',30),('c','review-other','u','Other',30)`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEMO_MODE", "false")
	t.Setenv("APPOINTMENT_REMINDER_SLUGS", "")
	load := func() map[string]bool {
		return appointmentReminderIDs(context.Background(), config.Load(), database, slog.Default())
	}
	if len(load()) != 0 {
		t.Fatal("unexpected default")
	}
	t.Setenv("APPOINTMENT_REMINDER_SLUGS", "intro, review,unknown,intro")
	if ids := load(); len(ids) != 2 || !ids["a"] || !ids["b"] {
		t.Fatal("scope", ids)
	}
	t.Setenv("DEMO_MODE", "true")
	if len(load()) != 0 {
		t.Fatal("demo mode")
	}
}
