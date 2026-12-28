package storage

import (
	"os"
	"path/filepath"
	"runtime"
)

// AppName 是数据目录用的应用名（08 文档第三节）。
const AppName = "SwallowMusic"

// AppDataDir 返回本平台的 SQLite 存放目录（R14）：
//
//	macOS   ~/Library/Application Support/SwallowMusic
//	Windows %APPDATA%\SwallowMusic
//	Linux   ${XDG_DATA_HOME:-~/.local/share}/SwallowMusic
//
// 只算路径、不建目录；Open 负责 MkdirAll。环境变量拿不到时回落到家目录，
// 家目录也没有时回落到当前工作目录，保证总能拿到一个可写的相对路径。
func AppDataDir() string {
	root := systemDataRoot()
	if root == "" {
		root = "."
	}
	return filepath.Join(root, AppName)
}

func systemDataRoot() string {
	switch runtime.GOOS {
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support")
		}
	case "windows":
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return appdata
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "AppData", "Roaming")
		}
	default: // linux 及 BSD 等按 XDG 走
		if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
			return dir
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "share")
		}
	}
	return ""
}
