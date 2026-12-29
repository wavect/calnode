package server

import "testing"

func TestReferencePathRedacted(t *testing.T) {
	if redactTokenPaths("/references/stop/sensitive") != "/references/stop/[redacted]" {
		t.Fatal("unsubscribe token in log")
	}
}
