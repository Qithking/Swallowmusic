package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// [DIAG-k] 键盘 seek 循环：arrowright/left 应基于流位置 ±（app.OnKey 注册名验证）。
func TestDiagKeySeek(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Settle()
	fs := &fakeStream{pos: 10 * time.Second}
	st.stream = fs
	st.total.Set(60 * time.Second)
	app.Key("arrowright")
	app.Settle()
	t.Logf("[DIAG-k] arrowright 后 stream.pos=%v", fs.pos)
	if fs.pos < 14*time.Second {
		t.Fatalf("[DIAG-k] arrowright 未生效（红）pos=%v", fs.pos)
	}
	app.Key("arrowleft")
	app.Settle()
	t.Logf("[DIAG-k] arrowleft 后 stream.pos=%v", fs.pos)
	if fs.pos > 11*time.Second {
		t.Fatalf("[DIAG-k] arrowleft 未生效（红）pos=%v", fs.pos)
	}
}
