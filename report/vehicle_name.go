package report

import (
	"fmt"
	"strings"
)

// DisplayCarModel expands Tesla's compact trim badge into a readable model name.
func DisplayCarModel(model, trimBadging string) string {
	model = strings.TrimSpace(model)
	trimBadging = strings.TrimSpace(trimBadging)
	if trimBadging == "" {
		return fmt.Sprintf("Model %s", model)
	}

	badge := strings.ToUpper(trimBadging)
	performance := strings.HasPrefix(badge, "P")
	if performance {
		badge = badge[1:]
	}

	dualMotor := strings.HasSuffix(badge, "D")
	if dualMotor {
		badge = strings.TrimSuffix(badge, "D")
	}

	if badge == "" || !isNumericBadge(badge) {
		return fmt.Sprintf("Model %s %s", model, trimBadging)
	}

	name := fmt.Sprintf("Model %s", model)
	switch {
	case performance:
		name += " Performance"
	case dualMotor && (model == "3" || strings.EqualFold(model, "Y")):
		name += "+"
	case dualMotor:
		name += " Dual Motor"
	}

	return fmt.Sprintf("%s(%s度)", name, badge)
}

func isNumericBadge(badge string) bool {
	for _, r := range badge {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
