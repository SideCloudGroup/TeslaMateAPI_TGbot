package bot

import (
	"fmt"
	"html"
	"strings"

	"teslamate-bot/models"
)

// buildStatusNavLines 仅在存在活动导航路线（目的地非空）时生成导航信息行，
// 否则返回空串，status 菜单完全不显示导航相关内容。
func buildStatusNavLines(status models.CarStatus, units models.Units) string {
	route := status.DrivingDetails.ActiveRoute
	dest := strings.TrimSpace(route.Destination)
	if dest == "" {
		return ""
	}
	mins := int(route.MinutesToArrival + 0.5)
	timeText := fmt.Sprintf("%d分钟", mins)
	if mins >= 60 {
		timeText = fmt.Sprintf("%d时%d分", mins/60, mins%60)
	}
	lines := []string{
		"🧭 导航前往: " + html.EscapeString(dest),
		fmt.Sprintf("📏 距离目的地: %.1f %s", float64(route.DistanceToArrival), html.EscapeString(units.UnitOfLength)),
		fmt.Sprintf("⏱ 预计 %s", timeText),
		fmt.Sprintf("🔋 预计到达电量: %d%%", int(route.EnergyAtArrival)),
	}
	if route.TrafficMinutesDelay > 0 {
		lines = append(lines, fmt.Sprintf("🚦 拥堵 +%d分", int(route.TrafficMinutesDelay+0.5)))
	}
	lines = append(lines, "━━━━━━━━━━━━━━━━━━")
	return strings.Join(lines, "\n") + "\n"
}
