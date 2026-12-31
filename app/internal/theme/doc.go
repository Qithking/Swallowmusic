// Package theme 是「封面取色与主题」模块（08 系统设计 二节）：
// 封面解码、64px 降采样 + MMCQ 中位切分取色、主题令牌（accent/hi/deep/渐变）；
// 取色缓存读写在 internal/storage 的 ColorCacheRepo。
//
// 对应 R02、R09、R13、R14；app/theme.go 持有静态基线令牌，运行时由取色结果热替换。
package theme
