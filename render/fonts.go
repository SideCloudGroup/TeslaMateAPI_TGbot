package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"teslamate-bot/config"

	"github.com/fogleman/gg"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// FontBook 管理常规与粗体 CJK OpenType 字体及其不同字号缓存
type FontBook struct {
	regular *opentype.Font
	bold    *opentype.Font
	mu      sync.Mutex
	cache   map[fontKey]font.Face
}

type fontKey struct {
	bold bool
	size float64
}

// NewFontBook 自动发现并加载常规与粗体中文字体（支持 .ttf / .otf / .ttc）
func NewFontBook(cfg config.ReportConfig) (*FontBook, error) {
	regPath := resolveFontPath(cfg.FontRegular, false)
	if regPath == "" {
		return nil, fmt.Errorf("未找到可用的中文字体，请在 config.toml 的 [report].font_regular 中指定字体路径")
	}
	regFont, err := loadOpenTypeFont(regPath)
	if err != nil {
		return nil, fmt.Errorf("加载常规字体 %s 失败: %w", regPath, err)
	}

	boldPath := resolveFontPath(cfg.FontBold, true)
	boldFont := regFont
	if boldPath != "" && boldPath != regPath {
		if f, err := loadOpenTypeFont(boldPath); err == nil {
			boldFont = f
		}
	}

	return &FontBook{
		regular: regFont,
		bold:    boldFont,
		cache:   make(map[fontKey]font.Face),
	}, nil
}

// Face 获取指定字重与像素字号的 font.Face
func (fb *FontBook) Face(size float64, bold bool) font.Face {
	fb.mu.Lock()
	defer fb.mu.Unlock()

	k := fontKey{bold: bold, size: size}
	if f, ok := fb.cache[k]; ok {
		return f
	}
	src := fb.regular
	if bold && fb.bold != nil {
		src = fb.bold
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		// 极端异常回退常规字库
		face, _ = opentype.NewFace(fb.regular, &opentype.FaceOptions{
			Size:    size,
			DPI:     72,
			Hinting: font.HintingNone,
		})
	}
	fb.cache[k] = face
	return face
}

// Close 释放所有已创建的 font.Face
func (fb *FontBook) Close() {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	for _, f := range fb.cache {
		if f != nil {
			_ = f.Close()
		}
	}
	fb.cache = make(map[fontKey]font.Face)
}

func loadOpenTypeFont(path string) (*opentype.Font, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".ttc" || ext == ".otc" {
		coll, err := opentype.ParseCollection(raw)
		if err != nil {
			return nil, err
		}
		// 优先选择简体中文 SC 子字体（如 Linux NotoSansCJK-Regular.ttc 中 SC 通常在索引 2），其次回退首个支持常用汉字的子字体
		bestIdx := -1
		fallbackIdx := 0
		for i := 0; i < coll.NumFonts(); i++ {
			f, err := coll.Font(i)
			if err != nil {
				continue
			}
			var buf sfnt.Buffer
			if name, err := f.Name(&buf, sfnt.NameIDFamily); err == nil {
				upper := strings.ToUpper(name)
				if strings.Contains(upper, " SC") || strings.Contains(upper, "SIMPLIFIED") || strings.Contains(upper, "YAHEI") || strings.Contains(upper, "DENGXIAN") {
					bestIdx = i
					break
				}
			}
			if idx, err := f.GlyphIndex(&buf, '电'); err == nil && idx != 0 && fallbackIdx == 0 {
				fallbackIdx = i
			}
		}
		if bestIdx < 0 {
			bestIdx = fallbackIdx
		}
		return coll.Font(bestIdx)
	}
	return opentype.Parse(raw)
}

func resolveFontPath(configured string, bold bool) string {
	if strings.TrimSpace(configured) != "" {
		if fileExists(configured) {
			return configured
		}
	}

	var candidates []string
	switch runtime.GOOS {
	case "windows":
		winFonts := filepath.Join(os.Getenv("WINDIR"), "Fonts")
		if winFonts == "Fonts" {
			winFonts = `C:\Windows\Fonts`
		}
		if bold {
			candidates = []string{
				filepath.Join(winFonts, "msyhbd.ttc"),
				filepath.Join(winFonts, "Dengb.ttf"),
				filepath.Join(winFonts, "msyh.ttc"),
				filepath.Join(winFonts, "simhei.ttf"),
			}
		} else {
			candidates = []string{
				filepath.Join(winFonts, "msyh.ttc"),
				filepath.Join(winFonts, "Deng.ttf"),
				filepath.Join(winFonts, "simhei.ttf"),
				filepath.Join(winFonts, "NotoSansSC-VF.ttf"),
			}
		}
	case "darwin":
		if bold {
			candidates = []string{
				"/System/Library/Fonts/PingFang.ttc",
				"/System/Library/Fonts/STHeiti Medium.ttc",
				"/Library/Fonts/Arial Unicode.ttf",
			}
		} else {
			candidates = []string{
				"/System/Library/Fonts/PingFang.ttc",
				"/System/Library/Fonts/STHeiti Light.ttc",
				"/Library/Fonts/Arial Unicode.ttf",
			}
		}
	default: // linux / alpine docker
		if bold {
			candidates = []string{
				"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			}
		} else {
			candidates = []string{
				"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			}
		}
	}

	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// WrapText 按字符宽度精确折行（兼容中英文混排，避免孤立标点居行首）
func WrapText(dc *gg.Context, text string, maxWidth float64) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var lines []string
	paragraphs := strings.Split(text, "\n")
	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		runes := []rune(para)
		var cur []rune
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			next := append(cur, r)
			w, _ := dc.MeasureString(string(next))
			if w > maxWidth && len(cur) > 0 {
				// 尽量避免把完整英文单词/数字从中间截断
				if isASCIIWord(r) && isASCIIWord(cur[len(cur)-1]) {
					split := len(cur) - 1
					for split > 0 && isASCIIWord(cur[split-1]) {
						split--
					}
					if split > 0 && len(cur)-split <= 14 {
						lines = append(lines, strings.TrimSpace(string(cur[:split])))
						cur = append([]rune{}, cur[split:]...)
						cur = append(cur, r)
						continue
					}
				}
				// 避免行首出现常见闭合标点（若标点前紧跟英文/数字单位，将完整 token 一起带到下一行）
				if isClosingPunct(r) && len(cur) > 2 {
					split := len(cur) - 1
					if isASCIIWord(cur[split]) {
						for split > 0 && isASCIIWord(cur[split-1]) {
							split--
						}
						if split == 0 || len(cur)-split > 14 {
							split = len(cur) - 1
						}
					}
					lines = append(lines, strings.TrimSpace(string(cur[:split])))
					cur = append(append([]rune{}, cur[split:]...), r)
					continue
				}
				lines = append(lines, strings.TrimSpace(string(cur)))
				cur = []rune{r}
			} else {
				cur = next
			}
		}
		if len(cur) > 0 {
			lines = append(lines, strings.TrimSpace(string(cur)))
		}
	}
	return lines
}

func isASCIIWord(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '%' || r == '-' || r == '/'
}

func isClosingPunct(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '！', '？', '）', '》', '”', '’', ',', '.', ';', ':', '!', '?', ')':
		return true
	}
	return false
}

// DrawWrappedText 绘制自动换行文本并返回实际占据高度
func DrawWrappedText(dc *gg.Context, text string, x, y, maxWidth, lineHeight float64) float64 {
	lines := WrapText(dc, text, maxWidth)
	for i, line := range lines {
		dc.DrawStringAnchored(line, x, y+float64(i)*lineHeight, 0, 0.85)
	}
	return float64(len(lines)) * lineHeight
}

// MeasureWrappedLines 计算折行后的行数
func MeasureWrappedLines(dc *gg.Context, face font.Face, text string, maxWidth float64) int {
	dc.SetFontFace(face)
	return len(WrapText(dc, text, maxWidth))
}
