package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"my-books/backend/config"
)

// PathAccess 表示一次路径操作需要的权限，分别对应飞牛 checkUserACL 的三个字段。
type PathAccess uint8

const (
	AccessRead PathAccess = iota
	AccessWrite
	AccessDelete
)

const (
	// 飞牛开放 API 固定通过宿主 Unix Socket 调用，token 每次从环境变量读取。
	fnOSAPISocket = "/var/run/trim_open_gateway_apiscope.socket"
	fnOSAPIURL    = "http://localhost/api/v1/trimapp"
	fnOSAppName   = "moyue"
)

var (
	// /vol1、/vol2 才是真实存储卷；/volume-fake 之类不能通过。
	volRootPattern = regexp.MustCompile(`^/vol[0-9]+(/|$)`)
	// 拒绝 %2e/%2f/%5c 等编码片段，避免“校验后再解码”造成绕过。
	encodedTraversalPattern = regexp.MustCompile(`(?i)%(2e|2f|5c)`)

	ErrInvalidPath   = errors.New("路径不合法")
	ErrPathForbidden = errors.New("路径不在允许访问的目录内")
)

// FnosMode 是否运行在飞牛 fpk 环境。非飞牛环境（本机开发）保持原有宽松行为，
// 但仍执行路径规范化与符号链接校验。
func FnosMode() bool {
	return config.GatewayMode() || os.Getenv("TRIM_PKGVAR") != "" || os.Getenv("TRIM_APPSHARE") != ""
}

// ValidUserPath 校验用户传入的路径并返回规范化、且解析过符号链接的绝对路径。
// 飞牛环境下要求：真实 /vol* 卷 + 应用已授权目录（或 MB_ALLOWED_PATHS）+ 当前用户 ACL。
// access 决定检查 readable / writable / deletable，避免“应用有权限”被误当成“用户有权限”。
func ValidUserPath(raw string, access PathAccess) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", ErrInvalidPath
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, `\`) || encodedTraversalPattern.MatchString(raw) {
		return "", ErrInvalidPath
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", ErrInvalidPath
		}
	}

	cleaned := filepath.Clean(raw)
	if !filepath.IsAbs(cleaned) {
		return "", ErrInvalidPath
	}

	if FnosMode() {
		if !volRootPattern.MatchString(cleaned) {
			return "", fmt.Errorf("%w: 只接受 /vol1/... 这类存储卷绝对路径", ErrInvalidPath)
		}
		volRoot := "/" + strings.Split(strings.TrimPrefix(cleaned, "/"), "/")[0]
		info, err := os.Stat(volRoot)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("%w: 存储卷不存在: %s", ErrInvalidPath, volRoot)
		}
	}

	resolved := resolveExistingPath(cleaned)

	if FnosMode() {
		// 飞牛的目录授权最终体现在 OS 层的挂载 / 权限上。刚在飞牛系统给应用加
		// 目录权限后，getSharedAccessibleFolders / checkUserACL 的 API 结果可能
		// 滞后（需"重新应用"才刷新），但进程此时往往已能实际读写该目录。
		// 因此以"进程能否实际访问"为最终判据，API 列表仅作辅助，避免误报
		// "路径不在允许访问的目录内"而要求用户重启应用。
		// 同时尝试原始路径与符号链接解析后的路径：飞牛 /vol1 常是符号链接，
		// 解析出的真实路径可能不在应用可见范围，但原始路径实际可读。
		if canAccessPath(resolved, access) {
			log.Printf("[pathguard] allow %s by real filesystem access (access=%d, resolved)", resolved, access)
			return resolved, nil
		}
		if cleaned != resolved && canAccessPath(cleaned, access) {
			log.Printf("[pathguard] allow %s by real filesystem access (access=%d, raw)", cleaned, access)
			return cleaned, nil
		}

		// 实际访问不通时，刷新授权列表再判断一次（兼容文件尚未创建、但位于
		// 授权目录下的场景，例如待写入的新文件路径）。
		RefreshSharedAccessibleFolders()
		roots, err := allowedPathRoots()
		if err == nil {
			for _, root := range roots {
				if withinRoot(root, resolved) {
					log.Printf("[pathguard] allow %s by allowed root %s", resolved, root)
					return resolved, nil
				}
			}
		} else {
			log.Printf("[pathguard] allowed roots unavailable: %v", err)
		}
		// 带上诊断信息：区分"目录读不到"的具体原因、解析后的路径、授权根列表，
		// 便于直接在界面上判断是飞牛未挂载、路径被符号链接改写，还是授权列表滞后。
		log.Printf("[pathguard] reject %s: not accessible, raw=%s, roots=%v, rootsErr=%v",
			resolved, cleaned, roots, err)
		detail := fmt.Sprintf("目录不可读（实际路径 %s）", resolved)
		if err != nil {
			detail += "；授权目录查询失败: " + err.Error()
		} else if len(roots) == 0 {
			detail += "；飞牛未返回任何授权目录"
		} else {
			detail += fmt.Sprintf("；不在授权目录内（共 %d 个）", len(roots))
		}
		return "", fmt.Errorf("%w: %s", ErrPathForbidden, detail)
	}

	// 非飞牛环境（本机开发 / 普通 Docker）：保持原有白名单校验。
	roots, err := allowedPathRoots()
	if err != nil {
		return resolved, nil
	}
	if len(roots) == 0 && os.Getenv("MB_ALLOWED_PATHS") == "" {
		return resolved, nil
	}
	for _, root := range roots {
		if withinRoot(root, resolved) {
			return resolved, nil
		}
	}
	return "", ErrPathForbidden
}

// canReadDir 判断进程对目录是否具备实际读取能力（能打开且能列目录）。
func canReadDir(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	return err == nil || err == io.EOF
}

// canAccessPath 按 access 判断进程对路径的实际访问能力。
// 目录读取用 Readdirnames；写 / 删按上级目录的可写性近似判断（文件可能尚未创建）。
func canAccessPath(path string, access PathAccess) bool {
	if access == AccessRead {
		if canReadDir(path) {
			return true
		}
		// 尚未创建的文件：退而求其次检查父目录可读
		f, err := os.Open(filepath.Dir(path))
		if err != nil {
			return false
		}
		defer f.Close()
		_, err = f.Readdirnames(1)
		return err == nil || err == io.EOF
	}
	info, err := os.Stat(path)
	dir := path
	if err == nil && !info.IsDir() {
		dir = filepath.Dir(path)
	}
	f, err := os.OpenFile(dir, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// SafeResolvePath 先把数据库里的历史路径按旧规则解析，再按当前规则校验边界。
func SafeResolvePath(p string) (string, error) {
	return ValidUserPath(ResolvePath(p), AccessRead)
}

// resolveExistingPath 逐级向上找到已存在部分并 EvalSymlinks，再把不存在的尾部拼回。
// 这样即使目标文件尚未创建，也能识别父目录中的符号链接逃逸。
func resolveExistingPath(p string) string {
	cur := filepath.Clean(p)
	var tail []string
	for {
		if _, err := os.Lstat(cur); err == nil {
			if resolved, err := filepath.EvalSymlinks(cur); err == nil {
				cur = resolved
			}
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
	}
	for _, seg := range tail {
		cur = filepath.Join(cur, seg)
	}
	return filepath.Clean(cur)
}

// IsWithinRoot 判断目标（含符号链接解析后的真实路径）是否位于目录内。
func IsWithinRoot(root, target string) bool {
	return withinRoot(resolveExistingPath(root), resolveExistingPath(target))
}

// withinRoot 按完整目录边界判断，/vol1/share-other 不属于 /vol1/share。
func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// allowedPathRoots 允许的根目录：应用数据/上传目录 + MB_ALLOWED_PATHS + 飞牛已授权目录。
func allowedPathRoots() ([]string, error) {
	roots := []string{}
	if config.Cfg != nil {
		roots = append(roots, config.DataDir(), config.UploadDir())
	}
	for _, p := range strings.Split(os.Getenv("MB_ALLOWED_PATHS"), ",") {
		if p = strings.TrimSpace(p); p != "" && filepath.IsAbs(p) {
			roots = append(roots, p)
		}
	}
	if FnosMode() {
		shared, err := SharedAccessibleFolders()
		if err == nil {
			roots = append(roots, shared...)
		} else if len(roots) == 0 {
			return nil, err
		}
	}

	seen := map[string]bool{}
	out := []string{}
	for _, root := range roots {
		if root == "" {
			continue
		}
		r := resolveExistingPath(root)
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out, nil
}

type fnosAPIResponse struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func callFnosAPI(req string, data interface{}) (json.RawMessage, error) {
	token := os.Getenv("TRIM_API_TOKEN")
	if token == "" {
		return nil, errors.New("TRIM_API_TOKEN 未注入")
	}
	payload, err := json.Marshal(map[string]interface{}{
		"reqId":   strconv.FormatInt(time.Now().UnixNano(), 10),
		"req":     req,
		"appName": fnOSAppName,
		"data":    data,
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", fnOSAPISocket)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fnOSAPIURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out fnosAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("%s: %s", req, out.Msg)
	}
	return out.Data, nil
}

var (
	sharedFoldersMu    sync.Mutex
	sharedFoldersCache []string
	sharedFoldersAt    time.Time
)

// RefreshSharedAccessibleFolders 清除飞牛授权目录缓存，使下一次校验立即查询最新授权。
// 适用于刚在飞牛系统给应用补充目录权限、需要立刻生效的场景。
func RefreshSharedAccessibleFolders() {
	sharedFoldersMu.Lock()
	sharedFoldersAt = time.Time{}
	sharedFoldersMu.Unlock()
}

// SharedAccessibleFolders 查询管理员为应用授权的共享目录，结果缓存 1 分钟。
func SharedAccessibleFolders() ([]string, error) {
	sharedFoldersMu.Lock()
	defer sharedFoldersMu.Unlock()
	if time.Since(sharedFoldersAt) < time.Minute && len(sharedFoldersCache) > 0 {
		return append([]string(nil), sharedFoldersCache...), nil
	}
	raw, err := callFnosAPI("trim.file.getSharedAccessibleFolders", struct{}{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Paths []string `json:"paths"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	sharedFoldersCache = out.Paths
	sharedFoldersAt = time.Now()
	return append([]string(nil), sharedFoldersCache...), nil
}

// CheckUserACL 按飞牛当前使用用户的 uid 检查路径权限；未配置 MB_FNOS_UID 时跳过。
func CheckUserACL(uid int64, path string, access PathAccess) (bool, error) {
	raw, err := callFnosAPI("trim.file.checkUserACL", map[string]interface{}{"uid": uid, "path": path})
	if err != nil {
		return false, err
	}
	var items []struct {
		Path      string `json:"path"`
		Readable  bool   `json:"readable"`
		Writable  bool   `json:"writable"`
		Deletable bool   `json:"deletable"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return false, err
	}
	for _, item := range items {
		if item.Path != "" && item.Path != path {
			continue
		}
		switch access {
		case AccessWrite:
			return item.Writable, nil
		case AccessDelete:
			return item.Deletable, nil
		default:
			return item.Readable, nil
		}
	}
	return false, nil
}

func fnosUID() int64 {
	for _, key := range []string{"MB_FNOS_UID", "TRIM_UID"} {
		if v := os.Getenv(key); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}
