package service

import (
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
)

func TestMovieLegacyIMDbIDIsNotMappedToTVDB(t *testing.T) {
	nfo, err := ParseMovieNFO(strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<movie>
    <title>Ghost in the Shell 2: Innocence</title>
    <imdbid>tt0347246</imdbid>
    <tmdbid>12140</tmdbid>
    <id>tt0347246</id>
</movie>`))
	if err != nil {
		t.Fatal(err)
	}
	item := &model.MediaItem{}
	applyMovieNFOFields(item, nfo)

	got := decodeIDs(t, item.UniqueIDs)
	if got["imdb"] != "tt0347246" || got["tmdb"] != "12140" {
		t.Fatalf("unique_ids = %v, want imdb=tt0347246 tmdb=12140", got)
	}
	if _, ok := got["tvdb"]; ok {
		t.Fatalf("IMDb legacy id must not be stored as tvdb: %v", got)
	}
}

func TestMovieLegacyNumericIDMapsToTVDB(t *testing.T) {
	item := &model.MediaItem{}
	applyMovieNFOFields(item, &model.NFOMovie{
		Title:    "Legacy",
		LegacyID: "413522",
	})
	got := decodeIDs(t, item.UniqueIDs)
	if got["tvdb"] != "413522" {
		t.Fatalf("unique_ids = %v, want tvdb=413522", got)
	}
}

func TestLegacyIDMatchingTMDBIsNotTVDB(t *testing.T) {
	item := &model.MediaItem{}
	applyMovieNFOFields(item, &model.NFOMovie{
		Title:    "Duplicate TMDB",
		TmdbID:   "12140",
		LegacyID: "12140",
	})
	got := decodeIDs(t, item.UniqueIDs)
	if got["tmdb"] != "12140" {
		t.Fatalf("unique_ids = %v, want tmdb=12140", got)
	}
	if _, ok := got["tvdb"]; ok {
		t.Fatalf("legacy id matching tmdbid must not be stored as tvdb: %v", got)
	}
}

func TestExplicitTVDBWinsOverLegacyID(t *testing.T) {
	item := &model.MediaItem{}
	applyMovieNFOFields(item, &model.NFOMovie{
		Title:    "Explicit",
		TvdbID:   "4681",
		LegacyID: "tt0347246",
	})
	got := decodeIDs(t, item.UniqueIDs)
	if got["tvdb"] != "4681" || got["imdb"] != "tt0347246" {
		t.Fatalf("unique_ids = %v, want tvdb=4681 imdb=tt0347246", got)
	}
}

func TestShowAndEpisodeLegacyIDFields(t *testing.T) {
	show := &model.MediaItem{}
	applyShowNFOFields(show, &model.NFOTVShow{
		Title:    "Show",
		LegacyID: "tt1234567",
	})
	if got := decodeIDs(t, show.UniqueIDs); got["imdb"] != "tt1234567" {
		t.Fatalf("show unique_ids = %v, want imdb=tt1234567", got)
	}

	ep := &model.MediaItem{}
	applyEpisodeNFOFields(ep, &model.NFOEpisode{
		Title:    "Episode",
		ImdbID:   "tt0767010",
		TvdbID:   "127270",
		LegacyID: "tt0767010",
	})
	got := decodeIDs(t, ep.UniqueIDs)
	if got["imdb"] != "tt0767010" || got["tvdb"] != "127270" {
		t.Fatalf("episode unique_ids = %v, want imdb=tt0767010 tvdb=127270", got)
	}
}
