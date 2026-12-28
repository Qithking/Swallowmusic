package audio

import (
	"errors"

	nsgoaudio "github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
)

// ErrBackendUnavailable 表示这条枚举路径在当前构建里不可用：
// nsgo build / nsgo dev 对 macOS、Windows、Linux 一律 CGO_ENABLED=0，
// 而 malgo 是 cgo 绑定（没有纯 Go 回退），所以打包版里 EnumerateDevices 必然返回它。
// 请改用 Devices(cx)——它走 NSGo 自带的 purego 枚举（macOS CoreAudio），打包版可用。
var ErrBackendUnavailable = errors.New("audio: 当前构建禁用了 cgo，malgo 设备枚举不可用（请用 Devices(cx) 的 NSGo 路径）")

// Device 是一个系统音频输出设备（R06/R07 设备切换的入参）。
type Device struct {
	ID      string
	Name    string
	Default bool
}

// Devices 在应用作用域里枚举输出设备，纯 Go（NSGo/purego）路径，三端打包版均可用。
// 平台不支持枚举时返回空切片。
func Devices(cx *core.Scope) []Device {
	list := nsgoaudio.OutputDevices(cx)
	out := make([]Device, 0, len(list))
	for _, d := range list {
		out = append(out, Device{ID: d.ID, Name: d.Name, Default: d.Default})
	}
	return out
}

// Switch 切换输出设备（R07 ③）；id 空表示系统默认。
func Switch(cx *core.Scope, id string) error {
	if id == "" {
		return nil
	}
	return nsgoaudio.SetOutputDevice(cx, id)
}

// OnChange 监听输出设备变化（拔出回退，R07 ②）；回调在引擎线程。
func OnChange(cx *core.Scope, fn func([]Device)) {
	nsgoaudio.OnOutputDevicesChange(cx, func(list []nsgoaudio.OutputDevice) {
		out := make([]Device, 0, len(list))
		for _, d := range list {
			out = append(out, Device{ID: d.ID, Name: d.Name, Default: d.Default})
		}
		fn(out)
	})
}
