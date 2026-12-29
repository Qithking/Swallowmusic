package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 键盘 seek 回归（R16）：方向键按 NSGo 规范键名 right/left 绑定，基于流位置 ±5s。
func TestKeySeek(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	fs := &fakeStream{pos: 10 * time.Second}
	st.stream = fs
	st.total.Set(60 * time.Second)
	app.Key("right")
	app.Settle()
	t.Logf("right 后 stream.pos=%v", fs.pos)
	if fs.pos < 14*time.Second {
		t.Fatalf("right 未生效（红）pos=%v", fs.pos)
	}
	app.Key("left")
	app.Settle()
	t.Logf("left 后 stream.pos=%v", fs.pos)
	if fs.pos > 11*time.Second {
		t.Fatalf("left 未生效（红）pos=%v", fs.pos)
	}
}
