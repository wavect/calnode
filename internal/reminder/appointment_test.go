package reminder

import (
	"testing"
	"time"
)

func TestAppointmentReminderWindow(t *testing.T) {
	start := time.Date(2030, 3, 31, 9, 0, 0, 0, time.UTC)
	for _, hours := range []int{24, 1} {
		j := Job{StartAt: start.Format(time.RFC3339), HoursBefore: hours}
		due := start.Add(-time.Duration(hours) * time.Hour)
		if !j.Due(start, due) || !j.Due(start, due.Add(10*time.Minute-time.Nanosecond)) || j.Due(start, due.Add(10*time.Minute)) || j.Due(start, due.Add(-time.Second)) || j.Due(start, start) || j.Due(start.Add(time.Hour), due) {
			t.Fatalf("unexpected window for %dh", hours)
		}
	}
}
