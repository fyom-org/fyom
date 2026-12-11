package service

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/language"
)

// ExternalSubtitle describes an external subtitle file sitting next to a
// media file, following Jellyfin's external-stream naming convention:
// "<media base>[.<flag-or-language-or-title>...].<format>", e.g.
// "Film.en.sdh.srt" or "Episode.S01E01.[Group].ja.zh.default.ass".
type ExternalSubtitle struct {
	FileName string `json:"file_name"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Format   string `json:"format"`

	Default         bool `json:"default,omitempty"`
	Forced          bool `json:"forced,omitempty"`
	HearingImpaired bool `json:"hearing_impaired,omitempty"`

	// Path is the full on-disk path. Server-internal only; never serialized.
	Path string `json:"-"`
}

// subtitleFileExtensions lists the sidecar formats the liberika web player
// accepts via addSubtitle(text) (ASS/SSA/SRT/WebVTT). Jellyfin also
// recognizes .sami/.smi/.sub/.sup/.mks, but liberika cannot render those,
// so they are deliberately not offered.
var subtitleFileExtensions = map[string]bool{
	".ass": true,
	".ssa": true,
	".srt": true,
	".vtt": true,
}

// FindExternalSubtitles returns the external subtitles for the media file
// whose extension-less base name is mediaBase, discovered in dir. The
// result is sorted by file name (os.ReadDir order), which makes the
// positional index stable between calls against an unchanged directory.
// A missing/unreadable directory yields nil.
func FindExternalSubtitles(dir, mediaBase string) []ExternalSubtitle {
	if dir == "" || mediaBase == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var subs []ExternalSubtitle
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		sub, ok := ParseExternalSubtitleName(mediaBase, entry.Name())
		if !ok {
			continue
		}
		sub.Path = filepath.Join(dir, entry.Name())
		subs = append(subs, sub)
	}
	return subs
}

// ParseExternalSubtitleName reports whether fileName is an external
// subtitle for the media whose extension-less base name is mediaBase, and
// if so parses its naming suffix.
//
// The suffix after the media base (".en.sdh", ".[Group].ja.zh.default", …)
// is walked right-to-left, mirroring Jellyfin's ExternalPathParser:
//   - a token containing "default" sets Default;
//   - a token containing "forced" or "foreign" sets Forced;
//   - "sdh"/"cc" set HearingImpaired;
//   - the rightmost language token becomes Language; "hi" alongside
//     another language means hearing-impaired rather than Hindi, while
//     "hi" on its own is the Hindi language;
//   - every remaining token is kept, in order, as the Title.
func ParseExternalSubtitleName(mediaBase, fileName string) (ExternalSubtitle, bool) {
	ext := strings.ToLower(filepath.Ext(fileName))
	if !subtitleFileExtensions[ext] {
		return ExternalSubtitle{}, false
	}
	nameNoExt := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	if mediaBase == "" || len(nameNoExt) < len(mediaBase) {
		return ExternalSubtitle{}, false
	}
	if !strings.EqualFold(nameNoExt[:len(mediaBase)], mediaBase) {
		return ExternalSubtitle{}, false
	}
	rest := nameNoExt[len(mediaBase):]
	if rest != "" && !strings.HasPrefix(rest, ".") {
		return ExternalSubtitle{}, false
	}

	sub := ExternalSubtitle{
		FileName: fileName,
		Format:   strings.TrimPrefix(ext, "."),
	}
	if rest == "" {
		return sub, true
	}

	tokens := strings.Split(rest[1:], ".")
	var titleParts []string
	for i := len(tokens) - 1; i >= 0; i-- {
		tok := tokens[i]
		if tok == "" {
			continue
		}
		lower := strings.ToLower(tok)
		switch {
		case strings.Contains(lower, "default"):
			sub.Default = true
		case strings.Contains(lower, "forced"), strings.Contains(lower, "foreign"):
			sub.Forced = true
		case lower == "sdh" || lower == "cc":
			sub.HearingImpaired = true
		default:
			code, isLanguage := parseSubtitleLanguage(tok)
			switch {
			case isLanguage && sub.Language == "":
				sub.Language = code
			case isLanguage && primarySubtag(sub.Language) == "hi":
				sub.HearingImpaired = true
				sub.Language = code
			case lower == "hi":
				sub.HearingImpaired = true
			default:
				titleParts = append([]string{tok}, titleParts...)
			}
		}
	}
	sub.Title = strings.Join(titleParts, ".")
	return sub, true
}

// parseSubtitleLanguage canonicalizes a single naming token as a BCP 47
// language tag ("en", "en-US", "zh-Hans", "chi" -> "zh"). Tokens that are
// not well-formed known languages (titles, group names) report false.
func parseSubtitleLanguage(token string) (string, bool) {
	if token == "" || strings.Contains(token, " ") {
		return "", false
	}
	tag, err := language.Parse(token)
	if err != nil {
		return "", false
	}
	return tag.String(), true
}

func primarySubtag(tag string) string {
	primary, _, _ := strings.Cut(tag, "-")
	return strings.ToLower(primary)
}

// DecodeSubtitleToUTF8 converts subtitle bytes in a legacy encoding
// (UTF-16LE/BE with or without BOM, GBK, Shift_JIS) to UTF-8 so text
// consumers, which fetch subtitles as UTF-8, can parse them. Valid UTF-8
// passes through with any BOM stripped. On decode error the original
// bytes are returned unchanged.
func DecodeSubtitleToUTF8(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFF && b[1] == 0xFE:
			return decodeSubtitleWith(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), b)
		case b[0] == 0xFE && b[1] == 0xFF:
			return decodeSubtitleWith(unicode.UTF16(unicode.BigEndian, unicode.UseBOM), b)
		}
	}
	if order, ok := sniffUTF16Order(b); ok {
		return decodeSubtitleWith(unicode.UTF16(order, unicode.IgnoreBOM), b)
	}
	if utf8.Valid(b) {
		return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	}
	gbk := decodeSubtitleWith(simplifiedchinese.GBK, b)
	sjis := decodeSubtitleWith(japanese.ShiftJIS, b)
	// GBK can decode Shift_JIS bytes into plausible Han characters with
	// no replacement runes, so replacement count alone cannot separate
	// them. Fullwidth kana only appear when Japanese was decoded as
	// Shift_JIS, which is a reliable signal.
	switch {
	case containsKana(sjis) && !containsKana(gbk):
		return sjis
	case !containsKana(gbk) && bytes.Count(sjis, []byte{0xEF, 0xBF, 0xBD}) < bytes.Count(gbk, []byte{0xEF, 0xBF, 0xBD}):
		return sjis
	}
	return gbk
}

func containsKana(b []byte) bool {
	for _, r := range string(b) {
		if (r >= 0x3040 && r <= 0x30FF) || (r >= 0x31F0 && r <= 0x31FF) {
			return true
		}
	}
	return false
}

func decodeSubtitleWith(enc encoding.Encoding, b []byte) []byte {
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return b
	}
	return out
}

// sniffUTF16Order detects BOM-less UTF-16 by the zero-byte pattern of
// ASCII-heavy text (second byte of each pair for LE, first for BE).
func sniffUTF16Order(b []byte) (unicode.Endianness, bool) {
	if len(b) < 4 || len(b)%2 != 0 {
		return false, false
	}
	pairs := min(len(b)/2, 512)
	var evenZero, oddZero int
	for i := range pairs {
		if b[2*i] == 0 {
			evenZero++
		}
		if b[2*i+1] == 0 {
			oddZero++
		}
	}
	switch {
	case oddZero > pairs/2 && evenZero == 0:
		return unicode.LittleEndian, true
	case evenZero > pairs/2 && oddZero == 0:
		return unicode.BigEndian, true
	}
	return false, false
}
