package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// TestParseExternalSubtitleName covers Jellyfin's ExternalPathParser
// semantics (right-to-left token walk) plus the naming patterns of the
// reference library (".zh.ass", ".ja.zh.ass", ".[Group].ja.zh.default.ass").
func TestParseExternalSubtitleName(t *testing.T) {
	tests := []struct {
		name      string
		mediaBase string
		fileName  string
		wantOK    bool
		want      ExternalSubtitle
	}{
		{
			name:      "bare subtitle at media base",
			mediaBase: "Film (2019)",
			fileName:  "Film (2019).ass",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film (2019).ass", Format: "ass"},
		},
		{
			name:      "language with region underscore",
			mediaBase: "Film",
			fileName:  "Film.en_us.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.en_us.srt", Language: "en-US", Format: "srt"},
		},
		{
			name:      "sdh flag after language",
			mediaBase: "Film",
			fileName:  "Film.en.sdh.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.en.sdh.srt", Language: "en", Format: "srt", HearingImpaired: true},
		},
		{
			name:      "default only",
			mediaBase: "Film",
			fileName:  "Film.default.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.default.srt", Format: "srt", Default: true},
		},
		{
			name:      "default and forced around language",
			mediaBase: "Film",
			fileName:  "Film.default.en.forced.ass",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.default.en.forced.ass", Language: "en", Format: "ass", Default: true, Forced: true},
		},
		{
			name:      "foreign is a forced alias",
			mediaBase: "Film",
			fileName:  "Film.foreign.ja.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.foreign.ja.srt", Language: "ja", Format: "srt", Forced: true},
		},
		{
			name:      "cc is a hearing-impaired alias",
			mediaBase: "Film",
			fileName:  "Film.en.cc.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.en.cc.srt", Language: "en", Format: "srt", HearingImpaired: true},
		},
		{
			name:      "hi alone is Hindi",
			mediaBase: "Film",
			fileName:  "Film.hi.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.hi.srt", Language: "hi", Format: "srt"},
		},
		{
			name:      "hi before another language is hearing-impaired",
			mediaBase: "Film",
			fileName:  "Film.hi.en.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.hi.en.srt", Language: "en", Format: "srt", HearingImpaired: true},
		},
		{
			name:      "hi after another language is hearing-impaired",
			mediaBase: "Film",
			fileName:  "Film.en.hi.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.en.hi.srt", Language: "en", Format: "srt", HearingImpaired: true},
		},
		{
			name:      "rightmost language wins, earlier becomes title",
			mediaBase: "Film",
			fileName:  "Film.fr.en.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.fr.en.srt", Language: "en", Title: "fr", Format: "srt"},
		},
		{
			name:      "title tokens preserved in order",
			mediaBase: "Film",
			fileName:  "Film.title.en.fr.srt",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Film.title.en.fr.srt", Language: "fr", Title: "title.en", Format: "srt"},
		},
		{
			name:      "reference library zh episode",
			mediaBase: "[Group]-S1E1",
			fileName:  "[Group]-S1E1.zh.ass",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "[Group]-S1E1.zh.ass", Language: "zh", Format: "ass"},
		},
		{
			name:      "reference library ja.zh episode",
			mediaBase: "[Group]-S1E5",
			fileName:  "[Group]-S1E5.ja.zh.ass",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "[Group]-S1E5.ja.zh.ass", Language: "zh", Title: "ja", Format: "ass"},
		},
		{
			name:      "reference library group and default flags",
			mediaBase: "[Group]-S1E7",
			fileName:  "[Group]-S1E7.[SweetSub].ja.zh.default.ass",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "[Group]-S1E7.[SweetSub].ja.zh.default.ass", Language: "zh", Title: "[SweetSub].ja", Format: "ass", Default: true},
		},
		{
			name:      "ssa sidecar",
			mediaBase: "Ep",
			fileName:  "Ep.zh.ssa",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "Ep.zh.ssa", Language: "zh", Format: "ssa"},
		},
		{
			name:      "prefix and format are case-insensitive",
			mediaBase: "film",
			fileName:  "FILM.EN.SRT",
			wantOK:    true,
			want:      ExternalSubtitle{FileName: "FILM.EN.SRT", Language: "en", Format: "srt"},
		},
		{
			name:      "unsupported format sub",
			mediaBase: "Film",
			fileName:  "Film.en.sub",
			wantOK:    false,
		},
		{
			name:      "unsupported format txt",
			mediaBase: "Film",
			fileName:  "Film.en.txt",
			wantOK:    false,
		},
		{
			name:      "video file itself",
			mediaBase: "Film",
			fileName:  "Film.mkv",
			wantOK:    false,
		},
		{
			name:      "different media base",
			mediaBase: "Film",
			fileName:  "Other Movie.en.srt",
			wantOK:    false,
		},
		{
			name:      "base prefix without delimiter",
			mediaBase: "Film",
			fileName:  "Film2.en.srt",
			wantOK:    false,
		},
		{
			name:      "empty media base",
			mediaBase: "",
			fileName:  "Film.en.srt",
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseExternalSubtitleName(tt.mediaBase, tt.fileName)
			assert.Equal(t, tt.wantOK, ok)
			if tt.wantOK {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestFindExternalSubtitles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"Ep.mkv",
		"Ep.zh.ass",
		"Ep.ja.ass",
		"Ep.en.sdh.srt",
		"Ep2.zh.ass", // different episode
		"Ep.nfo",     // not a subtitle
		"notes.txt",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))
	}

	subs := FindExternalSubtitles(dir, "Ep")
	require.Len(t, subs, 3)
	assert.Equal(t, "Ep.en.sdh.srt", subs[0].FileName)
	assert.Equal(t, "Ep.ja.ass", subs[1].FileName)
	assert.Equal(t, "Ep.zh.ass", subs[2].FileName)
	for _, sub := range subs {
		assert.Equal(t, filepath.Join(dir, sub.FileName), sub.Path)
	}

	assert.Empty(t, FindExternalSubtitles(filepath.Join(dir, "missing"), "Ep"))
	assert.Empty(t, FindExternalSubtitles(dir, ""))
}

func TestDecodeSubtitleToUTF8(t *testing.T) {
	encode := func(enc encoding.Encoding, s string) []byte {
		b, err := enc.NewEncoder().Bytes([]byte(s))
		require.NoError(t, err)
		return b
	}

	const mixed = "[Script Info]\r\nTitle: 中文字幕 日本語テスト\r\n"
	tests := []struct {
		name  string
		input []byte
		want  string
	}{
		{
			name:  "utf16le with BOM",
			input: encode(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), mixed),
			want:  mixed,
		},
		{
			name:  "utf16be with BOM",
			input: encode(unicode.UTF16(unicode.BigEndian, unicode.UseBOM), mixed),
			want:  mixed,
		},
		{
			name:  "utf16le without BOM",
			input: encode(unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), mixed),
			want:  mixed,
		},
		{
			name:  "utf8 passthrough",
			input: []byte(mixed),
			want:  mixed,
		},
		{
			name:  "utf8 BOM stripped",
			input: append([]byte{0xEF, 0xBB, 0xBF}, mixed...),
			want:  mixed,
		},
		{
			name:  "gbk",
			input: encode(simplifiedchinese.GBK, "中文测试字幕 test"),
			want:  "中文测试字幕 test",
		},
		{
			name:  "shift_jis",
			input: encode(japanese.ShiftJIS, "日本語テスト字幕 test"),
			want:  "日本語テスト字幕 test",
		},
		{
			name:  "empty",
			input: nil,
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DecodeSubtitleToUTF8(tt.input)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
