package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"
)

// Config 全局配置结构
type Config struct {
	Telegram  TelegramConfig  `toml:"telegram"`
	TeslaMate TeslaMateConfig `toml:"teslamate"`
	LLM       LLMConfig       `toml:"llm"`
	Report    ReportConfig    `toml:"report"`
}

// LLMConfig OpenAI 兼容大模型配置（可选，用于生成深度洞察）
type LLMConfig struct {
	APIURL          string `toml:"api_url"`          // OpenAI 兼容接口地址，默认 https://api.openai.com/v1
	APIKey          string `toml:"api_key"`          // API Key（为空时自动降级为本地规则分析）
	Model           string `toml:"model"`            // 模型名称，默认 gpt-6-luna
	ReasoningEffort string `toml:"reasoning_effort"` // 推理强度（gpt-5/gpt-6 生效）：low / medium / high，默认 low
	Timeout         int    `toml:"timeout"`          // 超时秒数，默认 45
	UseProxy        bool   `toml:"use_proxy"`        // 调用 LLM 是否走代理（true 时优先使用 llm.http_proxy，留空则复用 telegram.http_proxy；默认 false 直连）
	HTTPProxy       string `toml:"http_proxy"`       // 可选独立 LLM 代理地址（需配合 use_proxy = true 生效）
}

// ReportConfig 周期报表配置（可选）
type ReportConfig struct {
	FontRegular  string  `toml:"font_regular"`    // 自定义常规中文字体路径（可选，自动检测系统字体）
	FontBold     string  `toml:"font_bold"`       // 自定义粗体中文字体路径（可选）
	FontNum      string  `toml:"font_num"`        // 自定义数字显示字体路径（可选）
	Currency     string  `toml:"currency"`        // 货币符号，默认 ¥
	GasLPer100KM float64 `toml:"gas_l_per_100km"` // 对比油车百公里油耗(L)，默认 8.0
	GasPricePerL float64 `toml:"gas_price_per_l"` // 对比汽油单价，默认 7.5
	CacheDir             string  `toml:"cache_dir"`               // 报表临时缓存目录，默认 /tmp/teslamate-bot-reports（重启清空）
	CacheTTLDays         int     `toml:"cache_ttl_days"`          // 已封存完整周期缓存天数，默认 7 天
	PartialCacheTTLHours int     `toml:"partial_cache_ttl_hours"` // 进行中周期（本周/本月/今年至今）缓存小时数，默认 12 小时
}

// TelegramConfig Telegram Bot配置
type TelegramConfig struct {
	BotToken         string  `toml:"bot_token"`
	WhitelistChatIDs []int64 `toml:"whitelist_chat_ids"`
	APIEndpoint      string  `toml:"api_endpoint"` // 自定义API端点（可选）
	HTTPProxy        string  `toml:"http_proxy"`   // HTTP代理地址（可选）
}

// TeslaMateConfig TeslaMate API配置
type TeslaMateConfig struct {
	APIURL  string            `toml:"api_url"`
	APIKey  string            `toml:"api_key"`
	CarID   int               `toml:"car_id"` // 默认车辆 ID（可选，0 表示无默认）
	Timeout int               `toml:"timeout"`
	Headers map[string]string `toml:"headers"` // 自定义请求头（可选）
}

// LoadConfig 从文件加载配置
func LoadConfig(path string) (*Config, error) {
	var config Config

	// 读取配置文件
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 解析TOML
	if err := toml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 验证必填项
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &config, nil
}

// Validate 验证配置项
func (c *Config) Validate() error {
	if c.Telegram.BotToken == "" {
		return fmt.Errorf("telegram.bot_token 不能为空")
	}
	if len(c.Telegram.WhitelistChatIDs) == 0 {
		return fmt.Errorf("telegram.whitelist_chat_ids 不能为空")
	}
	// api_endpoint、http_proxy 为可选项
	if c.Telegram.HTTPProxy != "" {
		if _, err := url.Parse(c.Telegram.HTTPProxy); err != nil {
			return fmt.Errorf("telegram.http_proxy URL无效: %w", err)
		}
	}
	if c.TeslaMate.APIURL == "" {
		return fmt.Errorf("teslamate.api_url 不能为空")
	}
	// api_key、car_id 可选；car_id 为 0 时首次使用取 API 列表首车
	if c.TeslaMate.Timeout <= 0 {
		c.TeslaMate.Timeout = 30 // 默认30秒
	}
	if c.LLM.APIURL == "" {
		c.LLM.APIURL = "https://api.openai.com/v1"
	}
	if c.LLM.Model == "" {
		c.LLM.Model = "gpt-6-luna"
	}
	if c.LLM.ReasoningEffort == "" {
		c.LLM.ReasoningEffort = "low"
	}
	if c.LLM.Timeout <= 0 {
		c.LLM.Timeout = 45
	}
	if c.LLM.HTTPProxy != "" {
		if _, err := url.Parse(c.LLM.HTTPProxy); err != nil {
			return fmt.Errorf("llm.http_proxy URL无效: %w", err)
		}
	}
	if c.LLM.UseProxy && c.LLM.HTTPProxy == "" && c.Telegram.HTTPProxy != "" {
		c.LLM.HTTPProxy = c.Telegram.HTTPProxy
	}
	if !c.LLM.UseProxy {
		c.LLM.HTTPProxy = ""
	}
	if c.Report.Currency == "" {
		c.Report.Currency = "¥"
	}
	if c.Report.GasLPer100KM <= 0 {
		c.Report.GasLPer100KM = 8.0
	}
	if c.Report.GasPricePerL <= 0 {
		c.Report.GasPricePerL = 7.5
	}
	if c.Report.CacheDir == "" {
		if runtime.GOOS == "windows" {
			c.Report.CacheDir = filepath.Join(os.TempDir(), "teslamate-bot-reports")
		} else {
			c.Report.CacheDir = "/tmp/teslamate-bot-reports"
		}
	}
	if c.Report.CacheTTLDays <= 0 {
		c.Report.CacheTTLDays = 7
	}
	if c.Report.PartialCacheTTLHours <= 0 {
		c.Report.PartialCacheTTLHours = 12
	}
	return nil
}
