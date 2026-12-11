package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultCacheTTL 已封存完整周期报告缓存有效期（7 天）
	DefaultCacheTTL = 7 * 24 * time.Hour
	// DefaultPartialCacheTTL 进行中周期（本周/本月/今年至今）缓存有效期（12 小时）
	DefaultPartialCacheTTL = 12 * time.Hour
	// DefaultMaxCacheEntries /tmp 下最多保留的报告缓存条目数
	DefaultMaxCacheEntries = 50
)

// DefaultCacheDir 返回默认临时缓存目录（Linux/macOS 为 /tmp/teslamate-bot-reports，Windows 为系统 Temp 目录）
func DefaultCacheDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.TempDir(), "teslamate-bot-reports")
	}
	return "/tmp/teslamate-bot-reports"
}

// CacheKey 生成按车辆、周期类型、周期标识及是否进行中隔离的安全目录键名
// 进行中周期（_partial）与已封存完整周期（_final）严格分离，防止周一的半成品周报污染下周一的完整上周周报
func CacheKey(carID int, win PeriodWindow) string {
	safeKey := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_").Replace(win.Key)
	state := "final"
	if win.IsPartial {
		state = "partial"
	}
	return fmt.Sprintf("car_%d_%s_%s_%s", carID, win.Type, safeKey, state)
}

// partialCounterpartKey 若当前写入的是 _final 键，返回对应的 _partial 键以便顺手清理旧半成品
func partialCounterpartKey(key string) string {
	if strings.HasSuffix(key, "_final") {
		return strings.TrimSuffix(key, "_final") + "_partial"
	}
	return ""
}

// CachedPage 缓存中的单张图片数据（含可选 Telegram FileID 以便二次零上传秒发）
type CachedPage struct {
	Filename string
	Caption  string
	Width    int
	Height   int
	FileID   string
	PNG      []byte
}

// CachedReport 缓存命中的完整报告（含图片与文案）
type CachedReport struct {
	Key       string
	Caption   string
	CreatedAt time.Time
	ExpiresAt time.Time
	IsPartial bool
	Pages     []CachedPage
}

type cacheMeta struct {
	Key       string          `json:"key"`
	Caption   string          `json:"caption"`
	CreatedAt time.Time       `json:"created_at"`
	ExpiresAt time.Time       `json:"expires_at"`
	IsPartial bool            `json:"is_partial"`
	Pages     []cachePageMeta `json:"pages"`
}

type cachePageMeta struct {
	File     string `json:"file"`
	Filename string `json:"filename"`
	Caption  string `json:"caption"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileID   string `json:"file_id,omitempty"`
}

// ReportCache 基于临时目录（默认 /tmp）的文件缓存，支持区分完整/进行中周期 TTL、FileID 复用、启动清空与容量上限
type ReportCache struct {
	dir        string
	ttl        time.Duration
	partialTTL time.Duration
	maxEntries int
	now        func() time.Time
	mu         sync.RWMutex
}

// NewReportCache 初始化报告临时文件缓存；resetOnStart=true 时在启动阶段清空旧缓存（保证重启后重新生成）
func NewReportCache(dir string, ttl time.Duration, resetOnStart bool) (*ReportCache, error) {
	return NewReportCacheWithOptions(dir, ttl, DefaultPartialCacheTTL, DefaultMaxCacheEntries, resetOnStart)
}

// NewReportCacheWithOptions 使用自定义完整周期 TTL、进行中周期 TTL 与最大条目数初始化报告缓存
func NewReportCacheWithOptions(dir string, ttl, partialTTL time.Duration, maxEntries int, resetOnStart bool) (*ReportCache, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = DefaultCacheDir()
	}
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	if partialTTL <= 0 {
		partialTTL = DefaultPartialCacheTTL
	}
	if partialTTL > ttl {
		partialTTL = ttl
	}
	if maxEntries <= 0 {
		maxEntries = DefaultMaxCacheEntries
	}
	if resetOnStart {
		// 仅清理专属子目录，避免误删 /tmp 自身
		cleaned := filepath.Clean(dir)
		if cleaned != "" && cleaned != "/" && cleaned != "/tmp" && cleaned != filepath.Clean(os.TempDir()) {
			_ = os.RemoveAll(cleaned)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建报告临时缓存目录 %s 失败: %w", dir, err)
	}
	return &ReportCache{
		dir:        dir,
		ttl:        ttl,
		partialTTL: partialTTL,
		maxEntries: maxEntries,
		now:        time.Now,
	}, nil
}

// Dir 返回实际使用的缓存目录路径
func (c *ReportCache) Dir() string {
	return c.dir
}

// TTL 返回完整周期缓存有效期
func (c *ReportCache) TTL() time.Duration {
	return c.ttl
}

// PartialTTL 返回进行中周期缓存有效期
func (c *ReportCache) PartialTTL() time.Duration {
	return c.partialTTL
}

// Get 读取未过期的缓存报告；若不存在、已过期或文件损坏则返回 false
func (c *ReportCache) Get(key string) (*CachedReport, bool) {
	if c == nil || key == "" {
		return nil, false
	}

	c.mu.RLock()
	entryDir := filepath.Join(c.dir, key)
	metaBytes, err := os.ReadFile(filepath.Join(entryDir, "meta.json"))
	if err != nil {
		c.mu.RUnlock()
		return nil, false
	}

	var meta cacheMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil || len(meta.Pages) == 0 {
		c.mu.RUnlock()
		return nil, false
	}

	if c.isExpired(meta, c.now()) {
		c.mu.RUnlock()
		c.deleteIfExpired(key)
		return nil, false
	}

	pages := make([]CachedPage, 0, len(meta.Pages))
	for _, pm := range meta.Pages {
		pngBytes, err := os.ReadFile(filepath.Join(entryDir, pm.File))
		if err != nil || len(pngBytes) == 0 {
			c.mu.RUnlock()
			return nil, false
		}
		pages = append(pages, CachedPage{
			Filename: pm.Filename,
			Caption:  pm.Caption,
			Width:    pm.Width,
			Height:   pm.Height,
			FileID:   pm.FileID,
			PNG:      pngBytes,
		})
	}
	c.mu.RUnlock()

	return &CachedReport{
		Key:       meta.Key,
		Caption:   meta.Caption,
		CreatedAt: meta.CreatedAt,
		ExpiresAt: c.effectiveExpiry(meta),
		IsPartial: meta.IsPartial,
		Pages:     pages,
	}, true
}

// Put 将生成的报告 PNG 与元数据写入临时目录缓存（按 isPartial 自动选用完整/进行中 TTL）
func (c *ReportCache) Put(key, caption string, isPartial bool, pages []CachedPage) error {
	if c == nil || key == "" || len(pages) == 0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp(c.dir, ".tmp-"+key+"-*")
	if err != nil {
		return fmt.Errorf("创建临时缓存写入目录失败: %w", err)
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	now := c.now()
	ttl := c.ttl
	if isPartial {
		ttl = c.partialTTL
	}

	meta := cacheMeta{
		Key:       key,
		Caption:   caption,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
		IsPartial: isPartial,
		Pages:     make([]cachePageMeta, 0, len(pages)),
	}

	for i, p := range pages {
		fileName := fmt.Sprintf("page_%d.png", i)
		if err := os.WriteFile(filepath.Join(tmpDir, fileName), p.PNG, 0o644); err != nil {
			return fmt.Errorf("写入缓存图片失败: %w", err)
		}
		meta.Pages = append(meta.Pages, cachePageMeta{
			File:     fileName,
			Filename: p.Filename,
			Caption:  p.Caption,
			Width:    p.Width,
			Height:   p.Height,
			FileID:   p.FileID,
		})
	}

	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "meta.json"), metaBytes, 0o644); err != nil {
		return fmt.Errorf("写入缓存元数据失败: %w", err)
	}

	targetDir := filepath.Join(c.dir, key)
	_ = os.RemoveAll(targetDir)
	if err := os.Rename(tmpDir, targetDir); err != nil {
		return fmt.Errorf("提交报告缓存失败: %w", err)
	}
	cleanupTmp = false

	// 写入 _final 封存报告时，顺手清理同周期遗留的 _partial 半成品缓存
	if partialKey := partialCounterpartKey(key); partialKey != "" {
		_ = os.RemoveAll(filepath.Join(c.dir, partialKey))
	}

	c.pruneLocked()
	return nil
}

// UpdateFileIDs 回填 Telegram 上传成功后返回的各页 FileID，使后续缓存命中可零流量秒发
func (c *ReportCache) UpdateFileIDs(key string, fileIDs []string) error {
	if c == nil || key == "" || len(fileIDs) == 0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	metaPath := filepath.Join(c.dir, key, "meta.json")
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return err
	}
	var meta cacheMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil || len(meta.Pages) != len(fileIDs) {
		return err
	}
	changed := false
	for i := range meta.Pages {
		if fileIDs[i] != "" && meta.Pages[i].FileID != fileIDs[i] {
			meta.Pages[i].FileID = fileIDs[i]
			changed = true
		}
	}
	if !changed {
		return nil
	}

	updated, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmpFile := metaPath + ".tmp"
	if err := os.WriteFile(tmpFile, updated, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpFile, metaPath)
}

func (c *ReportCache) effectiveExpiry(meta cacheMeta) time.Time {
	if !meta.ExpiresAt.IsZero() {
		return meta.ExpiresAt
	}
	ttl := c.ttl
	if meta.IsPartial {
		ttl = c.partialTTL
	}
	return meta.CreatedAt.Add(ttl)
}

func (c *ReportCache) isExpired(meta cacheMeta, now time.Time) bool {
	return !now.Before(c.effectiveExpiry(meta))
}

// deleteIfExpired 持写锁后二次校验是否确实过期再删除，避免并发写刚提交的新缓存被误删
func (c *ReportCache) deleteIfExpired(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entryDir := filepath.Join(c.dir, key)
	metaBytes, err := os.ReadFile(filepath.Join(entryDir, "meta.json"))
	if err != nil {
		return
	}
	var meta cacheMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil || c.isExpired(meta, c.now()) {
		_ = os.RemoveAll(entryDir)
	}
}

func (c *ReportCache) pruneLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	now := c.now()
	type activeEntry struct {
		path      string
		createdAt time.Time
	}
	var active []activeEntry

	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".tmp-") {
			continue
		}
		entryDir := filepath.Join(c.dir, ent.Name())
		metaBytes, err := os.ReadFile(filepath.Join(entryDir, "meta.json"))
		if err != nil {
			_ = os.RemoveAll(entryDir)
			continue
		}
		var meta cacheMeta
		if err := json.Unmarshal(metaBytes, &meta); err != nil || c.isExpired(meta, now) {
			_ = os.RemoveAll(entryDir)
			continue
		}
		active = append(active, activeEntry{path: entryDir, createdAt: meta.CreatedAt})
	}

	// 容量保护：超出 maxEntries 时按创建时间淘汰最旧条目
	if c.maxEntries > 0 && len(active) > c.maxEntries {
		sort.Slice(active, func(i, j int) bool {
			return active[i].createdAt.Before(active[j].createdAt)
		})
		for i := 0; i < len(active)-c.maxEntries; i++ {
			_ = os.RemoveAll(active[i].path)
		}
	}
}

// GenerationGate 全局非阻塞并发锁：保证同一时刻全 Bot 仅允许生成一份报告（不论周报/月报/年报或车辆）
type GenerationGate struct {
	mu      sync.Mutex
	active  bool
	current string
}

// TryAcquire 尝试独占全局报告生成权；若已有任意报告在生成中，则立即返回 ok=false 与当前任务名
func (g *GenerationGate) TryAcquire(taskDesc string) (release func(), busyDesc string, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.active {
		return nil, g.current, false
	}
	g.active = true
	g.current = taskDesc

	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.active = false
			g.current = ""
			g.mu.Unlock()
		})
	}, "", true
}
