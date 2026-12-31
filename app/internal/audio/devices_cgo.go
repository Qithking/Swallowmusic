//go:build cgo

package audio

import "github.com/gen2brain/malgo"

// EnumerateDevices 用 malgo（cgo 绑定）枚举输出设备；仅 cgo 构建存在（go build/test），nsgo dev/build 三端 CGO_ENABLED=0 时由 devices_nocgo.go 提供同名函数走 NSGo purego 枚举。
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
