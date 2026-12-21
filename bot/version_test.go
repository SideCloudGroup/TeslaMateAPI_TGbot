package bot

import (
	"errors"
	"strings"
	"testing"
)

func TestParseVersionFile(t *testing.T) {
	content := "# 注释行\n\n  v2026.12.14  \n# 尾部注释\n"
	if got := parseVersionFile(content); got != "v2026.12.14" {
		t.Errorf("parseVersionFile = %q, want v2026.12.14", got)
	}
	if got := parseVersionFile("# 只有注释\n\n"); got != "unknown" {
		t.Errorf("empty version file should be unknown, got %q", got)
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"v2026.12.14", "v2026.12.14", 0},
		{"v2026.12.13", "v2026.12.14", -1},
		{"v2026.12.14", "v2026.5.1", 1},
		{"v1.0.2", "v2026.1.1", -1},
		{"v2026.12", "v2026.12.0", 0},
		{"v2026.12.10", "v2026.12.9", 1},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestPickLatestTag(t *testing.T) {
	names := []string{"v1.0.3", "v2026.5.1", "v2026.12.13", "v2026.12.9", "v0.0.2"}
	if got := pickLatestTag(names); got != "v2026.12.13" {
		t.Errorf("pickLatestTag = %q, want v2026.12.13", got)
	}
}

func TestFormatVersionReport(t *testing.T) {
	same := formatVersionReport("v2026.12.14", "v2026.12.14", nil)
	if !strings.Contains(same, "已是仓库最新") {
		t.Errorf("same version report = %q", same)
	}
	newer := formatVersionReport("v2026.12.14", "v2026.12.15", nil)
	if !strings.Contains(newer, "v2026.12.15") || !strings.Contains(newer, "更新") {
		t.Errorf("update report = %q", newer)
	}
	failed := formatVersionReport("v2026.12.14", "", errors.New("dial tcp: no route to host"))
	if !strings.Contains(failed, "当前版本 v2026.12.14") || !strings.Contains(failed, "无法获取") {
		t.Errorf("fallback report = %q", failed)
	}
}

func TestVersionCommandRegistered(t *testing.T) {
	commands, _ := commandRegistrationPlan()
	for _, c := range commands {
		if c.Command == "version" {
			return
		}
	}
	t.Fatal("version command missing from registration plan")
}
