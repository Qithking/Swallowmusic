// api.go 给 ui 包暴露的视图接口实现：字段访问器 + 方法包装（内部命名保持不变）。
package appcore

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

func (st *state) Album() *core.Signal[string]                      { return st.album }
func (st *state) Artist() *core.Signal[string]                     { return st.artist }
func (st *state) BitInfo() *core.Signal[string]                    { return st.bitInfo }
func (st *state) ConfirmClear() *core.Signal[bool]                 { return st.confirmClear }
func (st *state) Cover() *core.Signal[[]byte]                      { return st.cover }
func (st *state) DbInfo() *core.Signal[string]                     { return st.dbInfo }
func (st *state) DevList() *core.Signal[[]audio.Device]            { return st.devList }
func (st *state) Devices() *core.Signal[string]                    { return st.devices }
func (st *state) DockEdges() *core.Signal[map[string]string]       { return st.dockEdges }
func (st *state) DockEnabled() *core.Signal[bool]                  { return st.dockEnabled }
func (st *state) DockGroups() *core.Signal[[][]string]             { return st.dockGroups }
func (st *state) DropOver() *core.Signal[bool]                     { return st.dropOver }
func (st *state) Dropped() *core.Signal[[]string]                  { return st.dropped }
func (st *state) Elapsed() *core.Signal[time.Duration]             { return st.elapsed }
func (st *state) Fav() *core.Signal[bool]                          { return st.fav }
func (st *state) Folders() *core.Signal[[]storage.Folder]          { return st.folders }
func (st *state) Frame() *core.Signal[int]                         { return st.frame }
func (st *state) HkMsg() *core.Signal[string]                      { return st.hkMsg }
func (st *state) HkRecording() *core.Signal[string]                { return st.hkRecording }
func (st *state) Keys() *hotkey.Service                            { return st.keys }
func (st *state) LastCmd() *core.Signal[string]                    { return st.lastCmd }
func (st *state) LibBusy() *core.Signal[string]                    { return st.libBusy }
func (st *state) LibView() *core.Signal[string]                    { return st.libView }
func (st *state) List() *desktop.Window                            { return st.list }
func (st *state) ListOpen() *core.Signal[bool]                     { return st.listOpen }
func (st *state) Ls() *library.Service                             { return st.ls }
func (st *state) Lyric() *desktop.Window                           { return st.lyric }
func (st *state) LyricLines() *core.Signal[[]library.LRCLine]      { return st.lyricLines }
func (st *state) LyricOpen() *core.Signal[bool]                    { return st.lyricOpen }
func (st *state) LyricRef() core.Ref                               { return st.lyricRef }
func (st *state) Main() *desktop.Window                            { return st.main }
func (st *state) Mini() *desktop.Window                            { return st.mini }
func (st *state) Mode() *core.Signal[int]                          { return st.mode }
func (st *state) Msg() *core.Signal[string]                        { return st.msg }
func (st *state) Muted() *core.Signal[bool]                        { return st.muted }
func (st *state) Palette() *core.Signal[theme.ColorTokens]         { return st.palette }
func (st *state) PinList() *core.Signal[bool]                      { return st.pinList }
func (st *state) PinLyric() *core.Signal[bool]                     { return st.pinLyric }
func (st *state) PinMain() *core.Signal[bool]                      { return st.pinMain }
func (st *state) Playing() *core.Signal[bool]                      { return st.playing }
func (st *state) Ps() *player.Service                              { return st.ps }
func (st *state) Query() *core.Signal[string]                      { return st.query }
func (st *state) Queue() *core.Signal[[]fakeTrack]                 { return st.queue }
func (st *state) Scope() *core.Scope                               { return st.scope }
func (st *state) SeamListHover() *core.Signal[bool]                { return st.seamListHover }
func (st *state) SeamLyricHover() *core.Signal[bool]               { return st.seamLyricHover }
func (st *state) SearchRef() core.Ref                              { return st.searchRef }
func (st *state) SelID() *core.Signal[string]                      { return st.selID }
func (st *state) SetGroup() *core.Signal[string]                   { return st.setGroup }
func (st *state) SetRootRef() core.Ref                             { return st.setRootRef }
func (st *state) SetSvc() *settings.Service                        { return st.setSvc }
func (st *state) Settings() *desktop.Window                        { return st.settings }
func (st *state) Sort() *core.Signal[storage.Sort]                 { return st.sort }
func (st *state) SpectrumMode() *core.Signal[string]               { return st.spectrumMode }
func (st *state) Stream() appmodel.Stream                          { return st.stream }
func (st *state) Title() *core.Signal[string]                      { return st.title }
func (st *state) Total() *core.Signal[time.Duration]               { return st.total }
func (st *state) TrayScroll() *core.Signal[float64]                { return st.trayScroll }
func (st *state) TrayText() *core.Signal[string]                   { return st.trayText }
func (st *state) UpdAsset() *core.Signal[*update.Asset]            { return st.updAsset }
func (st *state) UpdBytes() *core.Signal[string]                   { return st.updBytes }
func (st *state) UpdErr() *core.Signal[string]                     { return st.updErr }
func (st *state) UpdPhase() *core.Signal[string]                   { return st.updPhase }
func (st *state) UpdProg() *core.Signal[int]                       { return st.updProg }
func (st *state) UpdRel() *core.Signal[*update.Release]            { return st.updRel }
func (st *state) UpdWin() *desktop.Window                          { return st.updWin }
func (st *state) Volume() *core.Signal[int]                        { return st.volume }
func (st *state) Year() *core.Signal[int]                          { return st.year }
func (st *state) Zebra() *core.Signal[bool]                        { return st.zebra }
func (st *state) AddFolderPaths(paths []string)                    { st.addFolderPaths(paths) }
func (st *state) ApplyColorPick(on bool)                           { st.applyColorPick(on) }
func (st *state) ApplyLaunchAtLogin()                              { st.applyLaunchAtLogin() }
func (st *state) ApplyTrayMode()                                   { st.applyTrayMode() }
func (st *state) BumpSetRev()                                      { st.bumpSetRev() }
func (st *state) CancelUpdateIO()                                  { st.cancelUpdateIO() }
func (st *state) CfgBool(key string, def bool) bool                { return st.cfgBool(key, def) }
func (st *state) CfgInt(key string, def int) int                   { return st.cfgInt(key, def) }
func (st *state) CfgRev()                                          { st.cfgRev() }
func (st *state) CfgString(key string, def string) string          { return st.cfgString(key, def) }
func (st *state) ClearPreload()                                    { st.clearPreload() }
func (st *state) ClearQueueNow()                                   { st.clearQueueNow() }
func (st *state) DockMagnetEnabled() bool                          { return st.dockMagnetEnabled() }
func (st *state) DockMagnetOnUI() bool                             { return st.dockMagnetOnUI() }
func (st *state) EdgeOf(region string) string                      { return st.edgeOf(region) }
func (st *state) EnsureGaplessNext()                               { st.ensureGaplessNext() }
func (st *state) HideRegions()                                     { st.hideRegions() }
func (st *state) InstallUpdate()                                   { st.installUpdate() }
func (st *state) IntakeFiles(paths []string)                       { st.intakeFiles(paths) }
func (st *state) Notify(text string)                               { st.notify(text) }
func (st *state) PickFolder()                                      { st.pickFolder() }
func (st *state) RebindHotkey(combo string)                        { st.rebindHotkey(combo) }
func (st *state) RebuildDBAsync()                                  { st.rebuildDBAsync() }
func (st *state) RefreshQueue()                                    { st.refreshQueue() }
func (st *state) ReloadFolders()                                   { st.reloadFolders() }
func (st *state) RemoveID(id string)                               { st.removeID(id) }
func (st *state) RescanAll()                                       { st.rescanAll() }
func (st *state) RescanAllAsync()                                  { st.rescanAllAsync() }
func (st *state) ResetSettingsDefaults()                           { st.resetSettingsDefaults() }
func (st *state) RunUpdateCheck()                                  { st.runUpdateCheck() }
func (st *state) SaveSetting(key string, v any) bool               { return st.saveSetting(key, v) }
func (st *state) SegSizeOf(region string) core.Point               { return st.segSizeOf(region) }
func (st *state) SetListOpen(open bool)                            { st.setListOpen(open) }
func (st *state) SetSort(column string)                            { st.setSort(column) }
func (st *state) StartStreamAt(t storage.Track, pos time.Duration) { st.startStreamAt(t, pos) }
func (st *state) StartUpdateDownload()                             { st.startUpdateDownload() }
func (st *state) SyncFromPlayer()                                  { st.syncFromPlayer() }
func (st *state) TbMoveSel(delta int)                              { st.tbMoveSel(delta) }
func (st *state) ToggleCurrentFav()                                { st.toggleCurrentFav() }
func (st *state) ToggleDockRegion(region string)                   { st.toggleDockRegion(region) }
func (st *state) ToggleFavID(id string)                            { st.toggleFavID(id) }
func (st *state) TogglePin(key string)                             { st.togglePin(key) }
func (st *state) UpdateBitInfo(sr int, bits int, ch int)           { st.updateBitInfo(sr, bits, ch) }
func (st *state) LoadDock()                                        { st.loadDock() }
func (st *state) ApplyDock()                                       { st.applyDock() }
func (st *state) StartDockWatch()                                  { st.startDockWatch() }
func (st *state) ApplyFrame(key string, f desktop.WindowFrame)     { st.applyFrame(key, f) }
func (st *state) ShowRegions()                                     { st.showRegions() }
func (st *state) SetPlaying(on bool)                               { setPlaying(st, on) }
func (st *state) NextTrack()                                       { nextTrack(st) }
func (st *state) PrevTrack()                                       { prevTrack(st) }
func (st *state) SeekTo(pos time.Duration)                         { seekTo(st, pos) }
func (st *state) SeekPos() time.Duration                           { return seekPos(st) }
func (st *state) SetMode(idx int)                                  { setMode(st, idx) }
func (st *state) ToggleMute()                                      { toggleMute(st) }
func (st *state) ToggleLyric(cx *core.Scope)                       { toggleLyric(cx, st) }
func (st *state) SwitchAudioDevice(id string)                      { switchAudioDevice(st, id) }
func (st *state) ShowMainMenu(cx *core.Scope, at core.Point)       { showMainMenu(cx, st, at) }
func (st *state) PublishNowPlaying(cx *core.Scope)                 { publishNowPlaying(cx, st) }
func (st *state) CurrentAppVersion() string                        { return currentAppVersion() }
func (st *state) SpecIdx() int                                     { return specIdx(st) }
func (st *state) ThemeIdx() int                                    { return themeIdx(st) }
func (st *state) Tokens() theme.ColorTokens                        { return st.tokens }
func (st *state) SearchRefAddr() *core.Ref                         { return &st.searchRef }
func (st *state) LyricRefAddr() *core.Ref                          { return &st.lyricRef }
func (st *state) SetRootRefPtr() *core.Ref                         { return &st.setRootRef }
func (st *state) MainLayoutSizeDir() (core.Points, core.Points, core.FlexDirection) {
	return st.mainLayoutSizeDir()
}
func (st *state) MainBodySizeDir() (core.Points, core.Points, core.FlexDirection) {
	return st.mainBodySizeDir()
}
func (st *state) ListWindowLayout() (core.Points, core.Points, core.FlexDirection) {
	return st.listWindowLayout()
}
func (st *state) SetTrayView(fn func(cx *core.Scope, m appmodel.TrayModel, kind string) core.Node) {
	st.trayView = fn
}
func (st *state) SetShowUpdate(fn func(auto bool)) { st.showUpdateFn = fn }
