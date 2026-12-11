package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultCacheTTL 默认报告缓存有效期（7 天）
const DefaultCacheTTL = 7 * 24 * time.Hour

// DefaultCacheDir 返回默认临时缓存目录（Linux/macOS 为 /tmp/teslamate-bot-reports，Windows 为系统 Temp 目录）
func DefaultCacheDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.TempDir(), "teslamate-bot-reports")
	}
	return "/tmp/teslamate-bot-reports"
}

// CacheKey 生成按车辆、周期类型与周期标识隔离的安全目录键名
func CacheKey(carID int, win PeriodWindow) string {
	safeKey := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_").Replace(win.Key)
	return fmt.Sprintf("car_%d_%s_%s", carID, win.Type, safeKey)
}

// CachedPage 缓存中的单张图片数据
type CachedPage struct {
	Filename string
	Caption  string
	Width    int
	Height   int
	PNG      []byte
}

// CachedReport 缓存命中的完整报告（含图片与文案）
type CachedReport struct {
	Key       string
	Caption   string
	CreatedAt time.Time
	Pages     []CachedPage
}

type cacheMeta struct {
	Key       string          `json:"key"`
	Caption   string          `json:"caption"`
	CreatedAt time.Time       `json:"created_at"`
	Pages     []cachePageMeta `json:"pages"`
}

type cachePageMeta struct {
	File     string `json:"file"`
	Filename string `json:"filename"`
	Caption  string `json:"caption"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// ReportCache 基于临时目录（默认 /tmp）的文件缓存，支持 TTL 过期与启动清空
type ReportCache struct {
	dir string
	ttl time.Duration
	now func() time.Time
	mu  sync.RWMutex
}

// NewReportCache 初始化报告临时文件缓存；resetOnStart=true 时在启动阶段清空旧缓存（保证重启后重新生成）
func NewReportCache(dir string, ttl time.Duration, resetOnStart bool) (*ReportCache, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = DefaultCacheDir()
	}
	if ttl <= 0 {
		ttl = DefaultCacheTTL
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
		dir: dir,
		ttl: ttl,
		now: time.Now,
	}, nil
}

// Dir 返回实际使用的缓存目录路径
func (c *ReportCache) Dir() string {
	return c.dir
}

// TTL 返回缓存有效期
func (c *ReportCache) TTL() time.Duration {
	return c.ttl
}

// Get 读取未过期的缓存报告；若不存在、已过 7 天或文件损坏则返回 false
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

	if c.now().Sub(meta.CreatedAt) >= c.ttl {
		c.mu.RUnlock()
		c.deleteEntry(key)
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
			PNG:      pngBytes,
		})
	}
	c.mu.RUnlock()

	return &CachedReport{
		Key:       meta.Key,
		Caption:   meta.Caption,
		CreatedAt: meta.CreatedAt,
		Pages:     pages,
	}, true
}

// Put 将生成的报告 PNG 与元数据写入临时目录缓存，并顺手清理已过期的旧目录
func (c *ReportCache) Put(key, caption string, pages []CachedPage) error {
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

	meta := cacheMeta{
		Key:       key,
		Caption:   caption,
		CreatedAt: c.now(),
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

	c.pruneExpiredLocked()
	return nil
}

func (c *ReportCache) deleteEntry(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = os.RemoveAll(filepath.Join(c.dir, key))
}

func (c *ReportCache) pruneExpiredLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	now := c.now()
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".tmp-") {
			continue
		}
		entryDir := filepath.Join(c.dir, ent.Name())
		metaBytes, err := os.ReadFile(filepath.Join(entryDir, "meta.json"))
		if err != nil {
			continue
		}
		var meta cacheMeta
		if err := json.Unmarshal(metaBytes, &meta); err != nil || now.Sub(meta.CreatedAt) >= c.ttl {
			_ = os.RemoveAll(entryDir)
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
