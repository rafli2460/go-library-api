package loan

import (
	"testing"
	"time"
)

func TestCalculateFine(t *testing.T) {
	due := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		returned time.Time
		want     int
	}{
		{"dikembalikan lebih awal", due.Add(-48 * time.Hour), 0},
		{"tepat waktu", due, 0},
		{"telat 1 detik dihitung 1 hari", due.Add(time.Second), 1000},
		{"telat tepat 1 hari", due.Add(24 * time.Hour), 1000},
		{"telat 1 hari 1 detik dihitung 2 hari", due.Add(24*time.Hour + time.Second), 2000},
		{"telat 3 hari", due.Add(72 * time.Hour), 3000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := calculateFine(due, tt.returned); got != tt.want {
				t.Errorf("calculateFine() = %d seharusnya %d", got, tt.want)
			}
		})
	}
}
