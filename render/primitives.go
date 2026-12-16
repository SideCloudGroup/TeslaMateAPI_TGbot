package render

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"strings"

	"teslamate-bot/report"

	"github.com/fogleman/gg"
)

// RenderedPage 单张渲染完成的报表 PNG 图片
type RenderedPage struct {
	Filename string
	Caption  string
	Width    int
	Height   int
	PNG      []byte
}

// 设计系统常量
const (
	CanvasW    = 1080.0
	MarginX    = 44.0
	ContentW   = CanvasW - MarginX*2 // 992px
	CardGap    = 20.0
	CardPad    = 26.0
	CardRadius = 22.0
)

// 调色板（Tesla / Apple 暗色数据编辑风）
var (
	ColBgTop     = hexRGBA("#090D14", 1.0)
	ColBgBottom  = hexRGBA("#101725", 1.0)
	ColCardTop   = hexRGBA("#151D2C", 1.0)
	ColCardBot   = hexRGBA("#111826", 1.0)
	ColCardRim   = hexRGBA("#25324B", 1.0)
	ColSubCard   = hexRGBA("#1A2436", 1.0)
	ColSubRim    = hexRGBA("#2B3A55", 1.0)
	ColGridLine  = hexRGBA("#233047", 0.7)

	ColTextPri   = hexRGBA("#F8FAFC", 1.0)
	ColTextSec   = hexRGBA("#CBD5E1", 1.0)
	ColTextMuted = hexRGBA("#8395B0", 1.0)
	ColTextDim   = hexRGBA("#526480", 1.0)

	ColCyan      = hexRGBA("#38BDF8", 1.0)
	ColBlue      = hexRGBA("#60A5FA", 1.0)
	ColEmerald   = hexRGBA("#10B981", 1.0)
	ColAmber     = hexRGBA("#F59E0B", 1.0)
	ColCoral     = hexRGBA("#F43F5E", 1.0)
	ColViolet    = hexRGBA("#A78BFA", 1.0)
	ColTeslaRed  = hexRGBA("#E82127", 1.0)
)

func hexRGBA(hex string, alpha float64) color.NRGBA {
	hex = strings.TrimPrefix(hex, "#")
	var r, g, b uint8
	if len(hex) == 6 {
		fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b)
	}
	a := uint8(math.Round(math.Max(0, math.Min(1, alpha)) * 255))
	return color.NRGBA{R: r, G: g, B: b, A: a}
}

func withAlpha(c color.NRGBA, alpha float64) color.NRGBA {
	c.A = uint8(math.Round(math.Max(0, math.Min(1, alpha)) * 255))
	return c
}

func setCol(dc *gg.Context, c color.NRGBA) {
	dc.SetRGBA255(int(c.R), int(c.G), int(c.B), int(c.A))
}

func encodeContextPNG(dc *gg.Context) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, dc.Image()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// exteriorAccent 根据车辆外观颜色返回环境氛围光色调
func exteriorAccent(extColor string) color.NRGBA {
	s := strings.ToLower(extColor)
	switch {
	case strings.Contains(s, "red"):
		return ColCoral
	case strings.Contains(s, "blue"):
		return ColCyan
	case strings.Contains(s, "silver"), strings.Contains(s, "grey"), strings.Contains(s, "gray"):
		return ColBlue
	case strings.Contains(s, "black"):
		return ColViolet
	default: // PearlWhite 等
		return ColCyan
	}
}

// drawBackdrop 绘制暗黑渐变底图 + 顶部环境光晕 + 极细红线标识
func drawBackdrop(dc *gg.Context, w, h float64, accent color.NRGBA) {
	bg := gg.NewLinearGradient(0, 0, 0, h)
	bg.AddColorStop(0, ColBgTop)
	bg.AddColorStop(1, ColBgBottom)
	dc.SetFillStyle(bg)
	dc.DrawRectangle(0, 0, w, h)
	dc.Fill()

	// 右上角柔和环境光晕
	glow1 := gg.NewRadialGradient(w*0.86, 90, 20, w*0.86, 90, 480)
	glow1.AddColorStop(0, withAlpha(accent, 0.16))
	glow1.AddColorStop(0.55, withAlpha(accent, 0.05))
	glow1.AddColorStop(1, withAlpha(accent, 0))
	dc.SetFillStyle(glow1)
	dc.DrawRectangle(0, 0, w, 620)
	dc.Fill()

	// 左下角微弱紫光平衡视觉重心
	glow2 := gg.NewRadialGradient(w*0.14, h*0.72, 10, w*0.14, h*0.72, 420)
	glow2.AddColorStop(0, withAlpha(ColViolet, 0.09))
	glow2.AddColorStop(1, withAlpha(ColViolet, 0))
	dc.SetFillStyle(glow2)
	dc.DrawRectangle(0, h*0.35, w, h*0.65)
	dc.Fill()

	// 顶部 4px 渐变高光条
	topBar := gg.NewLinearGradient(0, 0, w, 0)
	topBar.AddColorStop(0, ColTeslaRed)
	topBar.AddColorStop(0.5, accent)
	topBar.AddColorStop(1, ColViolet)
	dc.SetFillStyle(topBar)
	dc.DrawRectangle(0, 0, w, 4)
	dc.Fill()
}

// drawCard 绘制带微渐变与精细边框的圆角玻璃卡片
func drawCard(dc *gg.Context, x, y, w, h, radius float64) {
	// 柔和阴影
	dc.DrawRoundedRectangle(x, y+4, w, h, radius)
	dc.SetRGBA(0, 0, 0, 0.28)
	dc.Fill()

	// 卡片主体渐变
	grad := gg.NewLinearGradient(x, y, x, y+h)
	grad.AddColorStop(0, ColCardTop)
	grad.AddColorStop(1, ColCardBot)
	dc.SetFillStyle(grad)
	dc.DrawRoundedRectangle(x, y, w, h, radius)
	dc.Fill()

	// 1.2px 精致描边
	dc.DrawRoundedRectangle(x+0.6, y+0.6, w-1.2, h-1.2, radius)
	setCol(dc, ColCardRim)
	dc.SetLineWidth(1.2)
	dc.Stroke()
}

// drawSubCard 绘制嵌套内卡片
func drawSubCard(dc *gg.Context, x, y, w, h, radius float64, rim color.NRGBA) {
	dc.DrawRoundedRectangle(x, y, w, h, radius)
	setCol(dc, ColSubCard)
	dc.Fill()

	dc.DrawRoundedRectangle(x+0.5, y+0.5, w-1, h-1, radius)
	setCol(dc, rim)
	dc.SetLineWidth(1.0)
	dc.Stroke()
}

// drawPill 绘制圆角胶囊标签，返回总宽度
func drawPill(dc *gg.Context, fb *FontBook, x, y, fontSize float64, bold bool, text string, fg, bg, rim color.NRGBA) float64 {
	dc.SetFontFace(fb.Face(fontSize, bold))
	tw, _ := dc.MeasureString(text)
	padX := 14.0
	h := fontSize + 14.0
	w := tw + padX*2

	dc.DrawRoundedRectangle(x, y, w, h, h/2)
	setCol(dc, bg)
	dc.Fill()

	if rim.A > 0 {
		dc.DrawRoundedRectangle(x+0.5, y+0.5, w-1, h-1, h/2)
		setCol(dc, rim)
		dc.SetLineWidth(1.0)
		dc.Stroke()
	}

	setCol(dc, fg)
	dc.DrawStringAnchored(text, x+w/2, y+h/2+1, 0.5, 0.36)
	return w
}

// drawSectionHeader 绘制区块标题条
func drawSectionHeader(dc *gg.Context, fb *FontBook, x, y, w float64, accent color.NRGBA, title, rightHint string) {
	dc.DrawRoundedRectangle(x, y+3, 5, 22, 2.5)
	setCol(dc, accent)
	dc.Fill()

	dc.SetFontFace(fb.Face(23, true))
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored(title, x+16, y+22, 0, 0)

	if rightHint != "" {
		dc.SetFontFace(fb.Face(16, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(rightHint, x+w, y+21, 1, 0)
	}
}

// kpiSpec 单个 KPI 指标卡参数
type kpiSpec struct {
	Label      string
	Value      string
	Unit       string
	Sub        string
	Badge      string
	BadgeCol   color.NRGBA
	Accent     color.NRGBA
	Icon       string
}

func drawKPICard(dc *gg.Context, fb *FontBook, x, y, w, h float64, spec kpiSpec) {
	drawCard(dc, x, y, w, h, 18)

	// 左侧微光装饰条
	dc.DrawRoundedRectangle(x+14, y+18, 4, h-36, 2)
	setCol(dc, withAlpha(spec.Accent, 0.85))
	dc.Fill()

	// 顶部标签 + 图标
	drawVectorIcon(dc, spec.Icon, x+38, y+30, 9, spec.Accent)
	dc.SetFontFace(fb.Face(17, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(spec.Label, x+54, y+35, 0, 0)

	// 右上角环比胶囊
	if spec.Badge != "" {
		dc.SetFontFace(fb.Face(14, true))
		bw, _ := dc.MeasureString(spec.Badge)
		px := x + w - 18 - (bw + 20)
		drawPill(dc, fb, px, y+16, 14, true, spec.Badge, spec.BadgeCol, withAlpha(spec.BadgeCol, 0.14), withAlpha(spec.BadgeCol, 0.35))
	}

	// 大数字 + 单位
	valSize := 42.0
	if len([]rune(spec.Value)) >= 7 || w < 320 {
		valSize = 36.0
	}
	dc.SetFontFace(fb.Face(valSize, true))
	vw, _ := dc.MeasureString(spec.Value)
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored(spec.Value, x+32, y+92, 0, 0)

	if spec.Unit != "" {
		dc.SetFontFace(fb.Face(18, false))
		setCol(dc, ColTextSec)
		dc.DrawStringAnchored(spec.Unit, x+32+vw+8, y+90, 0, 0)
	}

	// 底部辅助说明
	if spec.Sub != "" {
		dc.SetFontFace(fb.Face(15.5, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(spec.Sub, x+32, y+h-20, 0, 0)
	}
}

// drawHeroHeader 绘制页面顶部统一 Editorial Hero 头图，返回结束 Y 坐标
func drawHeroHeader(dc *gg.Context, fb *FontBook, data *report.ReportData, pageBadge string, showPersona bool) float64 {
	y := 38.0
	accent := exteriorAccent(data.Car.ExteriorColor)

	// 顶行：周期徽章 + 车型 + 日期范围
	pw := drawPill(dc, fb, MarginX, y, 15, true, pageBadge, accent, withAlpha(accent, 0.15), withAlpha(accent, 0.45))
	carText := fmt.Sprintf("%s  ·  %s", data.Car.Name, report.DisplayCarModel(data.Car.Model, data.Car.TrimBadging))
	dc.SetFontFace(fb.Face(18, true))
	setCol(dc, ColTextSec)
	dc.DrawStringAnchored(carText, MarginX+pw+14, y+21, 0, 0)

	dc.SetFontFace(fb.Face(16, false))
	setCol(dc, ColTextMuted)
	dc.DrawStringAnchored(data.Window.Subtitle, CanvasW-MarginX, y+21, 1, 0)

	y += 50
	if !showPersona {
		// 副页紧凑标题
		dc.SetFontFace(fb.Face(34, true))
		setCol(dc, ColTextPri)
		dc.DrawStringAnchored(data.Window.Title, MarginX, y+34, 0, 0)
		return y + 54
	}

	// 车主人设大标题
	persona := data.Insight.PersonaTitle
	if persona == "" {
		persona = data.Window.Title
	}
	dc.SetFontFace(fb.Face(44, true))
	setCol(dc, ColTextPri)
	dc.DrawStringAnchored(persona, MarginX, y+44, 0, 0)

	// 副标题 / 核心发现
	sub := data.Insight.Headline
	if sub == "" {
		sub = data.Insight.PersonaSubtitle
	}
	y += 62
	dc.SetFontFace(fb.Face(20, false))
	setCol(dc, ColTextSec)
	subLines := WrapText(dc, sub, ContentW)
	for i, line := range subLines {
		if i >= 2 {
			break
		}
		dc.DrawStringAnchored(line, MarginX, y+22+float64(i)*28, 0, 0)
	}
	y += float64(minInt(len(subLines), 2))*28 + 14

	// 标签胶囊行 + 右侧表显总里程
	tx := MarginX
	tagColors := []color.NRGBA{ColCyan, ColEmerald, ColAmber}
	for i, tag := range data.Insight.Tags {
		c := tagColors[i%len(tagColors)]
		w := drawPill(dc, fb, tx, y, 15, true, tag, c, withAlpha(c, 0.13), withAlpha(c, 0.35))
		tx += w + 10
	}

	if data.Car.CurrentOdometer > 0 {
		odoStr := fmt.Sprintf("总里程 %.0f %s", data.Car.CurrentOdometer, data.LengthUnit)
		dc.SetFontFace(fb.Face(16, false))
		setCol(dc, ColTextMuted)
		dc.DrawStringAnchored(odoStr, CanvasW-MarginX, y+20, 1, 0)
	}

	return y + 48
}

// drawFooter 绘制底部署名栏
func drawFooter(dc *gg.Context, fb *FontBook, data *report.ReportData, h float64, pageHint string) {
	y := h - 30
	dc.DrawLine(MarginX, y-22, CanvasW-MarginX, y-22)
	setCol(dc, ColGridLine)
	dc.SetLineWidth(1)
	dc.Stroke()

	left := fmt.Sprintf("TeslaMate Telemetry  ·  %s", data.Window.Title)
	if data.Car.CurrentVersion != "" {
		left += fmt.Sprintf("  ·  v%s", data.Car.CurrentVersion)
	}
	dc.SetFontFace(fb.Face(14.5, false))
	setCol(dc, ColTextDim)
	dc.DrawStringAnchored(left, MarginX, y, 0, 0)

	aiTag := "本地规则分析"
	if data.Insight.Source == "llm" {
		aiTag = fmt.Sprintf("AI 洞察 (%s)", data.Insight.Model)
	}
	right := fmt.Sprintf("%s  ·  %s", aiTag, data.GeneratedAt.Format("2006-01-02 15:04"))
	if pageHint != "" {
		right = pageHint + "  ·  " + right
	}
	dc.DrawStringAnchored(right, CanvasW-MarginX, y, 1, 0)
}

// drawVectorIcon 绘制极简纯矢量线性图标（无 Emoji 字体依赖）
func drawVectorIcon(dc *gg.Context, kind string, cx, cy, r float64, col color.NRGBA) {
	dc.Push()
	defer dc.Pop()
	setCol(dc, col)
	dc.SetLineWidth(2.0)

	switch kind {
	case "bolt":
		dc.MoveTo(cx+r*0.15, cy-r)
		dc.LineTo(cx-r*0.6, cy+r*0.1)
		dc.LineTo(cx+r*0.05, cy+r*0.1)
		dc.LineTo(cx-r*0.18, cy+r)
		dc.LineTo(cx+r*0.62, cy-r*0.12)
		dc.LineTo(cx-r*0.05, cy-r*0.12)
		dc.ClosePath()
		dc.Fill()
	case "road":
		dc.DrawCircle(cx, cy, r*0.85)
		dc.Stroke()
		dc.MoveTo(cx-r*0.45, cy+r*0.35)
		dc.QuadraticTo(cx, cy-r*0.5, cx+r*0.45, cy+r*0.35)
		dc.Stroke()
	case "gauge":
		dc.DrawArc(cx, cy+r*0.15, r*0.85, math.Pi*0.95, math.Pi*2.05)
		dc.Stroke()
		dc.MoveTo(cx, cy+r*0.15)
		dc.LineTo(cx+r*0.52, cy-r*0.35)
		dc.Stroke()
		dc.DrawCircle(cx, cy+r*0.15, 2.2)
		dc.Fill()
	case "battery":
		dc.DrawRoundedRectangle(cx-r*0.9, cy-r*0.5, r*1.6, r*1.0, 2.5)
		dc.Stroke()
		dc.DrawRectangle(cx+r*0.75, cy-r*0.24, r*0.22, r*0.48)
		dc.Fill()
		dc.DrawRectangle(cx-r*0.68, cy-r*0.28, r*0.95, r*0.56)
		dc.Fill()
	case "wallet":
		dc.DrawRoundedRectangle(cx-r*0.85, cy-r*0.6, r*1.7, r*1.2, 3)
		dc.Stroke()
		dc.DrawCircle(cx+r*0.38, cy, 2.2)
		dc.Fill()
	case "clock":
		dc.DrawCircle(cx, cy, r*0.85)
		dc.Stroke()
		dc.MoveTo(cx, cy-r*0.48)
		dc.LineTo(cx, cy)
		dc.LineTo(cx+r*0.4, cy+r*0.22)
		dc.Stroke()
	case "spark":
		// 四芒星 AI 图标
		dc.MoveTo(cx, cy-r)
		dc.QuadraticTo(cx, cy, cx+r, cy)
		dc.QuadraticTo(cx, cy, cx, cy+r)
		dc.QuadraticTo(cx, cy, cx-r, cy)
		dc.QuadraticTo(cx, cy, cx, cy-r)
		dc.ClosePath()
		dc.Fill()
	case "flame":
		dc.MoveTo(cx, cy-r*0.95)
		dc.CubicTo(cx+r*0.85, cy-r*0.2, cx+r*0.7, cy+r*0.9, cx, cy+r*0.9)
		dc.CubicTo(cx-r*0.7, cy+r*0.9, cx-r*0.85, cy-r*0.2, cx, cy-r*0.95)
		dc.ClosePath()
		dc.Fill()
	default:
		dc.DrawCircle(cx, cy, r*0.65)
		dc.Fill()
	}
}

func formatSignedPct(v float64) string {
	if v > 0.05 {
		return fmt.Sprintf("+%.1f%%", v)
	}
	if v < -0.05 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return "持平"
}

func formatSignedWh(v float64) string {
	if v > 0.5 {
		return fmt.Sprintf("+%.0f Wh", v)
	}
	if v < -0.5 {
		return fmt.Sprintf("%.0f Wh", v)
	}
	return "持平"
}

func deltaColorGoodUp(v float64) color.NRGBA {
	if v > 0.5 {
		return ColEmerald
	}
	if v < -0.5 {
		return ColAmber
	}
	return ColTextMuted
}

func deltaColorGoodDown(v float64) color.NRGBA {
	if v < -0.5 {
		return ColEmerald
	}
	if v > 0.5 {
		return ColCoral
	}
	return ColTextMuted
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
