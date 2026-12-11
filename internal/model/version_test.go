package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVersionResolution(t *testing.T) {
	cases := []struct {
		label string
		want  int
	}{
		{"2160p.BDRemux-U3-Project", 2160},
		{"1080p", 1080},
		{"720p.WEB-DL", 720},
		{"1036p.BDRip-IK", 1036},
		{"4K", 2160},
		{"Director's Cut", 0},
		{"", 0},
		{"Extended", 0},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, VersionResolution(tc.label), "label %q", tc.label)
	}
}

func TestCompareVersionLabels(t *testing.T) {
	// Descending resolution.
	require.Equal(t, -1, CompareVersionLabels("2160p", "1080p"))
	require.Equal(t, 1, CompareVersionLabels("720p", "1080p"))
	// Resolvable labels sort before named versions.
	require.Equal(t, -1, CompareVersionLabels("1080p", "Extended Cut"))
	require.Equal(t, 1, CompareVersionLabels("Director's Cut", "720p"))
	// Named versions alphabetical.
	require.Equal(t, -1, CompareVersionLabels("Cinematic Cut", "Director's Cut"))
	require.Equal(t, 0, CompareVersionLabels("1080p", "1080p"))
}

func TestSortMediaVersions(t *testing.T) {
	items := []MediaItem{
		{ID: "a", VersionLabel: "1080p"},
		{ID: "b", VersionLabel: "2160p"},
		{ID: "c", VersionLabel: "Extended Cut"},
		{ID: "d", VersionLabel: "720p"},
	}
	SortMediaVersions(items)
	require.Equal(t, "b", items[0].ID)
	require.Equal(t, "a", items[1].ID)
	require.Equal(t, "d", items[2].ID)
	require.Equal(t, "c", items[3].ID)
}
