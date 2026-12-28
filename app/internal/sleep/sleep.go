// Package sleep 睡眠定时（R20，08 §二「睡眠定时」）：预设档位 + 到点动作 + 剩余时间。
package sleep

import (
	"errors"
	"time"
)

// Action 到点动作。
type Action string

const (
	Pause Action = "pause"
	Quit  Action = "quit"
)

// Presets 允许的分钟档位（R20：仅预设，无自定义）。
var Presets = []int{15, 30, 45, 60, 90}

// ErrNotPreset 非预设档位。
var ErrNotPreset = errors.New("sleep: 非预设档位")

// Timer 睡眠定时器。非并发安全，由 UI 单线程驱动。
type Timer struct {
	deadline time.Time
	action   Action
	onFire   func(Action)
	timer    *time.Timer
}

// New 建定时器；onFire 在到点时以动作回调（可为 nil）。
func New(onFire func(Action)) *Timer { return &Timer{onFire: onFire} }

// Set 按预设分钟数启动定时；minutes=0 关闭；非预设返回 ErrNotPreset。
func (t *Timer) Set(minutes int, action Action) error {
	t.Cancel()
	if minutes == 0 {
		return nil
	}
	if !isPreset(minutes) {
		return ErrNotPreset
	}
	return t.setFor(time.Duration(minutes)*time.Minute, action)
}

// setFor 内部：任意时长（便于测试注入短时长）。
func (t *Timer) setFor(d time.Duration, action Action) error {
	t.action = action
	t.deadline = time.Now().Add(d)
	t.timer = time.AfterFunc(d, func() {
		t.deadline = time.Time{}
		t.timer = nil
		if t.onFire != nil {
			t.onFire(t.action)
		}
	})
	return nil
}

// Cancel 取消定时（回到关闭态）。
func (t *Timer) Cancel() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.deadline = time.Time{}
}

// Active 是否已设定且未触发。
func (t *Timer) Active() bool { return !t.deadline.IsZero() }

// Remaining 剩余时间；未设返回 0。
func (t *Timer) Remaining() time.Duration {
	if t.deadline.IsZero() {
		return 0
	}
	if d := time.Until(t.deadline); d > 0 {
		return d
	}
	return 0
}

// Action 当前到点动作。
func (t *Timer) Action() Action { return t.action }

func isPreset(m int) bool {
	for _, p := range Presets {
		if p == m {
			return true
		}
	}
	return false
}
