package services

import (
	"testing"

	"my-books/backend/models"
)

func TestDeduplicateBooksByFormat_PreferEPUB(t *testing.T) {
	books := []models.Book{
		{ID: 1, Title: "三体", FileType: "pdf", FilePath: "/books/三体.pdf", FileSize: 15000},
		{ID: 2, Title: "三体", Authors: `["刘慈欣"]`, ISBN: "9787536692930", FileType: "epub", FilePath: "/books/三体.epub", FileSize: 2000},
		{ID: 3, Title: "三体 [AZW3]", Authors: `["刘慈欣"]`, FileType: "azw3", FilePath: "/books/三体.azw3", FileSize: 3000},
	}

	got := DeduplicateBooksByFormat(books)
	if len(got) != 1 {
		t.Fatalf("expected 1 deduplicated book, got %d", len(got))
	}
	if got[0].ID != 2 || got[0].FileType != "epub" {
		t.Fatalf("expected EPUB (ID=2) to be primary, got ID=%d type=%s", got[0].ID, got[0].FileType)
	}
	if len(got[0].OtherFormats) != 2 {
		t.Fatalf("expected 2 other formats, got %d", len(got[0].OtherFormats))
	}
	if got[0].OtherFormats[0].FileType != "azw3" || got[0].OtherFormats[1].FileType != "pdf" {
		t.Errorf("unexpected other formats order: %+v", got[0].OtherFormats)
	}
}

func TestDeduplicateBooksByFormat_KeepDifferentVersions(t *testing.T) {
	books := []models.Book{
		{ID: 10, Title: "算法导论 第2版", FileType: "pdf", FilePath: "/books/算法导论 第2版.pdf"},
		{ID: 11, Title: "算法导论 第3版", FileType: "epub", FilePath: "/books/算法导论 第3版.epub"},
		{ID: 12, Title: "算法导论 (3rd Edition)", FileType: "pdf", FilePath: "/books/算法导论 3rd.pdf"},
		{ID: 13, Title: "Go语言实战 v1.0", FileType: "pdf", FilePath: "/books/go-v1.pdf"},
		{ID: 14, Title: "Go语言实战 v2.0", FileType: "epub", FilePath: "/books/go-v2.epub"},
	}

	got := DeduplicateBooksByFormat(books)
	if len(got) != 4 {
		t.Fatalf("expected 4 distinct editions (2nd ed, 3rd ed, v1, v2), got %d", len(got))
	}
	// 第3版 EPUB 和 3rd Edition PDF 应该合并，仅展示 EPUB(ID=11)
	found3rd := false
	for _, b := range got {
		if b.ID == 11 {
			found3rd = true
			if len(b.OtherFormats) != 1 || b.OtherFormats[0].ID != 12 {
				t.Errorf("expected 3rd edition to include PDF ID=12 as other format, got %+v", b.OtherFormats)
			}
		}
	}
	if !found3rd {
		t.Fatalf("expected 3rd edition EPUB (ID=11) in results")
	}
}

func TestDeduplicateBooksByFormat_DifferentAuthorsNotMerged(t *testing.T) {
	books := []models.Book{
		{ID: 21, Title: "活着", Authors: `["余华"]`, FileType: "epub"},
		{ID: 22, Title: "活着", Authors: `["张三"]`, FileType: "pdf"},
	}
	got := DeduplicateBooksByFormat(books)
	if len(got) != 2 {
		t.Fatalf("expected 2 books for different authors, got %d", len(got))
	}
}

func TestFindOtherBookFormats(t *testing.T) {
	all := []models.Book{
		{ID: 1, Title: "深入理解计算机系统 第3版", FileType: "epub", FilePath: "/a/csapp3.epub", FileSize: 4096},
		{ID: 2, Title: "深入理解计算机系统 第3版", FileType: "pdf", FilePath: "/a/csapp3.pdf", FileSize: 20480},
		{ID: 3, Title: "深入理解计算机系统 第2版", FileType: "pdf", FilePath: "/a/csapp2.pdf", FileSize: 18000},
	}
	others := FindOtherBookFormats(all[0], all)
	if len(others) != 1 || others[0].ID != 2 || others[0].FileType != "pdf" {
		t.Fatalf("expected only ID=2 (pdf), got %+v", others)
	}
}
