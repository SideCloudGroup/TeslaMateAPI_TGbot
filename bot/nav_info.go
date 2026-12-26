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
	line := fmt.Sprintf("📏 距离目的地: %.1f %s | ⏱ 预计 %s | 🔋 预计到达电量: %d%%",
		float64(route.DistanceToArrival), html.EscapeString(units.UnitOfLength), timeText, int(route.EnergyAtArrival))
	if route.TrafficMinutesDelay > 0 {
		line += fmt.Sprintf(" | 🚦 拥堵 +%d分", int(route.TrafficMinutesDelay+0.5))
	}
	return "🧭 导航前往: " + html.EscapeString(dest) + "\n" + line + "\n"
}
