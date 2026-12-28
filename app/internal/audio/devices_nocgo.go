//go:build !cgo

package audio

// EnumerateDevices 在关闭 cgo 的构建（nsgo dev / nsgo build 的三端目标）里不可用：
// malgo 是 cgo 绑定，没有纯 Go 回退。返回 ErrBackendUnavailable，
// 调用方改用 Devices(cx) 的 NSGo/purego 枚举路径。
func EnumerateDevices() ([]string, error) {
	return nil, ErrBackendUnavailable
}
