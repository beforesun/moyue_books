package handlers

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"my-books/backend/config"
	"my-books/backend/middleware"
	"my-books/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	maxFontFileSize = 20 << 20 // 单个字体文件 20MB
	maxUserFonts    = 20       // 每人最多 20 个字体
)

var userFontTypes = map[string]string{
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".woff":  "font/woff",
	".woff2": "font/woff2",
}

// ListUserFonts 返回当前用户上传的字体元信息（GET /api/fonts）
func ListUserFonts(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	var fonts []models.UserFont
	if err := config.DB.Where("user_id = ?", uid).Order("id DESC").Find(&fonts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, fonts)
}

// UploadUserFont 上传用户字体（POST /api/fonts）
func UploadUserFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxFontFileSize+(1<<20))

	var count int64
	if err := config.DB.Model(&models.UserFont{}).Where("user_id = ?", uid).Count(&count).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if count >= maxUserFonts {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("最多上传 %d 个字体，请先删除不再使用的字体", maxUserFonts)})
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "字体文件不能超过 20MB"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要上传的字体文件"})
		}
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if _, ok := userFontTypes[ext]; !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 TTF / OTF / WOFF / WOFF2 字体文件"})
		return
	}
	if header.Size > maxFontFileSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "字体文件不能超过 20MB"})
		return
	}

	// 校验字体文件头，避免把任意文件改后缀当字体上传
	magic := make([]byte, 4)
	if _, err := io.ReadFull(file, magic); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "字体文件损坏"})
		return
	}
	if !validFontMagic(ext, magic) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "字体文件格式不正确"})
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	name := strings.TrimSpace(c.PostForm("name"))
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename))
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 64 {
		runes = runes[:64]
	}
	name = string(runes)
	if len(name) == 0 {
		name = "自定义字体"
	}

	dir := filepath.Join(config.UploadDir(), "fonts", strconv.FormatUint(uint64(uid), 10))
	if err := os.MkdirAll(dir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	storedName := uuid.New().String() + ext
	path := filepath.Join(dir, storedName)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	written, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || written > maxFontFileSize {
		_ = os.Remove(path)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存字体文件失败"})
		return
	}

	font := models.UserFont{UserID: uid, Name: string(name), FileName: storedName, Size: written}
	if err := config.DB.Create(&font).Error; err != nil {
		_ = os.Remove(path)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, font)
}

// DeleteUserFont 删除当前用户的字体（DELETE /api/fonts/:id）
func DeleteUserFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "字体 ID 无效"})
		return
	}
	var font models.UserFont
	if err := config.DB.Where("user_id = ?", uid).First(&font, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "字体不存在"})
		return
	}
	if err := config.DB.Delete(&font).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 同步清掉按书籍保存到该字体的覆盖，避免打开这些书时落到失效字体
	family := `"MoyueUserFont_` + strconv.FormatUint(id, 10) + `", serif`
	config.DB.Where("user_id = ? AND key LIKE ? AND value = ?", uid, SettingKeyBookFontPrefix+"%", family).
		Delete(&models.Setting{})
	dir := filepath.Join(config.UploadDir(), "fonts", strconv.FormatUint(uint64(uid), 10))
	if font.FileName != "" && font.FileName == filepath.Base(font.FileName) {
		_ = os.Remove(filepath.Join(dir, font.FileName))
	}
	c.JSON(http.StatusOK, gin.H{"data": "已删除"})
}

// ServeUserFont 流式返回字体文件（GET /api/fonts/:id/file）
// CSS @font-face 无法携带 Authorization 头，鉴权走 middleware.AuthRequired 的 ?token= 分支。
func ServeUserFont(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "字体 ID 无效"})
		return
	}
	var font models.UserFont
	if err := config.DB.Where("user_id = ?", uid).First(&font, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "字体不存在"})
		return
	}
	if font.FileName == "" || font.FileName != filepath.Base(font.FileName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "非法字体文件名"})
		return
	}
	contentType, ok := userFontTypes[strings.ToLower(filepath.Ext(font.FileName))]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的字体格式"})
		return
	}
	dir := filepath.Join(config.UploadDir(), "fonts", strconv.FormatUint(uint64(uid), 10))
	f, err := os.Open(filepath.Join(dir, font.FileName))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "字体文件不存在"})
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "字体文件不存在"})
		return
	}
	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "private, max-age=86400")
	http.ServeContent(c.Writer, c.Request, font.FileName, fi.ModTime(), f)
}

func validFontMagic(ext string, magic []byte) bool {
	switch ext {
	case ".ttf":
		return bytes.Equal(magic, []byte{0x00, 0x01, 0x00, 0x00}) || bytes.Equal(magic, []byte("true")) || bytes.Equal(magic, []byte("ttcf"))
	case ".otf":
		return bytes.Equal(magic, []byte("OTTO")) || bytes.Equal(magic, []byte("ttcf"))
	case ".woff":
		return bytes.Equal(magic, []byte("wOFF"))
	case ".woff2":
		return bytes.Equal(magic, []byte("wOF2"))
	}
	return false
}
