<div align="center">
  <img src="assets/swallow_music_icon_1024.png" alt="SwallowMusic" width="128" height="128">
  <h1>SwallowMusic</h1>
  <p>基于 Go + NSGo 的全平台本地音乐播放器 —— 纯 Go、零 ffmpeg、原生窗口与托盘。</p>

  [![Release workflow](https://github.com/Qithking/Swallowmusic/actions/workflows/release.yml/badge.svg)](https://github.com/Qithking/Swallowmusic/actions/workflows/release.yml)
  [![Go Version](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](app/go.mod)
  [![NSGo](https://img.shields.io/badge/UI-NSGo%20v0.7.0-2f6fed)](https://github.com/nsgo-dev/nsgo)
  [![Platforms](https://img.shields.io/badge/Platform-macOS%20·%20Windows%20·%20Linux-lightgrey)](#-编译与运行)
  [![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
  [![Latest](https://img.shields.io/github/v/release/Qithking/Swallowmusic?include_prereleases&label=release)](https://github.com/Qithking/Swallowmusic/releases)
</div>

SwallowMusic 是一款桌面本地音乐播放器：扫描本地文件夹建库、流式解码出音、支持无缝播放与歌词同步，并以极小的 AIMP 风格播放面板 + 可停靠窗口提供日常播放所需的全部控制。全部解码与音频 I/O 由 Go 生态完成，不依赖 ffmpeg，也不捆绑运行时。

## ✨ 功能特性

| 领域 | 能力 |
|---|---|
| 音乐库 | 添加/移除本地文件夹、增量重扫、失效标记、按目录过滤，元数据（标签/封面/时长/格式）全格式解析 |
| 播放控制 | 播放暂停、上下曲、进度条与拖拽 seek、音量滑条（平方听觉曲线）、空态提示 |
| 播放模式 | 顺序 / 列表循环 / 单曲循环 / 随机（随机序不重复） |
| 队列 | 入队、移除、上下移、清空、双击播放、当前项高亮与页签隔离 |
| 音频输出 | 输出设备枚举与切换续播、缓冲帧设置、Gapless 无缝换轨、源码率请求（bit-perfect 口径见下文） |
| 歌词 | 同名 `.lrc` 解析、UTF-8/GBK 编码回退、独立歌词窗与同步滚动 |
| 界面 | 无边框主窗 + 自绘标题栏、封面取色主题、mini 播放面板、窗口磁吸停靠、菜单栏/系统托盘最小化播放 |
| 交互 | 应用内快捷键（默认表 + 自定义录制 + 冲突提示）、媒体键与系统 Now Playing（macOS 通路已完成） |
| 数据 | SQLite 本地持久化：曲库、队列、播放位置、设置、收藏；库损坏自检重建 |
| 体验 | 单实例接管、双击音频文件「打开方式」入队播放、启动续播（±3s）、睡眠定时（预设档位 + 到点行为） |
| 更新 | 设置「关于」页与独立更新弹窗，检查/下载发布产物 |

## 🎧 支持的音频格式

| 容器 / 编码 | 扩展名 | 解码实现 |
|---|---|---|
| MP3 | `.mp3` | saprobe-mp3（纯 Go） |
| AAC / M4A | `.m4a` `.aac` | gen2brain/aac + MP4 demux |
| FLAC | `.flac` | mewkiz/flac |
| ALAC | `.m4a`（ALAC 轨） | saprobe-alac |
| OGG Vorbis | `.ogg` `.oga` | jfreymuth/oggvorbis |
| Opus | `.opus` | go-libopus |
| WAV | `.wav` | 标准库自实现 |
| AIFF / AIF | `.aiff` `.aif` | 自实现解析 |

> 关于 bit-perfect：当前输出走系统共享 Float32 混音通路，按源码率请求输出，但不保证位深逐比特直通；如需严格直通需改用独占设备通路。

## 🖥 环境要求

- Go 1.27 或更新
- 启用 `cgo`（音频输出与部分解码为 C 绑定）：macOS 需 Xcode Command Line Tools，Windows 需 MinGW-w64，Linux 需 gcc 及音频开发库（建议 `libasound2-dev`、`libpulse-dev`）
- [NSGo CLI](https://github.com/nsgo-dev/nsgo)（`nsgo` 命令，用于 dev / build / test）

## 🚀 快速开始

```bash
git clone https://github.com/Qithking/Swallowmusic.git
cd Swallowmusic/app
nsgo dev            # 热重载运行开发实例
```

首次启动后：打开「设置 → 音乐库」添加本地音乐目录，扫描完成后在列表双击即可播放。

## 🔧 编译与打包

```bash
cd app
nsgo build                          # 构建 nsgo.yaml 中配置的全部目标，产物在 dist/
nsgo build -target macos_arm64      # 只构建单个目标（macos_arm64 / macos_x64 / windows_x64 / linux_x64）
```

跨平台一键发布使用仓库脚本（含版本号回写、tag 推送、产物上传）：

```bash
./release.sh        # 交互式菜单：推送分支 / 发布正式版 / 发布测试版
```

发布产物：macOS `.dmg`（arm64 与 x86_64）、Windows `setup.exe`、Linux `.deb` 与 `.AppImage`。

## ✅ 测试

```bash
cd app
go vet ./...
go test ./... -count=1
```

测试覆盖解码、环形缓冲、无缝换轨边界与回滚、持久化拆分、播放模式边界、库扫描与歌词解析，以及基于 `nsgotest` 的界面/交互回归。

## 🌿 分支与发布策略

| 分支 | 角色 | 写入方式 |
|---|---|---|
| `beta` | 日常开发分支 | 本地提交后直接 `git push`（默认目标） |
| `main` | 稳定分支 | 仅由维护者人工快进晋升：`git fetch origin && git push origin beta:main` |

`main` 已启用仓库规则集 `main-stable-protect`（禁止删除、禁止非快进/强推，管理员同样生效），快进推送不受影响。版本由 `app/nsgo.yaml` 的 `version` 决定：

- 正式版：tag `vX.Y.Z` → 触发 GitHub Actions 全平台构建并发布 Release
- 测试版：tag `vX.Y.Z-beta.N` → 发布为预发布（pre-release）版本

## 📁 目录结构

```
.
├── app/                    # Go 模块（module swallowmusic）
│   ├── app.go              # 入口 main()、应用装配、状态信号与业务动作
│   ├── views.go            # 播放面板、列表、进度/音量滑条等主视图
│   ├── views_settings.go / views_lyric.go / views_mini.go / views_update.go
│   ├── theme.go            # 取色主题与样式 token
│   ├── dock.go             # 窗口磁吸停靠
│   ├── nsgo.yaml           # 应用元数据、文件类型注册、构建目标
│   └── internal/
│       ├── audio/          # 解码、环形缓冲、流播放、设备管理
│       ├── player/         # 队列、播放模式、位置与状态持久化服务
│       ├── library/        # 目录扫描、标签/封面探测、歌词解析
│       ├── storage/        # SQLite 仓储与库自检重建
│       ├── settings/       # 设置项读写（键值持久化）
│       ├── hotkey/         # 快捷键表、冲突检测与录制
│       ├── sleep/          # 睡眠定时
│       ├── update/         # 版本检查与更新流程
│       └── system/ theme/ ui/  # 系统集成、主题计算与复用组件
├── assets/                 # 应用图标（SVG + PNG）
├── samples/                # 各格式测试音频
└── .github/workflows/      # 发布工作流（tag 触发，全平台构建）
```

## 🤝 贡献

1. 从 `beta` 分支拉取功能分支，提交遵循 Conventional Commits（如 `feat(app): ...`、`fix(audio): ...`）。
2. 提交前运行 `go vet ./...` 与 `go test ./... -count=1`，为新行为补回归测试。
3. 提 Issue 时请附：系统版本、应用版本（关于页可见）、复现步骤、必现/偶现。

## 📄 许可证与版权

Copyright (C) 2026 Qithking

本项目在 **GNU Affero General Public License v3.0**（SPDX：`AGPL-3.0-or-later`）下发布，完整条款见 [LICENSE](LICENSE)。

```text
SwallowMusic - a cross-platform local music player built with Go and NSGo.
Copyright (C) 2026 Qithking

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/agpl-3.0.html>.
```

使用与再分发要点：

| 场景 | 义务 |
|---|---|
| 内部自用、不分发 | 无额外义务 |
| 分发二进制或修改版（含安装包） | 必须保留版权声明、附 LICENSE，并向接收方提供完整对应源码 |
| 修改后通过网络提供服务（AGPL 特有条款） | 即使未分发二进制，也必须向使用者提供其使用的修改版源码 |
| 闭源商用集成 | AGPL 的传染性使静态/动态链接的私有分发均受限，如需该模式请先与版权方协商另行授权 |

第三方组件各自保留原许可证（NSGo、malgo/miniaudio、dhowden/tag、modernc.org/sqlite 等），其条款见 [app/go.mod](app/go.mod) 所列依赖的上游仓库。

## Acknowledgments

- [NSGo](https://github.com/nsgo-dev/nsgo) — 跨平台原生 UI 框架
- [miniaudio / malgo](https://github.com/gen2brain/malgo) — 音频 I/O
- [dhowden/tag](https://github.com/dhowden/tag) — 音频标签读取
- [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) — 纯 Go SQLite 驱动
