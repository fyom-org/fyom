package repository

import (
	"testing"

	"github.com/fyom/fyom/internal/model"
)

func TestComputeJobProgress(t *testing.T) {
	cases := []struct {
		name string
		job  model.ImportJob
		want int
	}{
		{"done is always 100", model.ImportJob{Status: "done"}, 100},
		{"running without total is indeterminate 0", model.ImportJob{Status: "running"}, 0},
		{"running partial ratio", model.ImportJob{Status: "running", TotalItems: 4, DoneItems: 1}, 25},
		{"running floor division", model.ImportJob{Status: "running", TotalItems: 3, DoneItems: 2}, 66},
		{"done counters over total capped", model.ImportJob{Status: "running", TotalItems: 2, DoneItems: 5}, 100},
		{"error keeps partial ratio", model.ImportJob{Status: "error", TotalItems: 4, DoneItems: 1}, 25},
		{"cancelled at start is 0", model.ImportJob{Status: "cancelled"}, 0},
		{"pending with counters uses ratio", model.ImportJob{Status: "pending", TotalItems: 10, DoneItems: 5}, 50},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeJobProgress(&tc.job); got != tc.want {
				t.Errorf("computeJobProgress(%+v) = %d, want %d", tc.job, got, tc.want)
			}
		})
	}
}
