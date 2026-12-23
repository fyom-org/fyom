package model

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// VersionResolution extracts the vertical resolution encoded in a version
// label (e.g. "2160p.BDRemux-U3-Project" -> 2160, "1080p" -> 1080,
// "4K" -> 2160). Returns 0 when the label carries no resolution.
func VersionResolution(label string) int {
	if m := version4KPattern.FindStringSubmatch(label); m != nil {
		if strings.EqualFold(m[1], "8k") {
			return 4320
		}
		return 2160
	}
	m := versionResolutionPattern.FindStringSubmatch(label)
	if m == nil {
		return 0
	}
	resolution, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return resolution
}

var (
	versionResolutionPattern = regexp.MustCompile(`(?i)(\d{3,4})\s*[pi](?:[^0-9A-Za-z]|$)`)
	version4KPattern         = regexp.MustCompile(`(?i)(^|[^0-9A-Za-z])(4k|8k)(?:[^0-9A-Za-z]|$)`)
)

// CompareVersionLabels orders version labels Jellyfin-style: resolvable
// labels first by descending resolution, everything else alphabetical.
func CompareVersionLabels(a, b string) int {
	resA := VersionResolution(a)
	resB := VersionResolution(b)
	if resA != resB {
		if resA == 0 {
			return 1
		}
		if resB == 0 {
			return -1
		}
		if resA > resB {
			return -1
		}
		return 1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// SortMediaVersions sorts version rows into presentation order: the
// default version first, then descending resolution / alphabetical by
// label, then file path as a stable tie-breaker.
func SortMediaVersions(items []MediaItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].VersionIsDefault != items[j].VersionIsDefault {
			return items[i].VersionIsDefault
		}
		if cmp := CompareVersionLabels(items[i].VersionLabel, items[j].VersionLabel); cmp != 0 {
			return cmp == -1
		}
		return strings.Compare(items[i].FilePath, items[j].FilePath) == -1
	})
}
