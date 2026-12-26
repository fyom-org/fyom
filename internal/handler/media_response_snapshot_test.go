package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/stretchr/testify/require"
)

// TestMediaItemResponseSnapshot pins the JSON shape of
// mediaItemToResponse: every mapped field, omitempty behaviour for
// unset optionals, exclusion of filesystem paths (only the file
// basename is exposed, as file_name), and the actors/guest-stars
// split of the shared actors JSON column.
func TestMediaItemResponseSnapshot(t *testing.T) {
	item := &model.MediaItem{
		ID:                "item-1",
		Type:              "movie",
		Title:             "Example Film",
		SortTitle:         "Example Film, The",
		Year:              2021,
		Overview:          "An overview.",
		Rating:            8.8,
		Duration:          7260,
		FilePath:          "/media/example.mkv",
		PosterPath:        "/media/poster.jpg",
		Status:            "available",
		MetadataSource:    "nfo",
		MPAA:              "PG-13",
		Genres:            `["Drama","Sci-Fi"]`,
		Studios:           `["Studio A"]`,
		Actors:            `[{"name":"Ada Lovelace","role":"Lead","type":"Actor","sort_order":1},{"name":"Grace Guest","role":"Herself","type":"GuestStar","sort_order":0},{"name":"Bob","role":"","type":"Director","sort_order":2}]`,
		UniqueIDs:         `{"imdb":"tt1234567","tmdb":"42"}`,
		Premiered:         "2021-01-01",
		Outline:           "Outline.",
		Tagline:           "Tag.",
		Countries:         `["US"]`,
		Directors:         `["Dee Director"]`,
		Credits:           `["Writer One"]`,
		Tags:              `["classic"]`,
		SetName:           "Example Collection",
		SetOverview:       "Collection overview.",
		CollectionNumber:  "1",
		VideoCodec:        "hevc",
		VideoWidth:        1920,
		VideoHeight:       1040,
		AudioCodec:        "flac",
		AudioChannels:     6,
		SubtitleLanguages: `["en","ja"]`,
		Aired:             "2021-01-02",
		ReleaseDate:       "2021-03-04",
		Language:          "en",
		CountryCode:       "US",
		OriginalTitle:     "Example Film",
		UserRating:        9.5,
		DateAdded:         "2024-01-01T00:00:00Z",
		Playcount:         2,
	}

	got, err := json.Marshal(mediaItemToResponse(item))
	require.NoError(t, err)

	want := `{
		"id": "item-1",
		"type": "movie",
		"title": "Example Film",
		"file_name": "example.mkv",
		"sort_title": "Example Film, The",
		"year": 2021,
		"overview": "An overview.",
		"rating": 8.8,
		"duration": 7260,
		"metadata_source": "nfo",
		"status": "available",
		"mpaa": "PG-13",
		"genres": ["Drama", "Sci-Fi"],
		"studios": ["Studio A"],
		"actors": [{"name": "Ada Lovelace", "role": "Lead", "type": "Actor", "sort_order": 1}],
		"guest_stars": [{"name": "Grace Guest", "role": "Herself", "type": "GuestStar", "sort_order": 0}],
		"unique_ids": {"imdb": "tt1234567", "tmdb": "42"},
		"premiered": "2021-01-01",
		"outline": "Outline.",
		"tagline": "Tag.",
		"countries": ["US"],
		"directors": ["Dee Director"],
		"credits": ["Writer One"],
		"tags": ["classic"],
		"set_name": "Example Collection",
		"set_overview": "Collection overview.",
		"collection_number": "1",
		"video_codec": "hevc",
		"video_width": 1920,
		"video_height": 1040,
		"audio_codec": "flac",
		"audio_channels": 6,
		"subtitle_languages": ["en", "ja"],
		"aired": "2021-01-02",
		"release_date": "2021-03-04",
		"language": "en",
		"country_code": "US",
		"original_title": "Example Film",
		"user_rating": 9.5,
		"date_added": "2024-01-01T00:00:00Z",
		"playcount": 2
	}`
	require.JSONEq(t, want, string(got))
}

func TestMediaItemResponseSnapshotMinimal(t *testing.T) {
	item := &model.MediaItem{ID: "x", Type: "movie", Title: "T", Status: "available"}

	got, err := json.Marshal(mediaItemToResponse(item))
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"x","type":"movie","title":"T","status":"available"}`, string(got))
}

func guestNames(actors []ActorResponse) []string {
	names := make([]string, len(actors))
	for i, a := range actors {
		names[i] = a.Name
	}
	return names
}

func TestDecodeGuestStars(t *testing.T) {
	t.Run("keeps only GuestStar type sorted by sort_order", func(t *testing.T) {
		s := `[{"name":"Second Guest","type":"GuestStar","sort_order":5},{"name":"Lead","type":"Actor","sort_order":0},{"name":"First Guest","type":"GuestStar","sort_order":1}]`
		require.Equal(t, []string{"First Guest", "Second Guest"}, guestNames(decodeGuestStars(s)))
	})

	t.Run("caps at 12 lowest sort_order", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("[")
		for i := 14; i >= 0; i-- {
			if i != 14 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, `{"name":"guest-%d","type":"GuestStar","sort_order":%d}`, i, i)
		}
		sb.WriteString("]")
		guests := decodeGuestStars(sb.String())
		require.Len(t, guests, 12)
		require.Equal(t, "guest-0", guests[0].Name)
		require.Equal(t, "guest-11", guests[11].Name)
	})

	t.Run("nil for empty or malformed input", func(t *testing.T) {
		require.Nil(t, decodeGuestStars(""))
		require.Nil(t, decodeGuestStars("{broken"))
	})
}

func TestDecodeActorsStableOrderForEqualSortOrder(t *testing.T) {
	raw := `[{"name":"b","sort_order":0},{"name":"a","sort_order":1},{"name":"c","sort_order":0},{"name":"d","sort_order":0}]`
	actors := decodeActors(raw)
	names := make([]string, len(actors))
	for i, a := range actors {
		names[i] = a.Name
	}
	// Equal sort orders keep NFO order (stable sort).
	require.Equal(t, []string{"b", "c", "d", "a"}, names)
}

func TestDecodeActorsAcceptsNFOTypeVariants(t *testing.T) {
	raw := `[
		{"name":"Director","type":"Director","sort_order":0},
		{"name":"Lowercase","type":"actor","sort_order":1},
		{"name":"Padded","type":" Actor ","sort_order":2},
		{"name":"Guest","type":" gueststar ","sort_order":3}
	]`
	require.Equal(t, []string{"Lowercase", "Padded"}, guestNames(decodeActors(raw)))
	require.Equal(t, []string{"Guest"}, guestNames(decodeGuestStars(raw)))
}
