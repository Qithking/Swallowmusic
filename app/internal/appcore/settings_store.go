package appcore

import (
	"swallowmusic/internal/player"
)

// cfgRev 在响应式渲染/求值中读取设置版本号，使控件随设置变更刷新。
func (st *state) cfgRev() {
	if st.setRev != nil {
		st.setRev.Get()
	}
}

// bumpSetRev 通知设置窗控件重新求值（写入设置后调用）。
func (st *state) bumpSetRev() {
	if st.setRev != nil {
		st.setRev.Set(st.setRev.GetUntracked() + 1)
	}
}

// cfgString/cfgBool/cfgInt 是设置窗响应式读取：读版本号信号 + 内存缓存取值。
func (st *state) cfgString(key, def string) string {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.String(key, def)
}

func (st *state) cfgBool(key string, def bool) bool {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.Bool(key, def)
}

func (st *state) cfgInt(key string, def int) int {
	st.cfgRev()
	if st.setSvc == nil {
		return def
	}
	return st.setSvc.Int(key, def)
}

// saveSetting 写入设置并通知设置窗控件刷新（R13 ① 即时生效）。
func (st *state) saveSetting(key string, v any) bool {
	ok := true
	if st.setSvc != nil {
		if err := st.setSvc.Set(key, v); err != nil {
			ok = false
		}
	}
	st.bumpSetRev()
	return ok
}

// themeIdx/specIdx 设置控件当前下标。
func themeIdx(st *state) int {
	switch st.cfgString("theme", "system") {
	case "light":
		return 1
	case "dark":
		return 2
	}
	return 0
}

func specIdx(st *state) int {
	switch st.spectrumMode.Get() {
	case "play":
		return 1
	case "off":
		return 2
	}
	return 0
}

// resetSettingsDefaults 恢复全部默认设置（R13 ③）并即时同步到运行态。
func (st *state) resetSettingsDefaults() {
	if st.setSvc == nil {
		return
	}
	if err := st.setSvc.Reset(); err != nil {
		st.notify("恢复默认设置失败：" + err.Error())
		return
	}
	if st.keys != nil {
		st.keys.ResetAll()
	}
	if st.spectrumMode != nil {
		st.spectrumMode.Set(st.setSvc.String("spectrum", "on"))
	}
	if st.zebra != nil {
		st.zebra.Set(st.setSvc.Bool("zebra", true))
	}
	if st.dockEnabled != nil {
		st.dockEnabled.Set(st.setSvc.Bool("dockEnabled", true))
	}
	if st.hkRecording != nil {
		st.hkRecording.Set("")
	}
	if st.hkMsg != nil {
		st.hkMsg.Set("已恢复全部默认设置")
	}
	if st.ps != nil {
		_ = st.ps.SetMode(player.Mode(st.setSvc.String("defaultMode", "order")))
		st.syncFromPlayer()
		if st.stream != nil {
			st.stream.SetGapless(st.setSvc.Bool("gapless", true))
			if t, ok := st.ps.Current(); ok {
				st.startStreamAt(t, seekPos(st))
			}
		}
	}
	st.refreshQueue()
	st.applyDock()
	st.bumpSetRev()
	st.notify("已恢复全部默认设置")
}
