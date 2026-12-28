package sleep

import (
	"testing"
	"time"
)

func TestSetPreset(t *testing.T) {
	var fired Action
	tm := New(func(a Action) { fired = a })
	if err := tm.Set(30, Pause); err != nil {
		t.Fatal(err)
	}
	if !tm.Active() || tm.Remaining() <= 0 || tm.Remaining() > 30*time.Minute {
		t.Errorf("Active/Remaining 异常: %v", tm.Remaining())
	}
	if err := tm.Set(0, Pause); err != nil {
		t.Fatal(err)
	}
	if tm.Active() {
		t.Error("Set(0) 应关闭")
	}
	_ = fired
}

func TestRejectNonPreset(t *testing.T) {
	tm := New(nil)
	if err := tm.Set(7, Pause); err != ErrNotPreset {
		t.Errorf("非预设应 ErrNotPreset，得 %v", err)
	}
	if tm.Active() {
		t.Error("拒绝后不应激活")
	}
}

func TestFire(t *testing.T) {
	done := make(chan Action, 1)
	tm := New(func(a Action) { done <- a })
	if err := tm.setFor(20*time.Millisecond, Quit); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-done:
		if a != Quit {
			t.Errorf("到点动作=%v want quit", a)
		}
	case <-time.After(time.Second):
		t.Fatal("未在预期时间内触发")
	}
	if tm.Active() {
		t.Error("触发后应回到非激活")
	}
}

func TestCancelStopsFire(t *testing.T) {
	done := make(chan Action, 1)
	tm := New(func(a Action) { done <- a })
	_ = tm.setFor(30*time.Millisecond, Pause)
	tm.Cancel()
	select {
	case <-done:
		t.Fatal("取消后不应触发")
	case <-time.After(120 * time.Millisecond):
	}
}
