package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"teslamate-bot"
)

// versionTagsAPIURL 仓库公开 tag 列表（匿名只读）
const versionTagsAPIURL = "https://api.github.com/repos/SideCloudGroup/TeslaMateAPI_TGbot/tags?per_page=100"

// parseVersionFile 从 VERSION 文件内容提取版本号（忽略注释与空行）
func parseVersionFile(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return line
	}
	return "unknown"
}

func versionSegments(v string) []string {
	return strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
}

func compareVersionSeg(a, b string) int {
	an, aerr := strconv.Atoi(strings.TrimSpace(a))
	bn, berr := strconv.Atoi(strings.TrimSpace(b))
	if aerr == nil && berr == nil {
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	}
	return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
}

// compareVersions 按数字段逐位比较 v2026.12.14 风格版本；缺位按 0 补齐
func compareVersions(a, b string) int {
	as, bs := versionSegments(a), versionSegments(b)
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		sa, sb := "0", "0"
		if i < len(as) {
			sa = as[i]
		}
		if i < len(bs) {
			sb = bs[i]
		}
		if c := compareVersionSeg(sa, sb); c != 0 {
			return c
		}
	}
	return 0
}

// pickLatestTag 返回版本号语义上最大的 tag
func pickLatestTag(names []string) string {
	best := ""
	for _, name := range names {
		if best == "" || compareVersions(name, best) > 0 {
			best = name
		}
	}
	return best
}

// fetchLatestTag 拉取远端仓库最新 tag；网络受限或无 tag 时返回错误
func fetchLatestTag(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, versionTagsAPIURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "teslamate-tgbot-version-check")
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var tags []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &tags); err != nil {
		return "", fmt.Errorf("解析 tag 列表失败: %w", err)
	}
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		names = append(names, t.Name)
	}
	latest := pickLatestTag(names)
	if latest == "" {
		return "", fmt.Errorf("远端无可用 tag")
	}
	return latest, nil
}

// formatVersionReport 组装 /version 回复；获取失败时回退为仅本地版本
func formatVersionReport(current, latest string, fetchErr error) string {
	head := fmt.Sprintf("📦 当前版本 %s", current)
	if fetchErr != nil {
		detail := fetchErr.Error()
		if len(detail) > 80 {
			detail = detail[:80]
		}
		return fmt.Sprintf("%s\n⚠️ 无法获取仓库最新 tag（%s），已回退为仅显示本地版本", head, detail)
	}
	switch compareVersions(current, latest) {
	case 0:
		return fmt.Sprintf("%s\n✅ 已是仓库最新 tag", head)
	case -1:
		return fmt.Sprintf("%s\n⬆️ 发现新版本 %s，建议更新部署", head, latest)
	default:
		return fmt.Sprintf("%s\n🔮 本地版本领先于远端最新 tag %s（可能尚未推送 tag）", head, latest)
	}
}

// HandleVersion 展示当前版本并对比远端最新 tag
func (h *Handler) HandleVersion(ctx context.Context) string {
	current := parseVersionFile(versioninfo.Raw())
	latest, err := fetchLatestTag(ctx)
	return formatVersionReport(current, latest, err)
}
