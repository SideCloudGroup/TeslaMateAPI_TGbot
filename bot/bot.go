package bot

import (
	"context"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"teslamate-bot/client"
	"teslamate-bot/config"
	"teslamate-bot/render"
	"teslamate-bot/report"
	"teslamate-bot/state"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Bot Telegram Bot结构
type Bot struct {
	api              *tgbotapi.BotAPI
	handler          *Handler
	whitelistChatIDs map[int64]bool
	carState         *state.CarStateStore
	llmCfg           config.LLMConfig
	reportCfg        config.ReportConfig
	reportCache      *report.ReportCache
	reportGate       *report.GenerationGate
}

// NewBot 创建新的Bot实例
func NewBot(token string, whitelistChatIDs []int64, apiEndpoint, httpProxy string, tmClient *client.Client, carState *state.CarStateStore, llmCfg config.LLMConfig, reportCfg config.ReportConfig) (*Bot, error) {
	endpoint := tgbotapi.APIEndpoint
	if apiEndpoint != "" {
		endpoint = apiEndpoint + "/bot%s/%s"
		log.Printf("使用自定义Telegram API: %s", apiEndpoint)
	} else {
		log.Println("使用默认Telegram API")
	}

	httpClient, err := newTelegramHTTPClient(httpProxy)
	if err != nil {
		return nil, err
	}
	if httpProxy != "" {
		log.Printf("使用HTTP代理连接Telegram API: %s", redactProxyURL(httpProxy))
	}

	botAPI, err := tgbotapi.NewBotAPIWithClient(token, endpoint, httpClient)
	if err != nil {
		if apiEndpoint != "" {
			return nil, fmt.Errorf("初始化Telegram Bot失败（自定义API: %s）: %w", apiEndpoint, err)
		}
		return nil, fmt.Errorf("初始化Telegram Bot失败: %w", err)
	}

	whitelist := make(map[int64]bool)
	for _, chatID := range whitelistChatIDs {
		whitelist[chatID] = true
	}

	log.Printf("已授权使用 Bot: %s", botAPI.Self.UserName)

	cacheTTL := time.Duration(reportCfg.CacheTTLDays) * 24 * time.Hour
	if cacheTTL <= 0 {
		cacheTTL = report.DefaultCacheTTL
	}
	partialTTL := time.Duration(reportCfg.PartialCacheTTLHours) * time.Hour
	if partialTTL <= 0 {
		partialTTL = report.DefaultPartialCacheTTL
	}
	reportCache, err := report.NewReportCacheWithOptions(reportCfg.CacheDir, cacheTTL, partialTTL, report.DefaultMaxCacheEntries, true)
	if err != nil {
		log.Printf("初始化报告临时缓存失败（将降级为无缓存模式）: %v", err)
	} else {
		log.Printf("报告临时缓存已就绪 (目录: %s, 完整周期: %d 天, 进行中周期: %d 小时, 重启已清空)",
			reportCache.Dir(), int(reportCache.TTL().Hours()/24), int(reportCache.PartialTTL().Hours()))
	}

	return &Bot{
		api:              botAPI,
		handler:          NewHandler(tmClient),
		whitelistChatIDs: whitelist,
		carState:         carState,
		llmCfg:           llmCfg,
		reportCfg:        reportCfg,
		reportCache:      reportCache,
		reportGate:       &report.GenerationGate{},
	}, nil
}

func newTelegramHTTPClient(proxyURL string) (*http.Client, error) {
	if proxyURL == "" {
		return &http.Client{}, nil
	}

	proxy, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("解析HTTP代理URL失败: %w", err)
	}

	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxy),
		},
	}, nil
}

func redactProxyURL(proxyURL string) string {
	u, err := url.Parse(proxyURL)
	if err != nil {
		return proxyURL
	}
	if u.User != nil {
		u.User = url.UserPassword("***", "***")
	}
	return u.String()
}

// commandRegistrationPlan 返回需要注册的命令清单与目标指令 scope。
// scope 语义见 Telegram Bot API setMyCommands：default 为全局默认；
// all_private_chats / all_group_chats 显式覆盖私聊与群组两类会话的菜单。
// all_chat_administrators 让各会话管理员看到命令菜单（2026-12-21 owner 复决纳入）。
func commandRegistrationPlan() ([]tgbotapi.BotCommand, []tgbotapi.BotCommandScope) {
	commands := []tgbotapi.BotCommand{
		{Command: "start", Description: "开始使用 / 主菜单"},
		{Command: "help", Description: "查看帮助与可用命令"},
		{Command: "cars", Description: "查看并切换车辆"},
		{Command: "info", Description: "车辆信息"},
		{Command: "status", Description: "当前状态"},
		{Command: "battery", Description: "电池健康"},
		{Command: "charge", Description: "最新充电"},
		{Command: "drive", Description: "最近驾驶"},
		{Command: "report", Description: "周报/月报/年报图片"},
		{Command: "version", Description: "查看当前版本与更新"},
	}
	scopes := []tgbotapi.BotCommandScope{
		tgbotapi.NewBotCommandScopeDefault(),
		tgbotapi.NewBotCommandScopeAllPrivateChats(),
		tgbotapi.NewBotCommandScopeAllGroupChats(),
		tgbotapi.NewBotCommandScopeAllChatAdministrators(),
	}
	return commands, scopes
}

func (b *Bot) registerCommands() error {
	commands, scopes := commandRegistrationPlan()
	var failed []string
	for _, scope := range scopes {
		cfg := tgbotapi.NewSetMyCommandsWithScope(scope, commands...)
		if _, err := b.api.Request(cfg); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", scope.Type, err))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("部分指令范围注册失败: %s", strings.Join(failed, "; "))
	}
	return nil
}

// Start 启动Bot
func (b *Bot) Start() error {
	if err := b.registerCommands(); err != nil {
		log.Printf("注册 Telegram 指令失败（不影响运行）: %v", err)
	} else {
		log.Println("已注册 Telegram 指令")
	}
	log.Println("开始接收消息...")

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := b.api.GetUpdatesChan(u)

	for update := range updates {
		if update.Message != nil {
			b.handleMessage(update.Message)
		}

		if update.CallbackQuery != nil {
			b.handleCallbackQuery(update.CallbackQuery)
		}
	}

	return nil
}

func (b *Bot) isAuthorized(chatID int64) bool {
	return b.whitelistChatIDs[chatID]
}

func (b *Bot) resolveCarID(chatID int64) (int, error) {
	if id, ok := b.carState.Get(chatID); ok {
		if err := b.validateCarID(id); err != nil {
			_ = b.carState.Clear(chatID)
			return 0, err
		}
		return id, nil
	}

	defaultID := b.carState.DefaultID()
	if defaultID > 0 {
		if err := b.validateCarID(defaultID); err != nil {
			return 0, err
		}
		return defaultID, nil
	}

	cars, err := b.handler.client.GetCars()
	if err != nil {
		return 0, fmt.Errorf("无可用车辆: %w", err)
	}
	if len(cars) == 0 {
		return 0, fmt.Errorf("无可用车辆")
	}

	if len(cars) == 1 {
		_ = b.carState.Set(chatID, cars[0].CarID)
	}
	return cars[0].CarID, nil
}

func (b *Bot) validateCarID(carID int) error {
	cars, err := b.handler.client.GetCars()
	if err != nil {
		return err
	}
	for _, car := range cars {
		if car.CarID == carID {
			return nil
		}
	}
	return fmt.Errorf("车辆 #%d 不存在，请使用 /cars 重新选择", carID)
}

func (b *Bot) getCarName(carID int) string {
	cars, err := b.handler.client.GetCars()
	if err != nil {
		return fmt.Sprintf("车辆 #%d", carID)
	}
	return b.handler.CarDisplayName(cars, carID)
}

func (b *Bot) showCarSwitch() bool {
	cars, err := b.handler.client.GetCars()
	if err != nil {
		return true
	}
	return len(cars) > 1
}

func (b *Bot) carSelectErrorText() string {
	return "❌ 无法确定当前车辆，请使用 /cars 选择车辆"
}

func (b *Bot) handleMessage(message *tgbotapi.Message) {
	if !b.isAuthorized(message.Chat.ID) {
		log.Printf("未授权访问尝试: ChatID=%d, User=%s", message.Chat.ID, message.From.UserName)
		return
	}

	if message.IsCommand() {
		b.handleCommand(message)
		return
	}
}

func (b *Bot) handleCommand(message *tgbotapi.Message) {
	command := message.Command()
	chatID := message.Chat.ID

	log.Printf("收到命令: %s, ChatID=%d", command, chatID)

	switch command {
	case "start":
		b.sendMainMenu(chatID, 0)

	case "help":
		text := b.handler.HandleHelp()
		msg := tgbotapi.NewMessage(chatID, text)
		b.api.Send(msg)

	case "version":
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		msg := tgbotapi.NewMessage(chatID, b.handler.HandleVersion(ctx))
		b.api.Send(msg)

	case "cars":
		b.sendCars(chatID, 0)

	case "info":
		b.sendInfo(chatID, 0)

	case "status":
		b.sendStatus(chatID, 0)

	case "battery":
		b.sendBattery(chatID, 0)

	case "charge":
		b.sendCharge(chatID, 0)

	case "drive":
		b.sendDrive(chatID, 0)

	case "report":
		periodArg, forceRefresh := parseReportCommandArg(message.CommandArguments())
		if periodArg == "" {
			b.sendReportMenu(chatID, 0)
		} else {
			go b.sendReport(chatID, periodArg, forceRefresh)
		}

	default:
		if b.isGroupChat(message.Chat) {
			return
		}
		msg := tgbotapi.NewMessage(chatID, "❓ 未知命令，请使用 /help 查看可用命令")
		b.api.Send(msg)
	}
}

func (b *Bot) isGroupChat(chat *tgbotapi.Chat) bool {
	return chat.Type == "group" || chat.Type == "supergroup"
}

func (b *Bot) handleCallbackQuery(query *tgbotapi.CallbackQuery) {
	if query.Message == nil || query.Message.Chat == nil {
		_, _ = b.api.Request(tgbotapi.NewCallback(query.ID, "❓ 无法处理该操作"))
		return
	}
	if !b.isAuthorized(query.Message.Chat.ID) {
		return
	}

	data := query.Data
	chatID := query.Message.Chat.ID
	// 照片等媒体消息没有正文，editMessageText 会被 Telegram 拒绝；改为发送新菜单消息。
	messageID := callbackEditMessageID(query.Message)

	log.Printf("收到回调: %s, ChatID=%d", data, chatID)

	switch {
	case strings.HasPrefix(data, "select_car_"):
		carIDStr := strings.TrimPrefix(data, "select_car_")
		carID, err := strconv.Atoi(carIDStr)
		if err != nil {
			callback := tgbotapi.NewCallback(query.ID, "❌ 无效的车辆")
			b.api.Request(callback)
			return
		}
		if err := b.validateCarID(carID); err != nil {
			callback := tgbotapi.NewCallback(query.ID, "❌ 车辆不存在")
			b.api.Request(callback)
			return
		}
		if err := b.carState.Set(chatID, carID); err != nil {
			log.Printf("保存选车状态失败: %v", err)
		}
		carName := b.getCarName(carID)
		callback := tgbotapi.NewCallback(query.ID, fmt.Sprintf("已切换到 %s", carName))
		b.api.Request(callback)
		b.sendMainMenu(chatID, messageID)

	case data == "cars":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendCars(chatID, messageID)

	case data == "info":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendInfo(chatID, messageID)

	case data == "status":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendStatus(chatID, messageID)

	case data == "battery":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendBattery(chatID, messageID)

	case data == "charge":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendCharge(chatID, messageID)

	case data == "drive":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendDrive(chatID, messageID)

	case data == "llm_probe":
		callback := tgbotapi.NewCallback(query.ID, "开始探测 LLM...")
		b.api.Request(callback)
		go b.sendLLMProbe(chatID)

	case data == "report_menu":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendReportMenu(chatID, messageID)

	case strings.HasPrefix(data, "report_refresh_"):
		periodArg := strings.TrimPrefix(data, "report_refresh_")
		callback := tgbotapi.NewCallback(query.ID, "正在强制重新生成报告...")
		b.api.Request(callback)
		go b.sendReport(chatID, periodArg, true)

	case strings.HasPrefix(data, "report_"):
		periodArg := strings.TrimPrefix(data, "report_")
		callback := tgbotapi.NewCallback(query.ID, "正在处理报告请求...")
		b.api.Request(callback)
		go b.sendReport(chatID, periodArg, false)

	case data == "back_main":
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		b.sendMainMenu(chatID, messageID)

	case strings.HasPrefix(data, "refresh_"):
		callback := tgbotapi.NewCallback(query.ID, "")
		b.api.Request(callback)
		refreshType := strings.TrimPrefix(data, "refresh_")
		b.handleRefresh(chatID, messageID, refreshType)

	default:
		b.api.Request(tgbotapi.NewCallback(query.ID, "❓ 未知操作"))
	}
}

func (b *Bot) sendMainMenu(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	carName := ""
	if err == nil {
		carName = b.getCarName(carID)
	}
	text := b.handler.HandleStart(carName)
	menu := GetMainMenu(b.showCarSwitch())
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) sendCars(chatID int64, messageID int) {
	carID, _ := b.resolveCarID(chatID)
	text, cars, err := b.handler.HandleCars(carID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, fmt.Sprintf("❌ 获取车辆列表失败: %v", err), nil)
		return
	}

	if len(cars) == 1 && carID == 0 {
		_ = b.carState.Set(chatID, cars[0].CarID)
		carID = cars[0].CarID
	}

	menu := GetCarSelectMenu(cars, carID)
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) handleRefresh(chatID int64, messageID int, refreshType string) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}

	switch refreshType {
	case "info":
		text, err := b.handler.HandleInfo(carID)
		if err != nil {
			text = fmt.Sprintf("❌ 获取车辆信息失败: %v", err)
		}
		menu := GetRefreshMenu("info")
		b.sendOrEditMessage(chatID, messageID, text, &menu)

	case "status":
		text, err := b.handler.HandleStatus(carID)
		if err != nil {
			text = fmt.Sprintf("❌ 获取车辆状态失败: %s", html.EscapeString(err.Error()))
		}
		menu := GetRefreshMenu("status")
		b.sendOrEditMessageWithParseMode(chatID, messageID, text, &menu, tgbotapi.ModeHTML)

	case "battery":
		text, err := b.handler.HandleBattery(carID)
		if err != nil {
			text = fmt.Sprintf("❌ 获取电池健康度失败: %v", err)
		}
		menu := GetRefreshMenu("battery")
		b.sendOrEditMessage(chatID, messageID, text, &menu)

	case "charge":
		text, err := b.handler.HandleCharge(carID)
		if err != nil {
			text = fmt.Sprintf("❌ 获取充电记录失败: %v", err)
		}
		menu := GetRefreshMenu("charge")
		b.sendOrEditMessage(chatID, messageID, text, &menu)

	case "drive":
		text, err := b.handler.HandleDrive(carID)
		if err != nil {
			text = fmt.Sprintf("❌ 获取驾驶信息失败: %v", err)
		}
		menu := GetRefreshMenu("drive")
		b.sendOrEditMessage(chatID, messageID, text, &menu)
	}
}

func (b *Bot) sendInfo(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}
	text, err := b.handler.HandleInfo(carID)
	if err != nil {
		text = fmt.Sprintf("❌ 获取车辆信息失败: %v", err)
	}
	menu := GetRefreshMenu("info")
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) sendStatus(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}
	text, err := b.handler.HandleStatus(carID)
	if err != nil {
		text = fmt.Sprintf("❌ 获取车辆状态失败: %s", html.EscapeString(err.Error()))
	}
	menu := GetRefreshMenu("status")
	b.sendOrEditMessageWithParseMode(chatID, messageID, text, &menu, tgbotapi.ModeHTML)
}

func (b *Bot) sendBattery(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}
	text, err := b.handler.HandleBattery(carID)
	if err != nil {
		text = fmt.Sprintf("❌ 获取电池健康度失败: %v", err)
	}
	menu := GetRefreshMenu("battery")
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) sendCharge(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}
	text, err := b.handler.HandleCharge(carID)
	if err != nil {
		text = fmt.Sprintf("❌ 获取充电记录失败: %v", err)
	}
	menu := GetRefreshMenu("charge")
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) sendDrive(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, messageID, b.carSelectErrorText(), nil)
		return
	}
	text, err := b.handler.HandleDrive(carID)
	if err != nil {
		text = fmt.Sprintf("❌ 获取驾驶信息失败: %v", err)
	}
	menu := GetRefreshMenu("drive")
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func parseReportCommandArg(raw string) (periodArg string, forceRefresh bool) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", false
	}
	first := strings.ToLower(fields[0])
	switch first {
	case "refresh", "force", "-f", "--force", "刷新":
		forceRefresh = true
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return "", forceRefresh
	}
	return fields[0], forceRefresh
}

func (b *Bot) sendReportMenu(chatID int64, messageID int) {
	carID, err := b.resolveCarID(chatID)
	carName := ""
	if err == nil {
		carName = b.getCarName(carID)
	}
	text := "📊 用车周期报告（纯矢量高清出图 + AI 深度洞察）\n"
	if carName != "" {
		text += fmt.Sprintf("当前车辆：%s\n", carName)
	}
	text += "\n请选择要生成的报告周期，或发送 /report 2026-11、/report refresh yearly 强制刷新："
	menu := GetReportMenu()
	b.sendOrEditMessage(chatID, messageID, text, &menu)
}

func (b *Bot) sendReport(chatID int64, periodArg string, forceRefresh bool) {
	carID, err := b.resolveCarID(chatID)
	if err != nil {
		b.sendOrEditMessage(chatID, 0, b.carSelectErrorText(), nil)
		return
	}

	loc := report.LocalLocation()
	win, err := report.ParsePeriodArg(periodArg, time.Now(), loc)
	if err != nil {
		b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ %v", err), nil)
		return
	}

	cacheKey := report.CacheKey(carID, win)

	// 1. 非强制刷新时优先命中 /tmp 缓存（完整周期 7 天 / 进行中周期 12 小时，不占并发锁）
	if !forceRefresh {
		if cached, ok := b.reportCache.Get(cacheKey); ok {
			log.Printf("命中报告缓存: key=%s, 生成于=%s", cacheKey, cached.CreatedAt.In(loc).Format("2006-01-02 15:04"))
			_, _ = b.api.Request(tgbotapi.NewChatAction(chatID, tgbotapi.ChatUploadPhoto))
			cachedCaption := fmt.Sprintf("%s\n🗂 来自缓存 · 生成于 %s", cached.Caption, cached.CreatedAt.In(loc).Format("01-02 15:04"))
			newFileIDs, err := b.deliverReportPages(chatID, periodArg, cachedCaption, cached.Pages)
			if err != nil {
				b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ 发送缓存报告失败: %v", err), nil)
				return
			}
			if len(newFileIDs) > 0 {
				_ = b.reportCache.UpdateFileIDs(cacheKey, newFileIDs)
			}
			return
		}
	}

	// 2. 全局并发锁：同一时间全 Bot 仅允许生成一份报告（不管周报/月报/年报跨度）
	release, busyDesc, acquired := b.reportGate.TryAcquire(win.Title)
	if !acquired {
		b.sendOrEditMessage(chatID, 0, fmt.Sprintf("⏳ 当前正在生成「%s」，请等待完成后再试（同时仅支持生成一份报告）", busyDesc), nil)
		return
	}
	defer release()

	// 拿到锁后二次检查缓存，避免刚好前一个请求刚写完同一份报告
	if !forceRefresh {
		if cached, ok := b.reportCache.Get(cacheKey); ok {
			log.Printf("二次检查命中报告缓存: key=%s", cacheKey)
			_, _ = b.api.Request(tgbotapi.NewChatAction(chatID, tgbotapi.ChatUploadPhoto))
			cachedCaption := fmt.Sprintf("%s\n🗂 来自缓存 · 生成于 %s", cached.Caption, cached.CreatedAt.In(loc).Format("01-02 15:04"))
			newFileIDs, err := b.deliverReportPages(chatID, periodArg, cachedCaption, cached.Pages)
			if err != nil {
				b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ 发送缓存报告失败: %v", err), nil)
				return
			}
			if len(newFileIDs) > 0 {
				_ = b.reportCache.UpdateFileIDs(cacheKey, newFileIDs)
			}
			return
		}
	}

	placeholder, _ := b.api.Send(tgbotapi.NewMessage(chatID, fmt.Sprintf("⏳ 正在汇总数据并生成「%s」图片，请稍候...", win.Title)))
	_, _ = b.api.Request(tgbotapi.NewChatAction(chatID, tgbotapi.ChatUploadPhoto))

	cleanupPlaceholder := func() {
		if placeholder.MessageID > 0 {
			_, _ = b.api.Request(tgbotapi.NewDeleteMessage(chatID, placeholder.MessageID))
		}
	}

	data, err := report.BuildReportData(b.handler.client, carID, win, b.reportCfg, loc)
	if err != nil {
		cleanupPlaceholder()
		b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ 汇总报表数据失败: %v", err), nil)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(b.llmCfg.Timeout)*time.Second)
	insight, llmErr := report.GenerateInsight(ctx, b.llmCfg, data)
	cancel()
	if llmErr != nil {
		log.Printf("报表 LLM 洞察降级（本次不写入缓存）: %v", llmErr)
	}
	data.Insight = insight

	pages, err := render.RenderReport(data, b.reportCfg)
	if err != nil {
		cleanupPlaceholder()
		b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ 渲染报表图片失败: %v", err), nil)
		return
	}

	var mainCaption string
	if len(pages) == 1 {
		mainCaption = fmt.Sprintf("📊 %s\n「%s」— %s", pages[0].Caption, data.Insight.PersonaTitle, data.Insight.Headline)
	} else {
		mainCaption = fmt.Sprintf("🏆 %s · %s\n「%s」— %s", data.Car.Name, win.Title, data.Insight.PersonaTitle, data.Insight.Headline)
	}
	if llmErr != nil {
		mainCaption += "\n⚠️ AI 洞察调用失败，已降级为本地规则分析（本次未缓存）"
	}
	mainCaption += "\n" + formatLLMTimingLine(data.Timings)

	cachedPages := make([]report.CachedPage, 0, len(pages))
	for _, p := range pages {
		cachedPages = append(cachedPages, report.CachedPage{
			Filename: p.Filename,
			Caption:  p.Caption,
			Width:    p.Width,
			Height:   p.Height,
			PNG:      p.PNG,
		})
	}

	// 仅非异常降级时写入 /tmp 缓存，防止 LLM 偶发报错污染长期缓存
	if llmErr == nil {
		if err := b.reportCache.Put(cacheKey, mainCaption, win.IsPartial, cachedPages); err != nil {
			log.Printf("写入报告临时缓存失败（不影响发送）: %v", err)
		}
	}

	fileIDs, err := b.deliverReportPages(chatID, periodArg, mainCaption, cachedPages)
	if err != nil {
		cleanupPlaceholder()
		b.sendOrEditMessage(chatID, 0, fmt.Sprintf("❌ 发送报告图片失败: %v", err), nil)
		return
	}
	if llmErr == nil && len(fileIDs) > 0 {
		_ = b.reportCache.UpdateFileIDs(cacheKey, fileIDs)
	}
	cleanupPlaceholder()
}

// deliverReportPages 发送单图或相册；若所有页均有缓存 FileID 则优先零上传秒发，失败时自动回退 PNG 上传并返回新 FileID
func (b *Bot) deliverReportPages(chatID int64, periodArg, mainCaption string, pages []report.CachedPage) ([]string, error) {
	allHaveFileID := len(pages) > 0
	for _, p := range pages {
		if p.FileID == "" {
			allHaveFileID = false
			break
		}
	}

	if allHaveFileID {
		if err := b.sendReportByFileID(chatID, periodArg, mainCaption, pages); err == nil {
			return nil, nil
		} else {
			log.Printf("使用缓存 FileID 发送失败，自动回退 PNG 上传: %v", err)
		}
	}

	return b.sendReportByPNGBytes(chatID, periodArg, mainCaption, pages)
}

func (b *Bot) sendReportByFileID(chatID int64, periodArg, mainCaption string, pages []report.CachedPage) error {
	if len(pages) == 1 {
		photo := tgbotapi.NewPhoto(chatID, tgbotapi.FileID(pages[0].FileID))
		photo.Caption = mainCaption
		photo.ReplyMarkup = GetReportResultMenu(periodArg)
		_, err := b.api.Send(photo)
		return err
	}

	media := make([]interface{}, 0, len(pages))
	for i, p := range pages {
		item := tgbotapi.NewInputMediaPhoto(tgbotapi.FileID(p.FileID))
		if i == 0 {
			item.Caption = mainCaption
		}
		media = append(media, item)
	}
	_, err := b.api.SendMediaGroup(tgbotapi.NewMediaGroup(chatID, media))
	return err
}

func (b *Bot) sendReportByPNGBytes(chatID int64, periodArg, mainCaption string, pages []report.CachedPage) ([]string, error) {
	if len(pages) == 1 {
		p := pages[0]
		photo := tgbotapi.NewPhoto(chatID, tgbotapi.FileBytes{Name: p.Filename, Bytes: p.PNG})
		photo.Caption = mainCaption
		photo.ReplyMarkup = GetReportResultMenu(periodArg)
		msg, err := b.api.Send(photo)
		if err != nil {
			return nil, err
		}
		if fid := largestPhotoFileID(msg); fid != "" {
			return []string{fid}, nil
		}
		return nil, nil
	}

	// 多页年报：使用 Telegram MediaGroup 相册发送
	media := make([]interface{}, 0, len(pages))
	for i, p := range pages {
		item := tgbotapi.NewInputMediaPhoto(tgbotapi.FileBytes{Name: p.Filename, Bytes: p.PNG})
		if i == 0 {
			item.Caption = mainCaption
		}
		media = append(media, item)
	}
	msgs, err := b.api.SendMediaGroup(tgbotapi.NewMediaGroup(chatID, media))
	if err != nil {
		return nil, err
	}
	if len(msgs) != len(pages) {
		return nil, nil
	}
	fileIDs := make([]string, len(msgs))
	for i, m := range msgs {
		fileIDs[i] = largestPhotoFileID(m)
	}
	return fileIDs, nil
}

func largestPhotoFileID(msg tgbotapi.Message) string {
	if len(msg.Photo) == 0 {
		return ""
	}
	return msg.Photo[len(msg.Photo)-1].FileID
}

func (b *Bot) sendOrEditMessage(chatID int64, messageID int, text string, menu *tgbotapi.InlineKeyboardMarkup) {
	b.sendOrEditMessageWithParseMode(chatID, messageID, text, menu, "")
}

func (b *Bot) sendOrEditMessageWithParseMode(chatID int64, messageID int, text string, menu *tgbotapi.InlineKeyboardMarkup, parseMode string) {
	if messageID > 0 {
		edit := tgbotapi.NewEditMessageText(chatID, messageID, text)
		edit.ReplyMarkup = menu
		if parseMode != "" {
			edit.ParseMode = parseMode
		}
		_, err := b.api.Send(edit)
		if err == nil {
			return
		}
		if !isEditMessageTextRejected(err) {
			log.Printf("编辑消息失败: %v", err)
			return
		}
		log.Printf("无法编辑原消息（将改为发送新消息）: %v", err)
	}

	msg := tgbotapi.NewMessage(chatID, text)
	if menu != nil {
		msg.ReplyMarkup = *menu
	}
	if parseMode != "" {
		msg.ParseMode = parseMode
	}
	if _, err := b.api.Send(msg); err != nil {
		log.Printf("发送消息失败: %v", err)
	}
}

// canEditMessageText 判断能否用 editMessageText 原地改写该消息。
// 照片/视频等媒体消息只有 caption，没有 text，Telegram 会拒绝 editMessageText。
func canEditMessageText(msg *tgbotapi.Message) bool {
	return msg != nil && strings.TrimSpace(msg.Text) != ""
}

// callbackEditMessageID 返回可用于原地编辑的 messageID；媒体消息返回 0，迫使调用方发送新消息。
func callbackEditMessageID(msg *tgbotapi.Message) int {
	if !canEditMessageText(msg) {
		return 0
	}
	return msg.MessageID
}

func isEditMessageTextRejected(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	if strings.Contains(s, "message is not modified") {
		return false
	}
	return strings.Contains(s, "there is no text in the message to edit") ||
		strings.Contains(s, "message can't be edited") ||
		strings.Contains(s, "message to edit not found")
}
