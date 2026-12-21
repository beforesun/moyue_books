package handlers

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"my-books/backend/config"
	"my-books/backend/middleware"
	"my-books/backend/models"

	"github.com/gin-gonic/gin"
)

// SettingKeyBookFontPrefix 每本书的字体覆盖存 Setting 表，key 形如 reader_font:123。
const SettingKeyBookFontPrefix = "reader_font:"

var bookFontFamilyRE = regexp.MustCompile(`^[A-Za-z0-9 ,"'_-]+$`)

func bookFontKey(bookID uint) string {
	return SettingKeyBookFontPrefix + strconv.FormatUint(uint64(bookID), 10)
}

// validBookFontFamily 只放行为前端生成的安全 CSS font-family 值（内置字体栈或自定义字体标识），
// 避免把任意 CSS 写进阅读页的 <style>。
func validBookFontFamily(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	return bookFontFamilyRE.MatchString(value)
}

func currentUserOwnsBook(uid, bookID uint) bool {
	var count int64
	if err := config.DB.Model(&models.Book{}).Where("id = ? AND user_id = ?", bookID, uid).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// GetBookFont 读取单本书的字体覆盖（GET /api/books/:id/font）。
// font_family 为空表示未覆盖，阅读器应使用全局默认字体。
func GetBookFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || !currentUserOwnsBook(uid, uint(id)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "book not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"font_family": readUserSetting(uid, bookFontKey(uint(id)), "")})
}

// SaveBookFont 设置单本书的字体覆盖（PUT /api/books/:id/font）。
// font_family 传空字符串表示清除覆盖，恢复使用全局默认字体。
func SaveBookFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || !currentUserOwnsBook(uid, uint(id)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "book not found"})
		return
	}
	var input struct {
		FontFamily *string `json:"font_family"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.FontFamily == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "font_family 不能为空"})
		return
	}
	value := strings.TrimSpace(*input.FontFamily)
	key := bookFontKey(uint(id))
	if value == "" {
		if err := config.DB.Where("user_id = ? AND key = ?", uid, key).Delete(&models.Setting{}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	} else {
		if !validBookFontFamily(value) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "font_family 取值无效"})
			return
		}
		if err := writeUserSetting(uid, key, value); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"font_family": value})
}

// DeleteBookFont 清除单本书的字体覆盖（DELETE /api/books/:id/font）。
func DeleteBookFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || !currentUserOwnsBook(uid, uint(id)) {
		c.JSON(http.StatusNotFound, gin.H{"error": "book not found"})
		return
	}
	if err := config.DB.Where("user_id = ? AND key = ?", uid, bookFontKey(uint(id))).Delete(&models.Setting{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": "已恢复默认字体"})
}
