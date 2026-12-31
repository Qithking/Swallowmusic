// Model 是 ui 包对 appcore 的状态读取 + 交互动作契约（构建界面与响应用户操作所需的最小面）；
// 由 appcore.state 实现，使 ui 不依赖 appcore 的具体类型。
package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"swallowmusic/internal/appmodel"
	"swallowmusic/internal/audio"
	"swallowmusic/internal/hotkey"
	"swallowmusic/internal/library"
	"swallowmusic/internal/player"
	"swallowmusic/internal/settings"
	"swallowmusic/internal/storage"
	"swallowmusic/internal/theme"
	"swallowmusic/internal/update"
	"time"
)

// Model 暴露界面渲染与交互所需的全部状态与动作。
type Model interface {
	Album() *core.Signal[string]
	Artist() *core.Signal[string]
	BitInfo() *core.Signal[string]
	ConfirmClear() *core.Signal[bool]
	Cover() *core.Signal[[]byte]
	DbInfo() *core.Signal[string]
	DevList() *core.Signal[[]audio.Device]
	Devices() *core.Signal[string]
	DockEdges() *core.Signal[map[string]string]
	DockEnabled() *core.Signal[bool]
	DockGroups() *core.Signal[[][]string]
	DropOver() *core.Signal[bool]
	Dropped() *core.Signal[[]string]
	Elapsed() *core.Signal[time.Duration]
	Fav() *core.Signal[bool]
	Folders() *core.Signal[[]storage.Folder]
	Frame() *core.Signal[int]
	HkMsg() *core.Signal[string]
	HkRecording() *core.Signal[string]
	Keys() *hotkey.Service
	LastCmd() *core.Signal[string]
	LibBusy() *core.Signal[string]
	LibView() *core.Signal[string]
	List() *desktop.Window
	ListOpen() *core.Signal[bool]
	Ls() *library.Service
	Lyric() *desktop.Window
	LyricLines() *core.Signal[[]library.LRCLine]
	LyricOpen() *core.Signal[bool]
	LyricRef() core.Ref
	Main() *desktop.Window
	Mini() *desktop.Window
	Mode() *core.Signal[int]
	Msg() *core.Signal[string]
	Muted() *core.Signal[bool]
	Palette() *core.Signal[theme.ColorTokens]
	PinList() *core.Signal[bool]
	PinLyric() *core.Signal[bool]
	PinMain() *core.Signal[bool]
	Playing() *core.Signal[bool]
	Ps() *player.Service
	Query() *core.Signal[string]
	Queue() *core.Signal[[]appmodel.FakeTrack]
	Scope() *core.Scope
	SeamListHover() *core.Signal[bool]
	SeamLyricHover() *core.Signal[bool]
	SearchRef() core.Ref
	SelID() *core.Signal[string]
	SetGroup() *core.Signal[string]
	SetRootRef() core.Ref
	SetSvc() *settings.Service
	Settings() *desktop.Window
	Sort() *core.Signal[storage.Sort]
	SpectrumMode() *core.Signal[string]
	Stream() appmodel.Stream
	Title() *core.Signal[string]
	Total() *core.Signal[time.Duration]
	TrayScroll() *core.Signal[float64]
	TrayText() *core.Signal[string]
	UpdAsset() *core.Signal[*update.Asset]
	UpdBytes() *core.Signal[string]
	UpdErr() *core.Signal[string]
	UpdPhase() *core.Signal[string]
	UpdProg() *core.Signal[int]
	UpdRel() *core.Signal[*update.Release]
	UpdWin() *desktop.Window
	Volume() *core.Signal[int]
	Year() *core.Signal[int]
	Zebra() *core.Signal[bool]
	AddFolderPaths(paths []string)
	ApplyColorPick(on bool)
	ApplyLaunchAtLogin()
	ApplyTrayMode()
	BumpSetRev()
	CancelUpdateIO()
	CfgBool(key string, def bool) bool
	CfgInt(key string, def int) int
	CfgRev()
	CfgString(key string, def string) string
	ClearPreload()
	ClearQueueNow()
	DockMagnetEnabled() bool
	DockMagnetOnUI() bool
	EdgeOf(region string) string
	EnsureGaplessNext()
	HideRegions()
	InstallUpdate()
	IntakeFiles(paths []string)
	Notify(text string)
	PickFolder()
	RebindHotkey(combo string)
	RebuildDBAsync()
	RefreshQueue()
	ReloadFolders()
	RemoveID(id string)
	RescanAll()
	RescanAllAsync()
	ResetSettingsDefaults()
	RunUpdateCheck()
	SaveSetting(key string, v any) bool
	SegSizeOf(region string) core.Point
	SetListOpen(open bool)
	SetSort(column string)
	StartStreamAt(t storage.Track, pos time.Duration)
	StartUpdateDownload()
	SyncFromPlayer()
	TbMoveSel(delta int)
	ToggleCurrentFav()
	ToggleDockRegion(region string)
	ToggleFavID(id string)
	TogglePin(key string)
	UpdateBitInfo(sr int, bits int, ch int)
	LoadDock()
	ApplyDock()
	StartDockWatch()
	ApplyFrame(key string, f desktop.WindowFrame)
	ShowRegions()
	SetPlaying(on bool)
	NextTrack()
	PrevTrack()
	SeekTo(pos time.Duration)
	SeekPos() time.Duration
	SetMode(idx int)
	ToggleMute()
	ToggleLyric(cx *core.Scope)
	SwitchAudioDevice(id string)
	ShowMainMenu(cx *core.Scope, at core.Point)
	PublishNowPlaying(cx *core.Scope)
	CurrentAppVersion() string
	SpecIdx() int
	ThemeIdx() int
	Tokens() theme.ColorTokens
	SearchRefAddr() *core.Ref
	LyricRefAddr() *core.Ref
	SetRootRefPtr() *core.Ref
	MainLayoutSizeDir() (core.Points, core.Points, core.FlexDirection)
	MainBodySizeDir() (core.Points, core.Points, core.FlexDirection)
	ListWindowLayout() (core.Points, core.Points, core.FlexDirection)
	SetTrayView(fn func(cx *core.Scope, m appmodel.TrayModel, kind string) core.Node)
	SetShowUpdate(fn func(auto bool))
}

// touchPalette 让窗口根订阅取色令牌，并在构建期同步运行时 accent。
func touchPalette(st Model) {
	if st.Palette() != nil {
		st.Palette().Get()
		applyPalette(st.Tokens())
	}
}
