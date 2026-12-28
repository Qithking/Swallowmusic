//go:build cgo

package audio

import "github.com/gen2brain/malgo"

// EnumerateDevices 用 malgo（miniaudio cgo 绑定）枚举系统输出设备，返回设备名。
//
// 只在 cgo 可用的构建里存在：`go build ./...`、`go test ./...` 走这条路，
// 而 nsgo dev / nsgo build 对三端一律 CGO_ENABLED=0，那里由 devices_nocgo.go
// 提供同名函数并回落到 NSGo 自己的 purego 枚举。真正的音频输出（R06/R07）
// 在 P3 决策走哪条后端，骨架阶段两条路都留通。
func EnumerateDevices() ([]string, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = ctx.Uninit()
		ctx.Free()
	}()

	infos, err := ctx.Devices(malgo.Playback)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(infos))
	for i := range infos {
		names = append(names, infos[i].Name())
	}
	return names, nil
}
