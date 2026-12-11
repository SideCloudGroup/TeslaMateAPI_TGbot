package render

import (
	"fmt"

	"teslamate-bot/config"
	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

// RenderReport 根据报表周期自动选择合适的排版模板并生成高清 PNG（无浏览器依赖）
func RenderReport(data *report.ReportData, cfg config.ReportConfig) ([]RenderedPage, error) {
	if data == nil {
		return nil, fmt.Errorf("报表数据为空")
	}
	fb, err := NewFontBook(cfg)
	if err != nil {
		return nil, err
	}
	defer fb.Close()

	switch data.Window.Type {
	case report.PeriodWeekly:
		page, err := renderWeekly(fb, data)
		if err != nil {
			return nil, err
		}
		return []RenderedPage{page}, nil

	case report.PeriodMonthly:
		page, err := renderMonthly(fb, data)
		if err != nil {
			return nil, err
		}
		return []RenderedPage{page}, nil

	case report.PeriodYearly:
		return renderYearly(fb, data)

	default:
		return nil, fmt.Errorf("未知报表类型: %s", data.Window.Type)
	}
}

func measureHeroHeight(fb *FontBook, data *report.ReportData, showPersona bool) float64 {
	y := 38.0 + 50.0
	if !showPersona {
		return y + 54.0
	}
	sub := data.Insight.Headline
	if sub == "" {
		sub = data.Insight.PersonaSubtitle
	}
	tmp := gg.NewContext(10, 10)
	lines := MeasureWrappedLines(tmp, fb.Face(20, false), sub, ContentW)
	if lines < 1 {
		lines = 1
	}
	if lines > 2 {
		lines = 2
	}
	return y + 62.0 + float64(lines)*28.0 + 14.0 + 48.0
}
