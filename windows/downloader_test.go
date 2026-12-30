package main

import (
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	validCases := []struct {
		in   string
		want string
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://www.bilibili.com/video/BV1GJ411x7h7", "https://www.bilibili.com/video/BV1GJ411x7h7"},
		{"【超讚影片】https://b23.tv/abc1234", "https://b23.tv/abc1234"},
		{"看看這個影片 https://youtu.be/dQw4w9WgXcQ。", "https://youtu.be/dQw4w9WgXcQ"},
		{"(https://vimeo.com/123456)！」", "https://vimeo.com/123456"},
	}
	for _, tc := range validCases {
		got, err := ValidateURL(tc.in)
		if err != nil {
			t.Errorf("ValidateURL(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ValidateURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalidCases := []string{
		"",
		"not-a-url",
		"ftp://example.com/video.mp4",
		"http://localhost:8000/test",
		"http://127.0.0.1/a",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.1/secret",
		"http://192.168.1.1/",
	}
	for _, bad := range invalidCases {
		if got, err := ValidateURL(bad); err == nil {
			t.Errorf("ValidateURL(%q) expected error, got %q", bad, got)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	if got := SanitizeFilename(`測試:影片/標題*?<>|`, "mp4"); got != "測試 影片 標題.mp4" {
		t.Errorf("unexpected sanitized name: %q", got)
	}
	longTitle := strings.Repeat("中", 150)
	got := SanitizeFilename(longTitle, "mp3")
	if !strings.HasSuffix(got, ".mp3") {
		t.Errorf("expected .mp3 suffix, got %q", got)
	}
	runes := []rune(strings.TrimSuffix(got, ".mp3"))
	if len(runes) != 120 {
		t.Errorf("expected 120 runes, got %d", len(runes))
	}
	if got := SanitizeFilename("   ...  ", "mp4"); got != "media.mp4" {
		t.Errorf("expected fallback media.mp4, got %q", got)
	}
}

func TestFormatDuration(t *testing.T) {
	f1 := 3661.0
	f2 := 125.0
	if got := FormatDuration(&f1); got != "1:01:01" {
		t.Errorf("got %q, want 1:01:01", got)
	}
	if got := FormatDuration(&f2); got != "2:05" {
		t.Errorf("got %q, want 2:05", got)
	}
	if got := FormatDuration(nil); got != "--:--" {
		t.Errorf("got %q, want --:--", got)
	}
}

func TestExtractResolutions(t *testing.T) {
	h1080, h720, h2160 := 1080, 720, 2160
	opts, audioOnly := ExtractResolutions([]ytFormat{
		{VCodec: "avc1", Height: &h1080},
		{VCodec: "avc1", Height: &h720},
		{VCodec: "vp9", Height: &h2160},
		{VCodec: "none", Height: nil},
	})
	if audioOnly {
		t.Fatal("expected audioOnly=false")
	}
	want := []string{"best", "2160", "1080", "720"}
	if len(opts) != len(want) {
		t.Fatalf("len=%d, want %d", len(opts), len(want))
	}
	for i, w := range want {
		if opts[i].Value != w {
			t.Errorf("opts[%d].Value = %q, want %q", i, opts[i].Value, w)
		}
	}

	opts2, audioOnly2 := ExtractResolutions([]ytFormat{{VCodec: "none", Height: nil}})
	if !audioOnly2 || len(opts2) != 0 {
		t.Errorf("expected audioOnly=true with empty opts, got audioOnly=%v opts=%v", audioOnly2, opts2)
	}
}

func TestTranslateYtDlpError(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"ERROR: This video is DRM protected", "DRM"},
		{"ERROR: Private video. Sign in if you've been granted access", "私人"},
		{"ERROR: Video unavailable", "無法存取"},
		{"ERROR: Unsupported URL: https://example.com", "無法識別"},
		{"ERROR: urlopen error timed out", "逾時"},
	}
	for _, tc := range cases {
		got := TranslateYtDlpError(tc.raw)
		if !strings.Contains(got, tc.want) {
			t.Errorf("TranslateYtDlpError(%q) = %q, expected substring %q", tc.raw, got, tc.want)
		}
	}
}

func TestProgressAndDoneParsing(t *testing.T) {
	upd, ok := parseProgressLine("MEDIADROP_PROG|downloading|512000|1024000|NA|204800.5|3", "mp4")
	if !ok || upd.Status != "downloading" || upd.Percent != 50.0 || upd.ETA == nil || *upd.ETA != 3 {
		t.Errorf("unexpected progress parse: ok=%v upd=%+v", ok, upd)
	}

	fin, ok := parseProgressLine("MEDIADROP_PROG|finished|1024000|1024000|NA|NA|NA", "mp3")
	if !ok || fin.Status != "processing" || !strings.Contains(fin.Stage, "MP3") {
		t.Errorf("unexpected finished parse: ok=%v upd=%+v", ok, fin)
	}

	pp, ok := parsePostProcessLine("MEDIADROP_PP|started|ExtractAudio", "mp3")
	if !ok || pp.Status != "processing" {
		t.Errorf("unexpected postprocess parse: ok=%v upd=%+v", ok, pp)
	}

	extKey, fp, title, ok := parseDoneLine(`MEDIADROP_DONE|Youtube|C:\tmp\abc.mp4|Part 1 | Final`)
	if !ok || extKey != "Youtube" || fp != `C:\tmp\abc.mp4` || title != "Part 1 | Final" {
		t.Errorf("unexpected done parse: ok=%v ext=%q fp=%q title=%q", ok, extKey, fp, title)
	}
}

func TestEnvCaseInsensitiveHelpers(t *testing.T) {
	env := []string{`Path=C:\Windows\System32`, "FOO=bar"}
	env = prependPathEnv(env, `C:\MediaDrop\bin`)
	foundPath := 0
	for _, entry := range env {
		if strings.HasPrefix(strings.ToLower(entry), "path=") {
			foundPath++
			if !strings.HasPrefix(entry, `Path=C:\MediaDrop\bin`) {
				t.Errorf("expected prepended path, got %q", entry)
			}
		}
	}
	if foundPath != 1 {
		t.Errorf("expected exactly 1 Path entry, got %d (%v)", foundPath, env)
	}

	env = setEnvVar(env, "PYTHONUTF8", "1")
	env = setEnvVar(env, "pythonutf8", "1")
	count := 0
	for _, entry := range env {
		if strings.HasPrefix(strings.ToLower(entry), "pythonutf8=") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected exactly 1 PYTHONUTF8 entry, got %d (%v)", count, env)
	}
}
