package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	coverSearchTimeout   = 10 * time.Second
	coverDownloadTimeout = 15 * time.Second
	maxCoverDownloadSize = 5 << 20 // 5 MiB
	minCoverDownloadSize = 512     // 过滤 1x1 占位图或异常短响应
	defaultCoverUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

// CoverCandidate 表示从外部数据源搜索到的单个候选封面
type CoverCandidate struct {
	Source   string `json:"source"` // weread | douban | google | openlibrary
	Title    string `json:"title"`
	Author   string `json:"author"`
	ISBN     string `json:"isbn,omitempty"`
	CoverURL string `json:"cover_url"`
}

var (
	reCoverBracketTag = regexp.MustCompile(`[\[【][^\]】]+[\]】]`)
	reCoverParenNoise = regexp.MustCompile(`[\(（][^\)）]*(?:\d{4}|精校|校对|全本|完结|修订|插图|扫描|文字|清晰|PDF|EPUB|AZW3|MOBI)[^\)）]*[\)）]`)
	reISBNNonDigit    = regexp.MustCompile(`[^0-9Xx]`)
	reWeReadThumb     = regexp.MustCompile(`/s_([^/]+)$`)
	reGoogleZoom      = regexp.MustCompile(`([?&])zoom=\d+`)
)

// CleanCoverQuery 清理书名中常见的文件名干扰标签（如 [EPUB]、(2023)、（精校版）等）
func CleanCoverQuery(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = reCoverBracketTag.ReplaceAllString(s, " ")
	s = reCoverParenNoise.ReplaceAllString(s, " ")
	s = strings.Trim(s, "《》\"' ")
	return strings.Join(strings.Fields(s), " ")
}

// NormalizeISBN 规范化 ISBN（仅保留数字与 X）
func NormalizeISBN(raw string) string {
	s := strings.ToUpper(reISBNNonDigit.ReplaceAllString(strings.TrimSpace(raw), ""))
	if len(s) == 10 || len(s) == 13 {
		return s
	}
	return ""
}

// ValidateCoverURL 校验外部封面 URL 是否在允许域名白名单内，防止 SSRF 攻击
func ValidateCoverURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid cover url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("unsupported url scheme")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil, errors.New("empty host")
	}
	// 禁止直接访问 IP（避免内网探测）
	if ip := net.ParseIP(host); ip != nil {
		return nil, errors.New("ip host is not allowed")
	}
	if !isAllowedCoverHost(host) {
		return nil, fmt.Errorf("cover host %q is not in allowlist", host)
	}
	return u, nil
}

func isAllowedCoverHost(host string) bool {
	exact := []string{
		"covers.openlibrary.org",
		"archive.org",
		"books.google.com",
		"books.googleusercontent.com",
	}
	for _, h := range exact {
		if host == h {
			return true
		}
	}
	suffixes := []string{
		".openlibrary.org",
		".archive.org",
		".googleusercontent.com",
		".doubanio.com",
		".myqcloud.com",
		".qpic.cn",
		".weread.qq.com",
	}
	for _, suf := range suffixes {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	return false
}

func newCoverHTTPClient(timeout time.Duration, checkCoverRedirect bool) *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	if checkCoverRedirect {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if _, err := ValidateCoverURL(req.URL.String()); err != nil {
				return err
			}
			applyCoverHeaders(req)
			return nil
		}
	}
	return client
}

func applyCoverHeaders(req *http.Request) {
	req.Header.Set("User-Agent", defaultCoverUA)
	host := strings.ToLower(req.URL.Hostname())
	switch {
	case strings.HasSuffix(host, ".doubanio.com") || strings.HasSuffix(host, ".douban.com"):
		req.Header.Set("Referer", "https://book.douban.com/")
	case strings.HasSuffix(host, ".myqcloud.com") || strings.HasSuffix(host, ".qpic.cn") || strings.HasSuffix(host, ".weread.qq.com"):
		req.Header.Set("Referer", "https://weread.qq.com/")
	}
}

// SearchOnlineCovers 并发从指定或全部外部数据源搜索候选封面。
// source 支持："" / "all" / "weread" / "douban" / "google" / "openlibrary"
func SearchOnlineCovers(ctx context.Context, isbn, query, author, source string) []CoverCandidate {
	cleanQuery := CleanCoverQuery(query)
	cleanAuthor := strings.TrimSpace(author)
	normISBN := NormalizeISBN(isbn)
	if cleanQuery == "" && normISBN == "" {
		return nil
	}

	source = strings.ToLower(strings.TrimSpace(source))
	sources := []string{"weread", "douban", "google", "openlibrary"}
	if source != "" && source != "all" {
		sources = []string{source}
	}

	searchCtx, cancel := context.WithTimeout(ctx, coverSearchTimeout)
	defer cancel()

	type srcResult struct {
		idx   int
		items []CoverCandidate
	}
	results := make([]srcResult, len(sources))
	var wg sync.WaitGroup

	for i, src := range sources {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			var items []CoverCandidate
			switch name {
			case "weread":
				items = searchWeReadCovers(searchCtx, normISBN, cleanQuery)
			case "douban":
				items = searchDoubanCovers(searchCtx, normISBN, cleanQuery)
			case "google":
				items = searchGoogleBooksCovers(searchCtx, normISBN, cleanQuery, cleanAuthor)
			case "openlibrary":
				items = searchOpenLibraryCovers(searchCtx, normISBN, cleanQuery, cleanAuthor)
			}
			results[idx] = srcResult{idx: idx, items: items}
		}(i, src)
	}
	wg.Wait()

	seen := make(map[string]bool)
	var merged []CoverCandidate
	for _, r := range results {
		for _, c := range r.items {
			if c.CoverURL == "" || seen[c.CoverURL] {
				continue
			}
			if _, err := ValidateCoverURL(c.CoverURL); err != nil {
				continue
			}
			seen[c.CoverURL] = true
			merged = append(merged, c)
		}
	}
	return merged
}

// DownloadCoverImage 下载并校验外部封面图片，返回图片字节、推荐扩展名（.jpg/.png/.webp）与 Content-Type
func DownloadCoverImage(ctx context.Context, rawURL string) ([]byte, string, string, error) {
	parsed, err := ValidateCoverURL(rawURL)
	if err != nil {
		return nil, "", "", err
	}

	dlCtx, cancel := context.WithTimeout(ctx, coverDownloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", "", err
	}
	applyCoverHeaders(req)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")

	client := newCoverHTTPClient(coverDownloadTimeout, true)
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", "", fmt.Errorf("download cover failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", "", fmt.Errorf("cover server returned status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverDownloadSize+1))
	if err != nil {
		return nil, "", "", fmt.Errorf("read cover body failed: %w", err)
	}
	if len(data) > maxCoverDownloadSize {
		return nil, "", "", errors.New("cover image exceeds 5MB limit")
	}
	if len(data) < minCoverDownloadSize {
		return nil, "", "", errors.New("cover image is too small or empty")
	}

	ext, contentType, ok := detectImageFormat(data)
	if !ok {
		return nil, "", "", errors.New("downloaded resource is not a valid jpg/png/webp image")
	}
	return data, ext, contentType, nil
}

// detectImageFormat 通过文件头魔数检测图片格式，防止把错误 HTML 页面误存为图片
func detectImageFormat(data []byte) (ext string, contentType string, ok bool) {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg", "image/jpeg", true
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		return ".png", "image/png", true
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp", "image/webp", true
	}
	return "", "", false
}

// ---------------------------------------------------------------------------
// 1. 微信读书（WeRead）
// ---------------------------------------------------------------------------

func searchWeReadCovers(ctx context.Context, isbn, query string) []CoverCandidate {
	kw := query
	if kw == "" {
		kw = isbn
	}
	if kw == "" {
		return nil
	}
	endpoint := "https://weread.qq.com/web/search/global?keyword=" + url.QueryEscape(kw) + "&maxIdx=0&fragmentSize=120&count=6"
	body, err := fetchJSONBody(ctx, endpoint)
	if err != nil {
		return nil
	}
	var payload struct {
		Books []struct {
			BookInfo struct {
				Title  string `json:"title"`
				Author string `json:"author"`
				Cover  string `json:"cover"`
			} `json:"bookInfo"`
		} `json:"books"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	var out []CoverCandidate
	for _, b := range payload.Books {
		cover := upgradeWeReadCover(b.BookInfo.Cover)
		if cover == "" {
			continue
		}
		out = append(out, CoverCandidate{
			Source:   "weread",
			Title:    strings.TrimSpace(b.BookInfo.Title),
			Author:   strings.TrimSpace(b.BookInfo.Author),
			CoverURL: cover,
		})
	}
	return out
}

func upgradeWeReadCover(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") {
		s = "https://" + strings.TrimPrefix(s, "http://")
	}
	return reWeReadThumb.ReplaceAllString(s, "/t6_$1")
}

// ---------------------------------------------------------------------------
// 2. 豆瓣图书（Douban）
// ---------------------------------------------------------------------------

func searchDoubanCovers(ctx context.Context, isbn, query string) []CoverCandidate {
	kw := isbn
	if kw == "" {
		kw = query
	}
	if kw == "" {
		return nil
	}
	endpoint := "https://book.douban.com/j/subject_suggest?q=" + url.QueryEscape(kw)
	body, err := fetchJSONBody(ctx, endpoint)
	if err != nil {
		return nil
	}
	var items []struct {
		Title      string `json:"title"`
		AuthorName string `json:"author_name"`
		Pic        string `json:"pic"`
		Type       string `json:"type"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil
	}
	var out []CoverCandidate
	for _, it := range items {
		if it.Type != "" && it.Type != "b" {
			continue
		}
		cover := upgradeDoubanCover(it.Pic)
		if cover == "" {
			continue
		}
		out = append(out, CoverCandidate{
			Source:   "douban",
			Title:    strings.TrimSpace(it.Title),
			Author:   strings.TrimSpace(it.AuthorName),
			CoverURL: cover,
		})
	}
	return out
}

func upgradeDoubanCover(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") {
		s = "https://" + strings.TrimPrefix(s, "http://")
	}
	s = strings.Replace(s, "/view/subject/s/", "/view/subject/l/", 1)
	s = strings.Replace(s, "/spic/", "/lpic/", 1)
	return s
}

// ---------------------------------------------------------------------------
// 3. Google Books API
// ---------------------------------------------------------------------------

func searchGoogleBooksCovers(ctx context.Context, isbn, query, author string) []CoverCandidate {
	var q string
	if isbn != "" {
		q = "isbn:" + isbn
	} else {
		q = "intitle:" + query
		if author != "" {
			q += "+inauthor:" + author
		}
	}
	endpoint := "https://www.googleapis.com/books/v1/volumes?q=" + url.QueryEscape(q) + "&maxResults=6&printType=books"
	if apiKey := strings.TrimSpace(os.Getenv("GOOGLE_BOOKS_API_KEY")); apiKey != "" {
		endpoint += "&key=" + url.QueryEscape(apiKey)
	}
	body, err := fetchJSONBody(ctx, endpoint)
	if err != nil {
		return nil
	}
	var payload struct {
		Items []struct {
			VolumeInfo struct {
				Title               string   `json:"title"`
				Authors             []string `json:"authors"`
				IndustryIdentifiers []struct {
					Type       string `json:"type"`
					Identifier string `json:"identifier"`
				} `json:"industryIdentifiers"`
				ImageLinks struct {
					ExtraLarge     string `json:"extraLarge"`
					Large          string `json:"large"`
					Medium         string `json:"medium"`
					Thumbnail      string `json:"thumbnail"`
					SmallThumbnail string `json:"smallThumbnail"`
				} `json:"imageLinks"`
			} `json:"volumeInfo"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	var out []CoverCandidate
	for _, it := range payload.Items {
		vi := it.VolumeInfo
		rawCover := firstNonEmpty(
			vi.ImageLinks.ExtraLarge,
			vi.ImageLinks.Large,
			vi.ImageLinks.Medium,
			vi.ImageLinks.Thumbnail,
			vi.ImageLinks.SmallThumbnail,
		)
		cover := upgradeGoogleCover(rawCover)
		if cover == "" {
			continue
		}
		var itemISBN string
		for _, id := range vi.IndustryIdentifiers {
			if id.Type == "ISBN_13" || id.Type == "ISBN_10" {
				itemISBN = id.Identifier
				if id.Type == "ISBN_13" {
					break
				}
			}
		}
		out = append(out, CoverCandidate{
			Source:   "google",
			Title:    strings.TrimSpace(vi.Title),
			Author:   strings.Join(vi.Authors, ", "),
			ISBN:     itemISBN,
			CoverURL: cover,
		})
	}
	return out
}

func upgradeGoogleCover(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") {
		s = "https://" + strings.TrimPrefix(s, "http://")
	}
	s = strings.ReplaceAll(s, "&edge=curl", "")
	s = reGoogleZoom.ReplaceAllString(s, "${1}zoom=2")
	return s
}

// ---------------------------------------------------------------------------
// 4. Open Library
// ---------------------------------------------------------------------------

func searchOpenLibraryCovers(ctx context.Context, isbn, query, author string) []CoverCandidate {
	var out []CoverCandidate

	// 有 ISBN 时直接探测高清封面直链（?default=false 会在无图时返回 404）
	if isbn != "" {
		directURL := fmt.Sprintf("https://covers.openlibrary.org/b/isbn/%s-L.jpg?default=false", url.PathEscape(isbn))
		if probeImageExists(ctx, directURL) {
			out = append(out, CoverCandidate{
				Source:   "openlibrary",
				Title:    query,
				Author:   author,
				ISBN:     isbn,
				CoverURL: directURL,
			})
		}
	}

	if query == "" {
		return out
	}
	params := url.Values{}
	params.Set("title", query)
	if author != "" {
		params.Set("author", author)
	}
	params.Set("limit", "6")
	params.Set("fields", "title,author_name,cover_i,isbn")

	endpoint := "https://openlibrary.org/search.json?" + params.Encode()
	body, err := fetchJSONBody(ctx, endpoint)
	if err != nil {
		return out
	}
	var payload struct {
		Docs []struct {
			Title      string   `json:"title"`
			AuthorName []string `json:"author_name"`
			CoverI     int      `json:"cover_i"`
			ISBN       []string `json:"isbn"`
		} `json:"docs"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return out
	}
	for _, doc := range payload.Docs {
		if doc.CoverI <= 0 {
			continue
		}
		var docISBN string
		if len(doc.ISBN) > 0 {
			docISBN = doc.ISBN[0]
		}
		out = append(out, CoverCandidate{
			Source:   "openlibrary",
			Title:    strings.TrimSpace(doc.Title),
			Author:   strings.Join(doc.AuthorName, ", "),
			ISBN:     docISBN,
			CoverURL: fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", doc.CoverI),
		})
	}
	return out
}

func fetchJSONBody(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	applyCoverHeaders(req)
	req.Header.Set("Accept", "application/json, text/plain, */*")

	client := newCoverHTTPClient(coverSearchTimeout, false)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func probeImageExists(ctx context.Context, targetURL string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL, nil)
	if err != nil {
		return false
	}
	applyCoverHeaders(req)
	client := newCoverHTTPClient(5*time.Second, true)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
