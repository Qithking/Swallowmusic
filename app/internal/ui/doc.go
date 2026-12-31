// Package ui 是「界面层（NSGo）」模块（08 系统设计 二节）：
// 四区域（播放/列表/歌词/设置小窗）与磁吸布局、播放区与频谱、
// 列表/队列/工具条、歌词区、mini 面板、快捷键录制界面。
//
// 对应 R02、R04、R05、R06、R07、R10、R11、R12、R13、R16、R20。
//
// 本包只依赖 internal/appmodel 与 internal/theme：界面通过 Model 接口读取状态，
// 由 appcore 注入托盘视图与更新弹窗钩子；Build 负责创建全部窗口并返回句柄集合。
package ui
