package services

import (
	"context"
	"os"
	"testing"
)

func TestCleanCoverQuery(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"[EPUB] 三体 (2008)", "三体"},
		{"《百年孤独》（精校版）", "百年孤独"},
		{"  【PDF】Clean Code (2023)  ", "Clean Code"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := CleanCoverQuery(tc.in); got != tc.want {
			t.Errorf("CleanCoverQuery(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateCoverURL(t *testing.T) {
	allowed := []string{
		"https://covers.openlibrary.org/b/id/12345-L.jpg",
		"https://books.google.com/books/content?id=abc&zoom=2",
		"https://img2.doubanio.com/view/subject/l/public/s12345.jpg",
		"https://wfqqreader-1252317822.image.myqcloud.com/t6_12345.jpg",
	}
	for _, u := range allowed {
		if _, err := ValidateCoverURL(u); err != nil {
			t.Errorf("expected allowed URL %q, got error: %v", u, err)
		}
	}

	blocked := []string{
		"http://127.0.0.1:8080/secret.jpg",
		"http://169.254.169.254/latest/meta-data/",
		"http://localhost/cover.jpg",
		"file:///etc/passwd",
		"https://evil.example.com/cover.jpg",
	}
	for _, u := range blocked {
		if _, err := ValidateCoverURL(u); err == nil {
			t.Errorf("expected blocked URL %q, but validation succeeded", u)
		}
	}
}

func TestDetectImageFormat(t *testing.T) {
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}
	if ext, ct, ok := detectImageFormat(jpg); !ok || ext != ".jpg" || ct != "image/jpeg" {
		t.Errorf("jpeg detection failed: ext=%q ct=%q ok=%v", ext, ct, ok)
	}

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0x00}
	if ext, ct, ok := detectImageFormat(png); !ok || ext != ".png" || ct != "image/png" {
		t.Errorf("png detection failed: ext=%q ct=%q ok=%v", ext, ct, ok)
	}

	webp := []byte{'R', 'I', 'F', 'F', 0x00, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P'}
	if ext, ct, ok := detectImageFormat(webp); !ok || ext != ".webp" || ct != "image/webp" {
		t.Errorf("webp detection failed: ext=%q ct=%q ok=%v", ext, ct, ok)
	}

	html := []byte("<html><body>403 Forbidden</body></html>")
	if _, _, ok := detectImageFormat(html); ok {
		t.Errorf("expected HTML to be rejected as image")
	}
}

func TestCoverURLUpgrades(t *testing.T) {
	if got := upgradeWeReadCover("http://wfqqreader-1252317822.image.myqcloud.com/s_12345.jpg"); got != "https://wfqqreader-1252317822.image.myqcloud.com/t6_12345.jpg" {
		t.Errorf("upgradeWeReadCover got %q", got)
	}
	if got := upgradeDoubanCover("http://img2.doubanio.com/view/subject/s/public/s123.jpg"); got != "https://img2.doubanio.com/view/subject/l/public/s123.jpg" {
		t.Errorf("upgradeDoubanCover got %q", got)
	}
	if got := upgradeGoogleCover("http://books.google.com/books/content?id=1&zoom=1&edge=curl"); got != "https://books.google.com/books/content?id=1&zoom=2" {
		t.Errorf("upgradeGoogleCover got %q", got)
	}
}

func TestLiveSearchAndDownloadCover(t *testing.T) {
	if os.Getenv("MOYUE_LIVE_COVER_TEST") != "1" {
		t.Skip("set MOYUE_LIVE_COVER_TEST=1 to run live external cover search test")
	}
	candidates := SearchOnlineCovers(context.Background(), "", "三体", "刘慈欣", "all")
	if len(candidates) == 0 {
		t.Fatal("expected at least 1 online cover candidate, got 0")
	}
	t.Logf("found %d candidates", len(candidates))
	counts := map[string]int{}
	for _, c := range candidates {
		counts[c.Source]++
	}
	t.Logf("candidates by source: %v", counts)

	data, ext, ct, err := DownloadCoverImage(context.Background(), candidates[0].CoverURL)
	if err != nil {
		t.Fatalf("DownloadCoverImage(%q) failed: %v", candidates[0].CoverURL, err)
	}
	t.Logf("downloaded %d bytes (%s, %s) from %s (%s)", len(data), ext, ct, candidates[0].Source, candidates[0].CoverURL)
}
