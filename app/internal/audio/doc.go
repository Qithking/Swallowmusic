// Package audio 是「解码与音频输出」模块（08 系统设计 二节）的音频输出侧：
// 输出设备枚举/切换、PCM 环形缓冲与 malgo 设备打开、采样率与缓冲协商、Gapless。
//
// 首日骨架只提供设备枚举（R06/R07 的前置能力验证）。
// 解码（纯 Go 快速路径 + 外部 ffmpeg 子进程）、环形缓冲、bit-perfect 在 P3 补。
package audio
