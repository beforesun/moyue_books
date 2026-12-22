package services

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"my-books/backend/models"
)

// BookFormatVariant 表示同一本书、同一版本的某一具体格式文件
type BookFormatVariant struct {
	ID       uint   `json:"id"`
	FileType string `json:"file_type"`
	FileSize int64  `json:"file_size"`
	FileName string `json:"file_name"`
}

// BookWithFormats 在 Book 基础上附带同书同版本的其他格式列表
type BookWithFormats struct {
	models.Book
	OtherFormats []BookFormatVariant `json:"other_formats,omitempty"`
}

var (
	reFormatBracket = regexp.MustCompile(`(?i)[\[【\(（]\s*(?:epub|kepub|pdf|azw3|azw|mobi|txt|md)\s*[\]】\)）]`)
	reChineseEd     = regexp.MustCompile(`第\s*([0-9一二三四五六七八九十两]+)\s*版`)
	reEnglishEd1    = regexp.MustCompile(`(?i)\b(\d+)(?:st|nd|rd|th)?\s*(?:edition|ed\.?)\b`)
	reEnglishEd2    = regexp.MustCompile(`(?i)\b(?:edition|ed\.?)\s*(\d+)\b`)
	reVersionNum    = regexp.MustCompile(`(?i)\b(?:v|ver\.?|version)\s*(\d+(?:\.\d+)*)\b`)
	reSpecialEd     = regexp.MustCompile(`(修订版|增订版|典藏版|精装版|影印版|插图版|纪念版)`)
)

// FormatPriority 返回格式展示优先级（数值越小优先级越高：EPUB 最优先）
func FormatPriority(fileType string) int {
	switch strings.ToLower(strings.TrimSpace(fileType)) {
	case "epub":
		return 1
	case "kepub":
		return 2
	case "azw3", "azw":
		return 3
	case "mobi":
		return 4
	case "pdf":
		return 5
	case "md":
		return 6
	case "txt":
		return 7
	default:
		return 99
	}
}

type bookSignature struct {
	baseTitle string
	edition   string
	isbn      string
	authors   map[string]bool
}

func buildBookSignature(b models.Book) bookSignature {
	rawTitle := strings.TrimSpace(b.Title)
	if rawTitle == "" && b.FilePath != "" {
		base := filepath.Base(b.FilePath)
		rawTitle = strings.TrimSuffix(base, filepath.Ext(base))
	}
	baseTitle, edition := normalizeTitleAndEdition(rawTitle)
	return bookSignature{
		baseTitle: baseTitle,
		edition:   edition,
		isbn:      NormalizeISBN(b.ISBN),
		authors:   parseNormalizedAuthors(b.Authors),
	}
}

// normalizeTitleAndEdition 提取标准化书名与版本号/版次标识（不同版本号不会合并）
func normalizeTitleAndEdition(raw string) (baseTitle string, edition string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	// 先移除仅标明文件格式的括号标签，如 [EPUB]、(PDF)
	s = reFormatBracket.ReplaceAllString(s, " ")

	var edTokens []string
	if m := reChineseEd.FindStringSubmatch(s); len(m) > 1 {
		edTokens = append(edTokens, "ed:"+chineseNumToDigits(m[1]))
		s = reChineseEd.ReplaceAllString(s, " ")
	} else if m := reEnglishEd1.FindStringSubmatch(s); len(m) > 1 {
		edTokens = append(edTokens, "ed:"+m[1])
		s = reEnglishEd1.ReplaceAllString(s, " ")
	} else if m := reEnglishEd2.FindStringSubmatch(s); len(m) > 1 {
		edTokens = append(edTokens, "ed:"+m[1])
		s = reEnglishEd2.ReplaceAllString(s, " ")
	}

	if m := reVersionNum.FindStringSubmatch(s); len(m) > 1 {
		edTokens = append(edTokens, "v:"+strings.TrimRight(strings.TrimRight(m[1], "0"), "."))
		s = reVersionNum.ReplaceAllString(s, " ")
	}

	if m := reSpecialEd.FindStringSubmatch(s); len(m) > 1 {
		edTokens = append(edTokens, m[1])
		s = reSpecialEd.ReplaceAllString(s, " ")
	}

	// 清理剩余空括号与标点空白
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String(), strings.Join(edTokens, "|")
}

func chineseNumToDigits(s string) string {
	switch s {
	case "一":
		return "1"
	case "二", "两":
		return "2"
	case "三":
		return "3"
	case "四":
		return "4"
	case "五":
		return "5"
	case "六":
		return "6"
	case "七":
		return "7"
	case "八":
		return "8"
	case "九":
		return "9"
	case "十":
		return "10"
	default:
		return s
	}
}

func parseNormalizedAuthors(raw string) map[string]bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		list = strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == '，' || r == ';' || r == '；' || r == '/'
		})
	}
	out := make(map[string]bool)
	for _, a := range list {
		var b strings.Builder
		for _, r := range strings.ToLower(strings.TrimSpace(a)) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
		if norm := b.String(); norm != "" && norm != "未知作者" && norm != "unknown" {
			out[norm] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// isSameBookEdition 判断两本书是否为「同一本书、同一个版本号」
func isSameBookEdition(a, b bookSignature) bool {
	if a.baseTitle == "" || b.baseTitle == "" {
		return false
	}
	if a.baseTitle != b.baseTitle || a.edition != b.edition {
		return false
	}
	// 双方都有 ISBN 且不一致 → 视为不同版本
	if a.isbn != "" && b.isbn != "" && a.isbn != b.isbn {
		return false
	}
	// 双方都有作者且完全无交集 → 视为同名不同书
	if len(a.authors) > 0 && len(b.authors) > 0 {
		overlap := false
		for k := range a.authors {
			if b.authors[k] {
				overlap = true
				break
			}
		}
		if !overlap {
			return false
		}
	}
	return true
}

func pickHigherPriorityBook(a, b models.Book) bool {
	pa, pb := FormatPriority(a.FileType), FormatPriority(b.FileType)
	if pa != pb {
		return pa < pb
	}
	// 同格式时，优先保留有封面的、进度更高的、ID 更小的（保证稳定）
	if (a.CoverPath != "") != (b.CoverPath != "") {
		return a.CoverPath != ""
	}
	if a.Progress != b.Progress {
		return a.Progress > b.Progress
	}
	return a.ID < b.ID
}

func toFormatVariant(b models.Book) BookFormatVariant {
	name := ""
	if b.FilePath != "" {
		name = filepath.Base(b.FilePath)
	}
	return BookFormatVariant{
		ID:       b.ID,
		FileType: strings.ToLower(strings.TrimSpace(b.FileType)),
		FileSize: b.FileSize,
		FileName: name,
	}
}

// DeduplicateBooksByFormat 对图书列表按「同书同版本」去重：
// 每组只展示优先级最高的一本（EPUB 优先，隐藏同版本的 PDF / AZW3 等），
// 并将同组其他格式放入 OtherFormats 字段中，同时保持原始列表顺序。
func DeduplicateBooksByFormat(books []models.Book) []BookWithFormats {
	if len(books) == 0 {
		return []BookWithFormats{}
	}

	type group struct {
		firstIdx int
		sig      bookSignature
		members  []models.Book
	}

	buckets := make(map[string][]*group)
	var groups []*group

	for i, b := range books {
		sig := buildBookSignature(b)
		key := sig.baseTitle + "|" + sig.edition
		var matched *group
		if sig.baseTitle != "" {
			for _, g := range buckets[key] {
				if isSameBookEdition(g.sig, sig) {
					matched = g
					break
				}
			}
		}
		if matched != nil {
			matched.members = append(matched.members, b)
			// 合并更完整的 ISBN/作者元数据供后续成员比对
			if matched.sig.isbn == "" && sig.isbn != "" {
				matched.sig.isbn = sig.isbn
			}
			if len(matched.sig.authors) == 0 && len(sig.authors) > 0 {
				matched.sig.authors = sig.authors
			}
		} else {
			g := &group{
				firstIdx: i,
				sig:      sig,
				members:  []models.Book{b},
			}
			groups = append(groups, g)
			if sig.baseTitle != "" {
				buckets[key] = append(buckets[key], g)
			}
		}
	}

	result := make([]BookWithFormats, 0, len(groups))
	for _, g := range groups {
		best := g.members[0]
		for _, m := range g.members[1:] {
			if pickHigherPriorityBook(m, best) {
				best = m
			}
		}
		var others []BookFormatVariant
		for _, m := range g.members {
			if m.ID == best.ID {
				continue
			}
			others = append(others, toFormatVariant(m))
		}
		sort.Slice(others, func(i, j int) bool {
			pi, pj := FormatPriority(others[i].FileType), FormatPriority(others[j].FileType)
			if pi != pj {
				return pi < pj
			}
			return others[i].ID < others[j].ID
		})
		result = append(result, BookWithFormats{
			Book:         best,
			OtherFormats: others,
		})
	}
	return result
}

// FindOtherBookFormats 在给定图书集合中查找与 target 属于「同书同版本」的其他格式文件
func FindOtherBookFormats(target models.Book, allBooks []models.Book) []BookFormatVariant {
	targetSig := buildBookSignature(target)
	if targetSig.baseTitle == "" {
		return nil
	}
	var others []BookFormatVariant
	for _, b := range allBooks {
		if b.ID == target.ID {
			continue
		}
		if isSameBookEdition(targetSig, buildBookSignature(b)) {
			others = append(others, toFormatVariant(b))
		}
	}
	sort.Slice(others, func(i, j int) bool {
		pi, pj := FormatPriority(others[i].FileType), FormatPriority(others[j].FileType)
		if pi != pj {
			return pi < pj
		}
		return others[i].ID < others[j].ID
	})
	return others
}
