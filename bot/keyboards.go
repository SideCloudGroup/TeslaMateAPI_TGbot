package bot

import (
	"fmt"

	"teslamate-bot/models"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// GetMainMenu 获取主菜单键盘
func GetMainMenu(showCarSwitch bool) tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📋 车辆信息", "info"),
			tgbotapi.NewInlineKeyboardButtonData("⚡ 当前状态", "status"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔋 电池健康", "battery"),
			tgbotapi.NewInlineKeyboardButtonData("🔌 最新充电", "charge"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🚗 最近驾驶", "drive"),
			tgbotapi.NewInlineKeyboardButtonData("📊 用车报告", "report_menu"),
		),
	}
	if showCarSwitch {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔄 切换车辆", "cars"),
		))
	}
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

// GetRefreshMenu 获取刷新菜单（带返回按钮）
func GetRefreshMenu(refreshType string) tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔄 刷新", "refresh_"+refreshType),
			tgbotapi.NewInlineKeyboardButtonData("🏠 主菜单", "back_main"),
		),
	)
}

// GetCarSelectMenu 获取车辆选择键盘
func GetCarSelectMenu(cars []models.Car, selectedID int) tgbotapi.InlineKeyboardMarkup {
	var rows [][]tgbotapi.InlineKeyboardButton
	for _, car := range cars {
		label := car.Name
		if car.CarID == selectedID {
			label = "✅ " + label
		}
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(
				label,
				fmt.Sprintf("select_car_%d", car.CarID),
			),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("🏠 主菜单", "back_main"),
	))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}

// GetReportMenu 获取周报/月报/年报选择键盘
func GetReportMenu() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📅 上周周报", "report_last-week"),
			tgbotapi.NewInlineKeyboardButtonData("📅 本周周报", "report_this-week"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📆 上月月报", "report_last-month"),
			tgbotapi.NewInlineKeyboardButtonData("📆 本月月报", "report_this-month"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🏆 年度报告 (3图相册)", "report_yearly"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔍 测试 LLM 连通性", "llm_probe"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🏠 主菜单", "back_main"),
		),
	)
}

// GetReportResultMenu 获取单页报告发送后的键盘（带强制重新生成入口）
func GetReportResultMenu(periodArg string) tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{}
	if periodArg != "" {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("♻️ 重新生成本报告", "report_refresh_"+periodArg),
			tgbotapi.NewInlineKeyboardButtonData("📊 切换周期", "report_menu"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("🏠 主菜单", "back_main"),
	))
	return tgbotapi.NewInlineKeyboardMarkup(rows...)
}
