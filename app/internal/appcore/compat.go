// compat.go 保留 core 内部沿用的历史小写命名，统一转发到 appmodel。
package appcore

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"swallowmusic/internal/appmodel"
	"swallowmusic/internal/storage"
)

// 常量别名（原散落在 state.go/dock.go/tray_media.go/updater.go）。
const (
	mainW           = appmodel.MainW
	mainH           = appmodel.MainH
	lyricW          = appmodel.LyricW
	lyricH          = appmodel.LyricH
	fakeTotal       = appmodel.FakeTotal
	regionNow       = appmodel.RegionNow
	regionList      = appmodel.RegionList
	regionLyric     = appmodel.RegionLyric
	titleBarH       = appmodel.TitleBarH
	soloNowH        = appmodel.SoloNowH
	soloListH       = appmodel.SoloListH
	dockedWideW     = appmodel.DockedWideW
	snapDist        = appmodel.SnapDist
	snapOverlap     = appmodel.SnapOverlap
	detachSafeGap   = appmodel.DetachSafeGap
	dockGap         = appmodel.DockGap
	trayTextWin     = appmodel.TrayTextWin
	trayTextPad     = appmodel.TrayTextPad
	trayTextGap     = appmodel.TrayTextGap
	trayScrollSpeed = appmodel.TrayScrollSpeed
	modeShuffle     = appmodel.ModeShuffle
	updateRepo      = appmodel.UpdateRepo
)

// 主题色兼容层：测试断言引用（运行时 accent 由 applyTokens 同步）。
const cListSel = 0xDCE6F5

var cAccent = uint32(0x2F9E8F)

func colAccentSoft() core.Color   { return core.RGBA(cAccent, 0.22) }
func colAccentSoft12() core.Color { return core.RGBA(cAccent, 0.12) }

type fakeTrack = appmodel.FakeTrack

var (
	queueTracks = appmodel.QueueTracks
	fakeModes   = appmodel.FakeModes
)

func inLyricListGroup(groups [][]string) bool           { return appmodel.InLyricListGroup(groups) }
func edgeAllowed(region, edge string) bool              { return appmodel.EdgeAllowed(region, edge) }
func oppositeEdge(edge string) string                   { return appmodel.OppositeEdge(edge) }
func inMainGroup(groups [][]string, region string) bool { return appmodel.InMainGroup(groups, region) }
func viewTrack(t storage.Track, current, fav bool) fakeTrack {
	return appmodel.ViewTrack(t, current, fav)
}
func clockText(d time.Duration) string { return appmodel.ClockText(d) }
func joinSize(aw, ah, bw, bh core.Points, edge string) (core.Points, core.Points, core.FlexDirection) {
	return appmodel.JoinSize(aw, ah, bw, bh, edge)
}
func rowTitle(t fakeTrack) string { return appmodel.RowTitle(t) }
