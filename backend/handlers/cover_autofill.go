package handlers

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"my-books/backend/config"
	"my-books/backend/middleware"
	"my-books/backend/models"
	"my-books/backend/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	coverAutofillInterval  = 1500 * time.Millisecond // 限速：每 1.5 秒处理 1 本，避免触发豆瓣/微信读书反爬
	coverAutofillQueueSize = 2048
)

type coverAutofillTask struct {
	bookID uint
	userID uint
}

// AutoFillCoverProgress 记录当前用户的封面自动补全进度
type AutoFillCoverProgress struct {
	Running   bool `json:"running"`
	Queued    int  `json:"queued"`
	Processed int  `json:"processed"`
	Succeeded int  `json:"succeeded"`
	Failed    int  `json:"failed"`
}

var (
	coverAutofillOnce   sync.Once
	coverAutofillCh     chan coverAutofillTask
	coverAutofillMu     sync.Mutex
	coverAutofillInQ    = make(map[uint]bool)
	coverAutofillStatus = make(map[uint]*AutoFillCoverProgress)
)

func initCoverAutofillWorker() {
	coverAutofillOnce.Do(func() {
		coverAutofillCh = make(chan coverAutofillTask, coverAutofillQueueSize)
		go runCoverAutofillWorker()
	})
}

// EnqueueAutoFillCover 将缺失封面的图书加入后台限速补全队列（非阻塞，重复入队自动忽略）
func EnqueueAutoFillCover(bookID, userID uint) bool {
	if bookID == 0 {
		return false
	}
	initCoverAutofillWorker()

	coverAutofillMu.Lock()
	if coverAutofillInQ[bookID] {
		coverAutofillMu.Unlock()
		return false
	}
	coverAutofillInQ[bookID] = true
	st := coverAutofillStatus[userID]
	if st == nil || !st.Running {
		st = &AutoFillCoverProgress{Running: true}
		coverAutofillStatus[userID] = st
	}
	st.Queued++
	coverAutofillMu.Unlock()

	select {
	case coverAutofillCh <- coverAutofillTask{bookID: bookID, userID: userID}:
		return true
	default:
		coverAutofillMu.Lock()
		delete(coverAutofillInQ, bookID)
		if st := coverAutofillStatus[userID]; st != nil && st.Queued > 0 {
			st.Queued--
			if st.Queued == 0 {
				st.Running = false
			}
		}
		coverAutofillMu.Unlock()
		return false
	}
}

func runCoverAutofillWorker() {
	for task := range coverAutofillCh {
		ok := autoFillSingleBookCover(task.bookID)

		coverAutofillMu.Lock()
		delete(coverAutofillInQ, task.bookID)
		if st := coverAutofillStatus[task.userID]; st != nil {
			st.Processed++
			if ok {
				st.Succeeded++
			} else {
				st.Failed++
			}
			if st.Queued > 0 {
				st.Queued--
			}
			if st.Queued == 0 {
				st.Running = false
			}
		}
		coverAutofillMu.Unlock()

		// 限速间隔，避免高频请求外部数据源
		time.Sleep(coverAutofillInterval)
	}
}

func autoFillSingleBookCover(bookID uint) bool {
	var book models.Book
	if err := config.DB.First(&book, bookID).Error; err != nil {
		return false
	}
	// 已有封面则跳过（避免覆盖用户手动上传的封面）
	if strings.TrimSpace(book.CoverPath) != "" {
		return true
	}
	// 纯文本书由本地 SVG 封面处理
	ft := strings.ToLower(strings.TrimSpace(book.FileType))
	if ft == "txt" || ft == "md" {
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	candidates := services.SearchOnlineCovers(ctx, book.ISBN, book.Title, firstBookAuthor(book.Authors), "all")
	if len(candidates) == 0 {
		return false
	}

	// 依次尝试前 3 个候选封面，取首个成功下载且通过魔数校验的图片
	limit := len(candidates)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		data, ext, _, err := services.DownloadCoverImage(ctx, candidates[i].CoverURL)
		if err != nil || len(data) == 0 {
			continue
		}
		coversDir := filepath.Join(config.UploadDir(), "covers")
		if err := os.MkdirAll(coversDir, 0o755); err != nil {
			return false
		}
		savePath := filepath.Join(coversDir, uuid.New().String()+ext)
		if err := os.WriteFile(savePath, data, 0o644); err != nil {
			continue
		}
		// 仅在仍无封面时写入，防止覆盖用户并发上传的封面
		res := config.DB.Model(&models.Book{}).
			Where("id = ? AND (cover_path IS NULL OR cover_path = '')", book.ID).
			Update("cover_path", savePath)
		if res.Error != nil || res.RowsAffected == 0 {
			os.Remove(savePath)
			return res.Error == nil
		}
		log.Printf("[cover-autofill] book #%d (%s) filled from %s", book.ID, book.Title, candidates[i].Source)
		return true
	}
	return false
}

// StartBatchAutoFillCovers 一键将当前用户所有缺失封面的图书加入后台补全队列
// POST /api/covers/autofill
func StartBatchAutoFillCovers(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	var books []models.Book
	config.DB.Model(&models.Book{}).
		Where("user_id = ? AND (cover_path IS NULL OR cover_path = '') AND file_type NOT IN ?", uid, []string{"txt", "md"}).
		Select("id, user_id").
		Find(&books)

	queuedNow := 0
	for _, b := range books {
		if EnqueueAutoFillCover(b.ID, uid) {
			queuedNow++
		}
	}

	coverAutofillMu.Lock()
	var snap AutoFillCoverProgress
	if st := coverAutofillStatus[uid]; st != nil {
		snap = *st
	}
	coverAutofillMu.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"total_missing": len(books),
		"queued_now":    queuedNow,
		"status":        snap,
	})
}

// GetAutoFillCoverStatus 查询当前用户的后台封面补全进度
// GET /api/covers/autofill/status
func GetAutoFillCoverStatus(c *gin.Context) {
	uid := middleware.CurrentUserID(c)
	coverAutofillMu.Lock()
	var snap AutoFillCoverProgress
	if st := coverAutofillStatus[uid]; st != nil {
		snap = *st
	}
	coverAutofillMu.Unlock()

	c.JSON(http.StatusOK, snap)
}
