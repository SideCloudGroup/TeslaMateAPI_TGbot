package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReportCachePutGetAndSevenDayTTL(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports-cache")
	cache, err := NewReportCache(dir, 7*24*time.Hour, true)
	if err != nil {
		t.Fatalf("NewReportCache() error = %v", err)
	}

	baseNow := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	curNow := baseNow
	cache.now = func() time.Time { return curNow }

	key := CacheKey(1, PeriodWindow{Type: PeriodYearly, Key: "2026", IsPartial: false})
	wantPages := []CachedPage{
		{Filename: "p1.png", Caption: "P1", Width: 1080, Height: 1480, PNG: []byte("fake-png-1")},
		{Filename: "p2.png", Caption: "P2", Width: 1080, Height: 1480, PNG: []byte("fake-png-2")},
		{Filename: "p3.png", Caption: "P3", Width: 1080, Height: 1480, PNG: []byte("fake-png-3")},
	}
	if err := cache.Put(key, "2026年度报告", false, wantPages); err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	// 6天23小时后仍命中缓存
	curNow = baseNow.Add(7*24*time.Hour - time.Hour)
	got, ok := cache.Get(key)
	if !ok {
		t.Fatalf("Get() miss before 7d TTL, want hit")
	}
	if got.Caption != "2026年度报告" || len(got.Pages) != 3 {
		t.Fatalf("Get() = %#v, want 3 pages and caption", got)
	}
	if !bytes.Equal(got.Pages[2].PNG, []byte("fake-png-3")) {
		t.Fatalf("page 3 bytes mismatch")
	}

	// 满 7 天后过期并自动删除目录
	curNow = baseNow.Add(7*24*time.Hour + time.Second)
	if _, ok := cache.Get(key); ok {
		t.Fatalf("Get() hit after 7d TTL, want miss")
	}
	if _, err := os.Stat(filepath.Join(dir, key)); !os.IsNotExist(err) {
		t.Fatalf("expired cache entry dir should be removed, stat err = %v", err)
	}
}

func TestReportCachePartialIsolationShortTTLAndCleanup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports-partial")
	cache, err := NewReportCacheWithOptions(dir, 7*24*time.Hour, 12*time.Hour, 50, true)
	if err != nil {
		t.Fatalf("NewReportCacheWithOptions() error = %v", err)
	}

	baseNow := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) // 周一
	curNow := baseNow
	cache.now = func() time.Time { return curNow }

	partialWin := PeriodWindow{Type: PeriodWeekly, Key: "2026-W50", IsPartial: true}
	finalWin := PeriodWindow{Type: PeriodWeekly, Key: "2026-W50", IsPartial: false}

	pKey := CacheKey(1, partialWin)
	fKey := CacheKey(1, finalWin)
	if pKey == fKey {
		t.Fatalf("partial key %q must differ from final key %q", pKey, fKey)
	}

	// 写入周一的进行中周报
	if err := cache.Put(pKey, "进行中周报", true, []CachedPage{{Filename: "w.png", PNG: []byte("partial")}}); err != nil {
		t.Fatalf("Put(partial) error = %v", err)
	}

	// 6 小时后进行中缓存命中，但完整版键绝不误命中
	curNow = baseNow.Add(6 * time.Hour)
	if _, ok := cache.Get(pKey); !ok {
		t.Fatalf("partial report should hit within 12h TTL")
	}
	if _, ok := cache.Get(fKey); ok {
		t.Fatalf("final report key must NOT hit partial cache")
	}

	// 12 小时后进行中缓存自动过期
	curNow = baseNow.Add(12*time.Hour + time.Minute)
	if _, ok := cache.Get(pKey); ok {
		t.Fatalf("partial report should expire after 12h")
	}

	// 重新写入一个未过期的 partial，然后写入同周期 final，应自动清掉旧 partial 目录
	if err := cache.Put(pKey, "进行中周报2", true, []CachedPage{{Filename: "w.png", PNG: []byte("partial2")}}); err != nil {
		t.Fatalf("Put(partial2) error = %v", err)
	}
	if err := cache.Put(fKey, "完整周报", false, []CachedPage{{Filename: "w.png", PNG: []byte("final")}}); err != nil {
		t.Fatalf("Put(final) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, pKey)); !os.IsNotExist(err) {
		t.Fatalf("writing final report should remove counterpart partial dir, stat err = %v", err)
	}
}

func TestReportCacheUpdateFileIDsAndMaxEntriesEviction(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports-fileid")
	cache, err := NewReportCacheWithOptions(dir, 7*24*time.Hour, 12*time.Hour, 3, true)
	if err != nil {
		t.Fatalf("NewReportCacheWithOptions() error = %v", err)
	}

	baseNow := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	curNow := baseNow
	cache.now = func() time.Time { return curNow }

	// 测试 UpdateFileIDs 持久化与回读
	k0 := CacheKey(1, PeriodWindow{Type: PeriodYearly, Key: "2026", IsPartial: false})
	pages := []CachedPage{
		{Filename: "p1.png", PNG: []byte("1")},
		{Filename: "p2.png", PNG: []byte("2")},
	}
	if err := cache.Put(k0, "年报", false, pages); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if err := cache.UpdateFileIDs(k0, []string{"AgAC_ID_1", "AgAC_ID_2"}); err != nil {
		t.Fatalf("UpdateFileIDs() error = %v", err)
	}
	got, ok := cache.Get(k0)
	if !ok || got.Pages[0].FileID != "AgAC_ID_1" || got.Pages[1].FileID != "AgAC_ID_2" {
		t.Fatalf("expected persisted FileIDs, got %#v (ok=%v)", got, ok)
	}

	// 再写入 4 个新条目（总计 5 > maxEntries=3），最旧的 2 个应被自动淘汰
	for i := 1; i <= 4; i++ {
		curNow = baseNow.Add(time.Duration(i) * time.Minute)
		k := CacheKey(1, PeriodWindow{Type: PeriodMonthly, Key: fmt.Sprintf("2026-%02d", i), IsPartial: false})
		if err := cache.Put(k, "月报", false, []CachedPage{{Filename: "m.png", PNG: []byte("m")}}); err != nil {
			t.Fatalf("Put(%d) error = %v", i, err)
		}
	}

	if _, ok := cache.Get(k0); ok {
		t.Fatalf("oldest entry should have been evicted when exceeding maxEntries=3")
	}
	k1 := CacheKey(1, PeriodWindow{Type: PeriodMonthly, Key: "2026-01", IsPartial: false})
	if _, ok := cache.Get(k1); ok {
		t.Fatalf("second oldest entry should have been evicted")
	}
	k4 := CacheKey(1, PeriodWindow{Type: PeriodMonthly, Key: "2026-04", IsPartial: false})
	if _, ok := cache.Get(k4); !ok {
		t.Fatalf("newest entry should remain in cache")
	}
}

func TestReportCacheResetOnRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports-restart")
	cache1, err := NewReportCache(dir, DefaultCacheTTL, true)
	if err != nil {
		t.Fatalf("NewReportCache(1) error = %v", err)
	}
	key := CacheKey(1, PeriodWindow{Type: PeriodMonthly, Key: "2026-11", IsPartial: false})
	if err := cache1.Put(key, "月报", false, []CachedPage{{Filename: "m.png", PNG: []byte("png")}}); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if _, ok := cache1.Get(key); !ok {
		t.Fatalf("expected cache hit before restart")
	}

	// 模拟 Bot 重启：resetOnStart=true 清空旧缓存
	cache2, err := NewReportCache(dir, DefaultCacheTTL, true)
	if err != nil {
		t.Fatalf("NewReportCache(2) error = %v", err)
	}
	if _, ok := cache2.Get(key); ok {
		t.Fatalf("expected cache miss after restart reset")
	}
}

func TestGenerationGateBlocksConcurrentReportsAcrossAllPeriods(t *testing.T) {
	var gate GenerationGate
	periods := []string{"2026年第49周 周报", "2026年11月 月报", "2026年度 报告", "2026年10月 月报"}

	const workers = 12
	startCh := make(chan struct{})
	holdCh := make(chan struct{})
	var acquiredCount atomic.Int32
	var rejectedCount atomic.Int32
	var winnerRelease func()
	var winnerMu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		task := periods[i%len(periods)]
		go func(desc string) {
			defer wg.Done()
			<-startCh
			release, busy, ok := gate.TryAcquire(desc)
			if ok {
				acquiredCount.Add(1)
				winnerMu.Lock()
				winnerRelease = release
				winnerMu.Unlock()
				<-holdCh
			} else {
				if busy == "" {
					t.Errorf("rejected caller received empty busyDesc")
				}
				rejectedCount.Add(1)
			}
		}(task)
	}

	close(startCh)
	deadline := time.Now().Add(2 * time.Second)
	for rejectedCount.Load() < workers-1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if got := acquiredCount.Load(); got != 1 {
		t.Fatalf("acquiredCount = %d, want strictly 1", got)
	}
	if got := rejectedCount.Load(); got != workers-1 {
		t.Fatalf("rejectedCount = %d, want %d", got, workers-1)
	}

	close(holdCh)
	wg.Wait()
	winnerRelease()
	winnerRelease()

	rel2, _, ok := gate.TryAcquire("2026年第50周 周报")
	if !ok {
		t.Fatalf("expected gate to be available after release")
	}
	rel2()
}
