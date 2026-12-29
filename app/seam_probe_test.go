package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSeamSideProbe(t *testing.T) {
	st := &state{dataDir: t.TempDir()}
	app := nsgotest.StartApp(t, func(cx *core.Scope) { App(cx, st) },
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	win := app.Surface("index:0")
	app.Settle()
	st.setGroups([][]string{{regionNow, regionList, regionLyric}})
	app.Settle()
	v := findID(win, "undock-lyric-seam")
	if v == nil {
		t.Fatal("no lyric seam")
	}
	t.Logf("lyric seam frame: %+v", v.Frame)
}
