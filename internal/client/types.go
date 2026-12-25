// Package client is the Go API client shared by the MyGo native desktop
// UI. It speaks the same /api/v1 contract as the Vue frontend
// (frontend/src/api) and mirrors the JSON DTOs emitted by
// internal/handler, so both frontends observe identical auth,
// permission, and error semantics.
package client

// User mirrors the sanitized user object returned by /auth/me and login.
// Note the backend field is "id" (internal/model.User), not "user_id".
type User struct {
	ID                     string `json:"id"`
	Username               string `json:"username"`
	Role                   string `json:"role"`
	Disabled               bool   `json:"disabled,omitempty"`
	PreferredLanguage      string `json:"preferred_language,omitempty"`
	PreferredAudioLangs    string `json:"preferred_audio_langs,omitempty"`
	PreferredSubtitleLangs string `json:"preferred_subtitle_langs,omitempty"`
}

// IsGuest reports whether the user is the singleton guest account.
func (u *User) IsGuest() bool { return u != nil && u.Role == "guest" }

// IsAdmin reports whether the user has the admin role.
func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }

// LoginData mirrors the login/register session payload.
type LoginData struct {
	AccessToken string `json:"access_token"`
	Token       string `json:"token,omitempty"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	User        *User  `json:"user"`
}

// EffectiveToken returns the effective bare JWT.
func (d *LoginData) EffectiveToken() string {
	if d == nil {
		return ""
	}
	if d.AccessToken != "" {
		return d.AccessToken
	}
	return d.Token
}

// SystemStatus mirrors GET /api/v1/system/status.
type SystemStatus struct {
	Initialized       bool     `json:"initialized"`
	AllowRegistration bool     `json:"allow_registration"`
	GuestEnabled      bool     `json:"guest_enabled"`
	DefaultLocale     string   `json:"default_locale"`
	SupportedLocales  []string `json:"supported_locales"`
}

// OIDCConfig mirrors GET /api/v1/auth/oidc/config.
type OIDCConfig struct {
	Enabled     bool   `json:"enabled"`
	DisplayName string `json:"display_name"`
}

// SubtitleFile is one external subtitle sidecar resolved for the
// embedded desktop player (path stays inside the desktop process).
type SubtitleFile struct {
	Path            string
	FileName        string
	Language        string
	Title           string
	Default         bool
	Forced          bool
	HearingImpaired bool
	Temporary       bool // Path is a downloaded temp file owned by the playback page.
}

// NativeOIDCStart mirrors POST /api/v1/auth/oidc/native/start.
type NativeOIDCStart struct {
	AuthURL   string `json:"auth_url"`
	State     string `json:"state"`
	ExpiresIn int    `json:"expires_in"`
}

// Actor mirrors handler.ActorResponse.
type Actor struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Type      string `json:"type"`
	SortOrder int    `json:"sort_order"`
	Thumb     string `json:"thumb,omitempty"`
}

// Rating mirrors a single media rating entry.
type Rating struct {
	Name  string   `json:"name"`
	Value float64  `json:"value"`
	Max   *float64 `json:"max,omitempty"`
}

// MediaVersion mirrors handler.MediaVersionResponse.
type MediaVersion struct {
	ID                string   `json:"id"`
	Label             string   `json:"label"`
	IsDefault         bool     `json:"is_default"`
	VideoWidth        int      `json:"video_width,omitempty"`
	VideoHeight       int      `json:"video_height,omitempty"`
	VideoCodec        string   `json:"video_codec,omitempty"`
	AudioCodec        string   `json:"audio_codec,omitempty"`
	AudioChannels     int      `json:"audio_channels,omitempty"`
	SubtitleLanguages []string `json:"subtitle_languages,omitempty"`
	StreamURL         *string  `json:"stream_url,omitempty"`
}

// MediaItem mirrors handler.MediaItemResponse. Filesystem paths are
// never exposed by the API; media is reachable only through the
// presigned poster/backdrop/stream URLs.
type MediaItem struct {
	ID                string            `json:"id"`
	Type              string            `json:"type"`
	Title             string            `json:"title"`
	SortTitle         string            `json:"sort_title,omitempty"`
	Year              *int              `json:"year,omitempty"`
	Overview          string            `json:"overview,omitempty"`
	Rating            *float64          `json:"rating,omitempty"`
	Ratings           []Rating          `json:"ratings,omitempty"`
	Duration          *int              `json:"duration,omitempty"`
	PosterURL         *string           `json:"poster_url,omitempty"`
	BackdropURL       *string           `json:"backdrop_url,omitempty"`
	StreamURL         *string           `json:"stream_url,omitempty"`
	FileName          string            `json:"file_name,omitempty"`
	Season            *int              `json:"season,omitempty"`
	Episode           *int              `json:"episode,omitempty"`
	ParentID          string            `json:"parent_id,omitempty"`
	LibraryID         string            `json:"library_id,omitempty"`
	Status            string            `json:"status,omitempty"`
	UserStatus        string            `json:"user_status,omitempty"`
	MPAA              string            `json:"mpaa,omitempty"`
	Genres            []string          `json:"genres,omitempty"`
	Studios           []string          `json:"studios,omitempty"`
	Actors            []Actor           `json:"actors,omitempty"`
	GuestStars        []Actor           `json:"guest_stars,omitempty"`
	UniqueIDs         map[string]string `json:"unique_ids,omitempty"`
	ShowID            string            `json:"show_id,omitempty"`
	Premiered         string            `json:"premiered,omitempty"`
	Outline           string            `json:"outline,omitempty"`
	Tagline           string            `json:"tagline,omitempty"`
	Countries         []string          `json:"countries,omitempty"`
	Directors         []string          `json:"directors,omitempty"`
	Credits           []string          `json:"credits,omitempty"`
	Tags              []string          `json:"tags,omitempty"`
	SetName           string            `json:"set_name,omitempty"`
	VideoCodec        string            `json:"video_codec,omitempty"`
	VideoWidth        int               `json:"video_width,omitempty"`
	VideoHeight       int               `json:"video_height,omitempty"`
	AudioCodec        string            `json:"audio_codec,omitempty"`
	AudioChannels     int               `json:"audio_channels,omitempty"`
	SubtitleLanguages []string          `json:"subtitle_languages,omitempty"`
	LogoURL           *string           `json:"logo_url,omitempty"`
	Aired             string            `json:"aired,omitempty"`
	Language          string            `json:"language,omitempty"`
	CountryCode       string            `json:"country_code,omitempty"`
	CustomRating      string            `json:"custom_rating,omitempty"`
	CollectionNumber  string            `json:"collection_number,omitempty"`
	EndDate           string            `json:"end_date,omitempty"`
	ReleaseDate       string            `json:"release_date,omitempty"`
	OriginalTitle     string            `json:"original_title,omitempty"`
	UserRating        *float64          `json:"user_rating,omitempty"`
	DateAdded         string            `json:"date_added,omitempty"`
	LastPlayed        string            `json:"last_played,omitempty"`
	Playcount         int               `json:"playcount,omitempty"`
	SetOverview       string            `json:"set_overview,omitempty"`
	Versions          []MediaVersion    `json:"versions,omitempty"`

	// Continue-watching payloads only (GET /library/continue).
	Position  int    `json:"position,omitempty"`
	Finished  bool   `json:"finished,omitempty"`
	ShowTitle string `json:"show_title,omitempty"`
}

// Poster returns the presigned poster URL or "".
func (m *MediaItem) Poster() string { return deref(m.PosterURL) }

// Backdrop returns the presigned backdrop URL or "".
func (m *MediaItem) Backdrop() string { return deref(m.BackdropURL) }

// Logo returns the presigned transparent-title-logo URL or "".
func (m *MediaItem) Logo() string { return deref(m.LogoURL) }

// Stream returns the stream URL for the item (or its default version's).
func (m *MediaItem) Stream() string {
	if m == nil {
		return ""
	}
	if u := deref(m.StreamURL); u != "" {
		return u
	}
	for _, v := range m.Versions {
		if v.IsDefault {
			return deref(v.StreamURL)
		}
	}
	return ""
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// MediaList mirrors GET /library's paginated payload.
type MediaList struct {
	Items      []MediaItem `json:"items"`
	Total      int         `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

// ListParams carries the supported /library and /library/genres filters.
// Empty fields are omitted.
type ListParams struct {
	Type      string
	Query     string
	Genre     string
	LibraryID string
	Status    string
	Sort      string
	Page      int
	PageSize  int
}

// Library mirrors GET /libraries entries.
type Library struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	ProviderID     string `json:"provider_id"`
	SourcePath     string `json:"source_path"`
	MetadataSource string `json:"metadata_source"`
	ItemCount      int    `json:"item_count"`
	MovieCount     int    `json:"movie_count"`
	ShowCount      int    `json:"show_count"`
	EpisodeCount   int    `json:"episode_count"`
}

// Progress mirrors GET /media/{id}/progress.
type Progress struct {
	Position int  `json:"position"`
	Duration int  `json:"duration"`
	Finished bool `json:"finished"`
}

// ExternalPlayer mirrors playback.DriverInfo.
type ExternalPlayer struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Found          bool   `json:"found"`
	StartSupported bool   `json:"start_supported"`
}

// Label returns the display label for a driver.
func (p ExternalPlayer) Label() string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

// ExternalPlayRequest is the POST body for external playback (player optional).
type ExternalPlayRequest struct {
	Player string `json:"player,omitempty"`
}

// ExternalPlayResult mirrors the external-play success payload.
type ExternalPlayResult struct {
	Launched bool   `json:"launched"`
	Player   string `json:"player"`
	Position int    `json:"position"`
}
