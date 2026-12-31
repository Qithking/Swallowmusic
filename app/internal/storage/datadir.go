package storage

import (
	"os"
	"path/filepath"
	"runtime"
)

// AppName 是数据目录用的应用名（08 文档第三节）。
const AppName = "SwallowMusic"

// AppDataDir 返回本平台 SQLite 存放目录（R14）：macOS ~/Library/Application Support/SwallowMusic、Windows %APPDATA%\SwallowMusic、Linux ${XDG_DATA_HOME:-~/.local/share}/SwallowMusic；只算路径不建目录，环境变量缺失时依次回落家目录与当前目录。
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
