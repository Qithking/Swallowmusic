// Package player 是「播放控制与队列」模块（08 系统设计 二节）：
// 队列增删移/清空/排序、四种播放模式与随机序、播放/暂停/停止/上下曲、
// 进度 seek、音量/静音、空态、启动续播（PlayerService）。
//
// 对应 R03、R04、R05、R18、R19，业务逻辑在 P3-4 实现；本包目前只有包声明占位。
// 状态变更经 internal/storage 的 queue_items / play_state 落库。
package player
