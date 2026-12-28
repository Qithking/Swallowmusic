// Package system 是「系统集成与托盘」模块（08 系统设计 二节）：
// 菜单栏/托盘图标、mini 面板弹出、托盘菜单与睡眠定时子菜单、
// 媒体键与系统播控（Now Playing / SMTC / MPRIS）、窗口显隐与关闭行为、单实例、
// 「打开方式」路径入队、全局快捷键注册（TrayService / MediaIntegration / HotkeyService / SleepTimer）。
//
// 对应 R11、R12、R15、R16、R17、R18、R20，业务逻辑在 P3-4 实现；
// 首日样张在 app.go 里直接用了 NSGo 的 desktop.NowTray / Panel / RegisterHotKey / SetNowPlaying。
package system
