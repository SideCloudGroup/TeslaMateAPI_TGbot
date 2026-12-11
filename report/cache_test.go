package report

import (
	"bytes"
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

	key := CacheKey(1, PeriodWindow{Type: PeriodYearly, Key: "2026"})
	wantPages := []CachedPage{
		{Filename: "p1.png", Caption: "P1", Width: 1080, Height: 1480, PNG: []byte("fake-png-1")},
		{Filename: "p2.png", Caption: "P2", Width: 1080, Height: 1480, PNG: []byte("fake-png-2")},
		{Filename: "p3.png", Caption: "P3", Width: 1080, Height: 1480, PNG: []byte("fake-png-3")},
	}
	if err := cache.Put(key, "2026年度报告", wantPages); err != nil {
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

func TestReportCacheResetOnRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports-restart")
	cache1, err := NewReportCache(dir, DefaultCacheTTL, true)
	if err != nil {
		t.Fatalf("NewReportCache(1) error = %v", err)
	}
	key := CacheKey(1, PeriodWindow{Type: PeriodMonthly, Key: "2026-11"})
	if err := cache1.Put(key, "月报", []CachedPage{{Filename: "m.png", PNG: []byte("png")}}); err != nil {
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
	// 等待所有拒绝者完成（1 个胜者仍在持有锁）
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

	// 释放锁（测试幂等二次释放）
	close(holdCh)
	wg.Wait()
	winnerRelease()
	winnerRelease()

	// 释放后应可再次获取不同周期的报告锁
	rel2, _, ok := gate.TryAcquire("2026年第50周 周报")
	if !ok {
		t.Fatalf("expected gate to be available after release")
	}
	rel2()
}
