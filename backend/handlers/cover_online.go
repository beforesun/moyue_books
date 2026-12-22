package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"my-books/backend/config"
	"my-books/backend/middleware"
	"my-books/backend/models"
	"my-books/backend/services"
	"my-books/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// SearchOnlineCovers 从外部数据源（微信读书、豆瓣、Google Books、Open Library）搜索候选封面
// GET /api/books/:id/cover/search?q=...&isbn=...&source=all
func SearchOnlineCovers(c *gin.Context) {
	id := c.Param("id")
	uid := middleware.CurrentUserID(c)
	var book models.Book
	if err := config.DB.Where("user_id = ?", uid).First(&book, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "book not found"})
		return
	}

	query := strings.TrimSpace(c.Query("q"))
	isbn := strings.TrimSpace(c.Query("isbn"))
	source := strings.TrimSpace(c.Query("source"))
	author := strings.TrimSpace(c.Query("author"))

	if query == "" {
		query = services.CleanCoverQuery(book.Title)
	}
	if isbn == "" {
		isbn = book.ISBN
	}
	if author == "" {
		author = firstBookAuthor(book.Authors)
	}

	candidates := services.SearchOnlineCovers(c.Request.Context(), isbn, query, author, source)
	if candidates == nil {
		candidates = []services.CoverCandidate{}
	}

	c.JSON(http.StatusOK, gin.H{
		"query":      query,
		"isbn":       isbn,
		"candidates": candidates,
	})
}

// ProxyOnlineCover 代理预览白名单内的外部封面图（解决豆瓣/微信读书防盗链导致前端 403 问题）
// GET /api/covers/proxy?url=...
func ProxyOnlineCover(c *gin.Context) {
	rawURL := strings.TrimSpace(c.Query("url"))
	if rawURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing url"})
		return
	}

	data, _, contentType, err := services.DownloadCoverImage(c.Request.Context(), rawURL)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}

// FetchOnlineCover 下载选中的外部封面并保存到本地 covers 目录，替换原封面
// POST /api/books/:id/cover/fetch  {"url": "https://..."}
func FetchOnlineCover(c *gin.Context) {
	id := c.Param("id")
	uid := middleware.CurrentUserID(c)
	var book models.Book
	if err := config.DB.Where("user_id = ?", uid).First(&book, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "book not found"})
		return
	}

	var input struct {
		URL string `json:"url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing cover url"})
		return
	}

	data, ext, _, err := services.DownloadCoverImage(c.Request.Context(), input.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	coversDir := filepath.Join(config.UploadDir(), "covers")
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare covers dir"})
		return
	}

	savePath := filepath.Join(coversDir, uuid.New().String()+ext)
	if err := os.WriteFile(savePath, data, 0o644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save cover"})
		return
	}

	// 删除旧封面
	if book.CoverPath != "" {
		os.Remove(utils.ResolvePath(book.CoverPath))
	}

	book.CoverPath = savePath
	if err := config.DB.Save(&book).Error; err != nil {
		os.Remove(savePath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update book cover"})
		return
	}

	c.JSON(http.StatusOK, book)
}

func firstBookAuthor(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err == nil && len(list) > 0 {
		return strings.TrimSpace(list[0])
	}
	return raw
}
