package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func writeEnvelope(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    0,
		"message": "ok",
		"data":    data,
	})
}

func fakeAPI(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/status", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(w, 200, map[string]any{
			"initialized": true, "allow_registration": false,
			"default_locale": "en", "supported_locales": []string{"en", "zh", "ja"},
		})
	})
	mux.HandleFunc("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Username != "alice" || body.Password != "secret" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "message": "bad creds", "error_code": "unauthorized"})
			return
		}
		writeEnvelope(w, 200, map[string]any{
			"access_token": "tok-123", "token_type": "Bearer", "expires_in": 86400,
			"user": map[string]any{"id": "u1", "username": "alice", "role": "user"},
		})
	})
	mux.HandleFunc("/api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "message": "no", "error_code": "guest_disabled"})
			return
		}
		writeEnvelope(w, 200, map[string]any{"id": "u1", "username": "alice", "role": "admin", "preferred_language": "zh"})
	})
	mux.HandleFunc("/api/v1/auth/me/preferences", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("preferences method = %s", r.Method)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode preferences body: %v", err)
		}
		writeEnvelope(w, http.StatusOK, map[string]any{
			"user": map[string]any{
				"id": "u1", "username": "alice", "role": "admin",
				"preferred_language":       body["preferred_language"],
				"preferred_audio_langs":    body["preferred_audio_langs"],
				"preferred_subtitle_langs": body["preferred_subtitle_langs"],
			},
		})
	})
	mux.HandleFunc("/api/v1/library/import-jobs/active", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(w, http.StatusOK, map[string]any{
			"items": []map[string]any{{"id": "job1", "library_id": "lib1", "status": "running", "total_items": 4, "done_items": 2, "stage": "importing"}},
		})
	})
	mux.HandleFunc("/api/v1/library", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "2" {
			t.Errorf("page=%q want 2", r.URL.Query().Get("page"))
		}
		poster := "/api/v1/media/m1/poster?token=x"
		writeEnvelope(w, 200, map[string]any{
			"items": []map[string]any{{
				"id": "m1", "type": "movie", "title": "Film", "poster_url": poster,
				"versions": []map[string]any{{"id": "v1", "label": "4K", "is_default": true, "stream_url": "/api/v1/media/v1/stream?token=y"}},
			}},
			"total": 42, "page": 2, "page_size": 20, "total_pages": 3,
		})
	})
	mux.HandleFunc("/api/v1/library/by-status", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("status") != "watching" || q.Get("page") != "2" || q.Get("limit") != "20" || q.Get("library_id") != "lib-1" {
			t.Errorf("by-status query = %v", q)
		}
		writeEnvelope(w, 200, map[string]any{
			"items": []map[string]any{{"id": "m1", "type": "movie", "title": "Film", "user_status": "watching"}},
			"total": 21, "page": 2, "limit": 20,
		})
	})
	mux.HandleFunc("/api/v1/media/m1/poster", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("PNGDATA"))
	})
	mux.HandleFunc("/api/v1/media/m1/status", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/v1/admin/users", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeEnvelope(w, http.StatusOK, []map[string]any{{
				"id": "u1", "username": "alice", "role": "user",
				"disabled": false, "oidc": true, "current": false,
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			}})
		case http.MethodPost:
			var body AdminUserCreate
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("create body: %v", err)
			}
			if body.Username != "bob" || body.Password != "secret123" || body.Role != "user" {
				t.Errorf("create body = %+v", body)
			}
			writeEnvelope(w, http.StatusCreated, map[string]any{"id": "u2", "username": body.Username, "role": body.Role})
		default:
			t.Errorf("method %s", r.Method)
		}
	})
	mux.HandleFunc("/api/v1/admin/users/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/users/u1":
			switch r.Method {
			case http.MethodPut:
				var body AdminUserUpdate
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("update body: %v", err)
				}
				if body.Role != "admin" || !body.Disabled {
					t.Errorf("update body = %+v", body)
				}
				writeEnvelope(w, http.StatusOK, map[string]any{"id": "u1", "username": "alice", "role": body.Role, "disabled": body.Disabled})
			case http.MethodDelete:
				writeEnvelope(w, http.StatusOK, map[string]any{"id": "u1"})
			default:
				t.Errorf("method %s", r.Method)
			}
		case "/api/v1/admin/users/u1/password":
			if r.Method != http.MethodPut {
				t.Errorf("password method %s", r.Method)
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("password body: %v", err)
			}
			if body["password"] != "newsecret123" {
				t.Errorf("password body = %v", body)
			}
			writeEnvelope(w, http.StatusOK, map[string]any{"id": "u1", "username": "alice", "role": "user"})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	return mux
}

func TestLoginStoresTokenAndMeSendsAuth(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	ctx := context.Background()

	if _, err := c.Me(ctx); err == nil {
		t.Fatal("Me without token should fail")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "guest_disabled" {
			t.Fatalf("want guest_disabled APIError, got %v", err)
		}
	}

	login, err := c.Login(ctx, "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if login.EffectiveToken() != "tok-123" || c.Token() != "tok-123" {
		t.Fatalf("token not stored: %q %q", login.EffectiveToken(), c.Token())
	}
	me, err := c.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if me.Username != "alice" || !me.IsAdmin() || me.PreferredLanguage != "zh" {
		t.Fatalf("unexpected me: %+v", me)
	}
}

func TestActiveImportJobs(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	jobs, err := c.ActiveImportJobs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].ID != "job1" || jobs[0].LibraryID != "lib1" || jobs[0].DoneItems != 2 {
		t.Fatalf("active jobs = %+v", jobs)
	}
}

func TestUpdatePreferencesUnwrapsUpdatedAdminUser(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	updated, err := c.UpdatePreferences(context.Background(), "ja", "ja,en", "zh,ja")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != "u1" || !updated.IsAdmin() {
		t.Fatalf("updated user lost identity or role: %+v", updated)
	}
	if updated.PreferredLanguage != "ja" || updated.PreferredAudioLangs != "ja,en" || updated.PreferredSubtitleLangs != "zh,ja" {
		t.Fatalf("updated preferences = %+v", updated)
	}
}

func TestLoginFailureSurfacesErrorCode(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	_, err := c.Login(context.Background(), "alice", "wrong")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsUnauthorized() || apiErr.Code != "unauthorized" {
		t.Fatalf("want unauthorized, got %v", err)
	}
	if c.Token() != "" {
		t.Fatal("token must stay empty on failed login")
	}
}

func TestListAndFetchBytes(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	ctx := context.Background()
	list, err := c.ListMedia(ctx, ListParams{Page: 2, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 42 || len(list.Items) != 1 {
		t.Fatalf("unexpected list: %+v", list)
	}
	item := list.Items[0]
	if item.Poster() == "" || !strings.Contains(item.Stream(), "v1/stream") {
		t.Fatalf("urls: poster=%q stream=%q", item.Poster(), item.Stream())
	}
	data, err := c.FetchBytes(ctx, item.Poster())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "PNGDATA" {
		t.Fatalf("bytes=%q", data)
	}
	if err := c.SetStatus(ctx, "m1", "watched"); err != nil {
		t.Fatal(err)
	}
}

// The detail fields the web UI renders (logo, dates, collection) must
// survive decoding so the native UI can show them too.
func TestListByStatusUsesPageAndLibrary(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	list, err := c.ListByStatus(context.Background(), "watching", 2, 20, "lib-1")
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 21 || len(list.Items) != 1 || list.Items[0].UserStatus != "watching" {
		t.Fatalf("unexpected by-status list: %+v", list)
	}
}

func TestAdminUserManagementRequests(t *testing.T) {
	c := NewInProcess(fakeAPI(t))
	ctx := context.Background()

	users, err := c.AdminUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Username != "alice" || !users[0].OIDC {
		t.Fatalf("users = %+v", users)
	}

	created, err := c.AdminCreateUser(ctx, AdminUserCreate{Username: "bob", Password: "secret123", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "u2" || created.Username != "bob" {
		t.Fatalf("created = %+v", created)
	}

	updated, err := c.AdminUpdateUser(ctx, "u1", AdminUserUpdate{Role: "admin", Disabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role != "admin" || !updated.Disabled {
		t.Fatalf("updated = %+v", updated)
	}

	if err := c.AdminResetUserPassword(ctx, "u1", "newsecret123"); err != nil {
		t.Fatal(err)
	}
	if err := c.AdminDeleteUser(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
}

func TestMediaItemDetailFieldsDecode(t *testing.T) {
	var item MediaItem
	err := json.Unmarshal([]byte(`{
		"id":"m1","logo_url":"/api/v1/media/m1/logo?token=x",
		"country_code":"US","custom_rating":"PG-13","collection_number":"42",
		"end_date":"2024-12-31","release_date":"2024-01-02",
		"date_added":"2025-01-01T00:00:00Z","last_played":"2025-06-01T00:00:00Z",
		"playcount":3,"set_overview":"All films."
	}`), &item)
	if err != nil {
		t.Fatal(err)
	}
	if got := item.Logo(); got != "/api/v1/media/m1/logo?token=x" {
		t.Fatalf("Logo() = %q", got)
	}
	if item.CountryCode != "US" || item.CustomRating != "PG-13" || item.CollectionNumber != "42" ||
		item.EndDate != "2024-12-31" || item.ReleaseDate != "2024-01-02" ||
		item.DateAdded != "2025-01-01T00:00:00Z" || item.LastPlayed != "2025-06-01T00:00:00Z" ||
		item.Playcount != 3 || item.SetOverview != "All films." {
		t.Fatalf("detail fields not decoded: %+v", item)
	}
	if got := (&MediaItem{}).Logo(); got != "" {
		t.Fatalf("empty Logo() = %q, want \"\"", got)
	}
}

func TestMediaItemContinueShowTitleDecode(t *testing.T) {
	var item MediaItem
	if err := json.Unmarshal([]byte(`{
		"id":"ep1","type":"episode","title":"The Second Episode",
		"show_id":"show1","show_title":"A Show","season":1,"episode":2,
		"position":60,"duration":1200
	}`), &item); err != nil {
		t.Fatal(err)
	}
	if item.ShowTitle != "A Show" || item.Season == nil || *item.Season != 1 ||
		item.Episode == nil || *item.Episode != 2 || item.Position != 60 ||
		item.Duration == nil || *item.Duration != 1200 {
		t.Fatalf("continue-watching fields not decoded: %+v", item)
	}
}

func TestRemoteTransport(t *testing.T) {
	srv := httptest.NewServer(fakeAPI(t))
	defer srv.Close()
	c := New(srv.URL)
	st, err := c.SystemStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Initialized || len(st.SupportedLocales) != 3 {
		t.Fatalf("unexpected status: %+v", st)
	}
}
