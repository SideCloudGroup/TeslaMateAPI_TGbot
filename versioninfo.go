// Package versioninfo 提供项目根目录 VERSION 持久化文件的编译期内嵌读取。
//
// ⚠️ 约定：每次创建新 tag / 发布时，必须同步更新仓库根目录 VERSION 文件中的
// 版本号为新 tag 名并一起提交（人类与 agent 均须遵守），否则 /version 的
// “本地版本 vs 远端最新 tag”对比会误报。
package versioninfo

import _ "embed"

//go:embed VERSION
var raw string

// Raw 返回 VERSION 文件原始内容（含注释行）
func Raw() string { return raw }
