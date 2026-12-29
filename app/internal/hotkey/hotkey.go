// Package hotkey 应用内快捷键：默认表、自定义映射、冲突检测与绑定分发（R16，08 §二「设置与快捷键」）。
//
// 绑定策略：NSGo 的 Scope.OnKeyWith 绑定随 owner 生命周期，公开 API 不提供解绑。
// 因此装配时把「默认表 ∪ 自定义表」的每个组合各绑定一次，闭包只捕获组合串；
// 触发时查当前映射 combo→action——映射被改绑/移除后旧组合自动 no-op，改绑只需
// 更新映射并为新组合补一次绑定。重复组合「最近绑定优先」也保证补绑不产生双触发。
package hotkey

import (
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// Action 一个可绑定的快捷键动作（对应原型 SW.HOTKEYS h1–h14）。
type Action struct {
	ID      string   // h1..h14（settings "hotkeys" 的键）
	Label   string   // 动作名（设置页展示）
	Default string   // 默认组合（NSGo 规范形：小写、修饰键序 ctrl+alt+shift+meta+key）
	Aliases []string // 附加触发组合（音量 ±/= 等，不可改绑）
	System  bool     // 与系统媒体键同效（展示注记）
	SysNote string   // 展示注记
}

// Defaults 默认表（1:1 原型 data.js SW.HOTKEYS；跨端组合用 NSGo 规范名，
// macOS 上 meta=Command；"mod" 由 NormalizeShortcut 展开，这里直接写平台中性组合）。
func Defaults() []Action {
	return []Action{
		{ID: "h1", Label: "播放 / 暂停", Default: "space"},
		{ID: "h2", Label: "上一曲", Default: "alt+left"},
		{ID: "h3", Label: "下一曲", Default: "alt+right"},
		{ID: "h4", Label: "音量 +5", Default: "ctrl+up", Aliases: []string{"+", "="}},
		{ID: "h5", Label: "音量 −5", Default: "ctrl+down", Aliases: []string{"-", "_"}},
		{ID: "h6", Label: "快进 5 秒", Default: "right", System: true, SysNote: "系统媒体键同效"},
		{ID: "h7", Label: "快退 5 秒", Default: "left", System: true, SysNote: "系统媒体键同效"},
		{ID: "h8", Label: "静音 / 恢复", Default: "m"},
		{ID: "h9", Label: "播放模式循环", Default: "ctrl+shift+m", System: true, SysNote: "macOS 常被系统占用，冲突时提示（R16 ③）"},
		{ID: "h10", Label: "歌词秀面板 显示/隐藏", Default: "l"},
		{ID: "h11", Label: "频谱 开/仅播放/关", Default: "f1"},
		{ID: "h12", Label: "列表面板显隐", Default: "f2"},
		{ID: "h13", Label: "聚焦快速搜索", Default: "ctrl+f"},
		{ID: "h14", Label: "显示主界面 / 唤起实例", Default: "ctrl+alt+m"},
	}
}

// Reserved 系统常用键保守清单（禁止占用，R16 ③）。用 NSGo 规范形，比较前经 norm 归一。
var Reserved = []string{
	"meta+q", "meta+w", "meta+c", "meta+v", "meta+x", "meta+z", "meta+shift+z",
	"alt+tab", "alt+space", "ctrl+alt+t", "ctrl+alt+delete", "meta+shift+3", "meta+shift+4",
}

// Service 快捷键映射服务。
type Service struct {
	acts   []Action
	custom map[string]string // actionID → 组合（自定义；空 = 默认；均为归一形）
	apple  bool
}

// New 建服务（默认表）；apple=true 时 mod 语义为 ⌘（core.NormalizeShortcut）。
func New(apple bool) *Service {
	return &Service{acts: Defaults(), custom: map[string]string{}, apple: apple}
}

// UseCustom 合并持久化读回的自定义 map（actionID → 组合；空值/未知 id 忽略）。
func (s *Service) UseCustom(custom map[string]string) {
	for k, v := range custom {
		if v == "" || !s.has(k) {
			continue
		}
		s.custom[k] = v
	}
}

func (s *Service) has(id string) bool {
	for _, a := range s.acts {
		if a.ID == id {
			return true
		}
	}
	return false
}

// IsApple 平台命令键是否为 ⌘（供展示层）。
func (s *Service) IsApple() bool { return s.apple }

// Normalize 组合串归一为 NSGo OnKey 形式（非法返回 ""）。
func (s *Service) Normalize(combo string) string {
	return core.NormalizeShortcut(combo, s.apple)
}

// Actions 默认表（含标签），供设置页渲染。
func (s *Service) Actions() []Action { return s.acts }

// ComboOf 动作当前组合（自定义优先，回落默认；均为归一形；未知 id 返回 ""）。
func (s *Service) ComboOf(id string) string {
	if !s.has(id) {
		return ""
	}
	if c, ok := s.custom[id]; ok {
		if n := s.Normalize(c); n != "" {
			return n
		}
	}
	return s.defaultNorm(id)
}

// Customized 动作是否已改绑。
func (s *Service) Customized(id string) bool {
	c, ok := s.custom[id]
	if !ok {
		return false
	}
	return s.Normalize(c) != "" && s.Normalize(c) != s.defaultNorm(id)
}

func (s *Service) defaultNorm(id string) string {
	for _, a := range s.acts {
		if a.ID == id {
			return s.Normalize(a.Default)
		}
	}
	return ""
}

// AllCombos 当前生效的全部「组合 → 动作」映射（含别名；别名恒绑、不可改绑）。
func (s *Service) AllCombos() map[string]string {
	m := map[string]string{}
	for _, a := range s.acts {
		for _, al := range a.Aliases {
			if n := s.Normalize(al); n != "" {
				m[n] = a.ID
			}
		}
	}
	for _, a := range s.acts {
		if c := s.ComboOf(a.ID); c != "" {
			m[c] = a.ID
		}
	}
	return m
}

// ErrConflictAction 与其它动作组合冲突。
type ErrConflictAction struct{ Combo, ActionID string }

func (e *ErrConflictAction) Error() string {
	return "已绑定到「" + e.ActionID + "」的组合 " + e.Combo
}

// ErrReserved 与系统常用键冲突。
type ErrReserved struct{ Combo string }

func (e *ErrReserved) Error() string {
	return "组合 " + e.Combo + " 为系统常用键，不可占用"
}

// ErrInvalid 组合非法（空/纯修饰键/无法解析）。
var ErrInvalid = &errInvalid{}

type errInvalid struct{}

func (e *errInvalid) Error() string { return "无法识别的组合键" }

// Set 改绑：combo 归一后校验（非法/系统键/跨动作冲突→错误），成功写入 custom 并返回持久化 map。
// 同动作重绑自身视为恢复默认（移除自定义）。
func (s *Service) Set(actionID, combo string) (map[string]string, error) {
	found := false
	for _, a := range s.acts {
		if a.ID == actionID {
			found = true
			break
		}
	}
	if !found {
		return nil, ErrInvalid
	}
	n := s.Normalize(combo)
	if n == "" || isBareModifier(n) {
		return nil, ErrInvalid
	}
	for _, r := range Reserved {
		if s.Normalize(r) == n {
			return nil, &ErrReserved{Combo: n}
		}
	}
	// 别名不可占用
	for _, a := range s.acts {
		for _, al := range a.Aliases {
			if s.Normalize(al) == n && a.ID != actionID {
				return nil, &ErrConflictAction{Combo: n, ActionID: a.ID}
			}
		}
	}
	for _, a := range s.acts {
		if a.ID == actionID {
			continue
		}
		if s.ComboOf(a.ID) == n {
			return nil, &ErrConflictAction{Combo: n, ActionID: a.ID}
		}
	}
	if n == s.defaultNorm(actionID) {
		delete(s.custom, actionID)
	} else {
		s.custom[actionID] = n
	}
	return s.snapshot(), nil
}

// ResetOne 恢复单动作默认，返回持久化 map。
func (s *Service) ResetOne(actionID string) map[string]string {
	delete(s.custom, actionID)
	return s.snapshot()
}

// ResetAll 恢复全部默认。
func (s *Service) ResetAll() map[string]string {
	s.custom = map[string]string{}
	return s.snapshot()
}

// Snapshot 当前自定义 map（供 settings.Set("hotkeys", …) 持久化）。
func (s *Service) snapshot() map[string]string {
	out := make(map[string]string, len(s.custom))
	for k, v := range s.custom {
		out[k] = v
	}
	return out
}

// Snapshot 导出版。
func (s *Service) Snapshot() map[string]string { return s.snapshot() }

// Display 组合的展示形（大写、macOS 符号化由调用方经 core.KeyLabel 完成；这里给规范序）。
func (s *Service) Display(combo string) string {
	n := s.Normalize(combo)
	if n == "" {
		return combo
	}
	return n
}

// SortedActionIDs 稳定顺序（h1..h14）。
func (s *Service) SortedActionIDs() []string {
	ids := make([]string, 0, len(s.acts))
	for _, a := range s.acts {
		ids = append(ids, a.ID)
	}
	sort.Strings(ids)
	return ids
}

// BindAll 把当前全部生效组合绑到 cx（OnKey 作用域级；重复组合最近绑定优先）。
// dispatch 收到动作 id（含别名归入所属动作）。返回组合数（>0）。
func BindAll(cx *core.Scope, svc *Service, dispatch func(actionID string)) int {
	m := svc.AllCombos()
	combos := make([]string, 0, len(m))
	for c := range m {
		combos = append(combos, c)
	}
	sort.Strings(combos) // 确定性绑定序
	for _, c := range combos {
		bindCombo(cx, svc, c, m[c], dispatch)
	}
	return len(combos)
}

// BindCombo 改绑后给新组合补一次绑定（闭包同样查当前映射，天然幂等）。
// 动作 id 由当前映射反查；不在映射内（已被再次改动）则 no-op 返回 false。
func BindCombo(cx *core.Scope, svc *Service, combo string, dispatch func(actionID string)) bool {
	id := ""
	for a, aID := range svc.AllCombos() {
		if a == combo {
			id = aID
			break
		}
	}
	if id == "" {
		return false
	}
	bindCombo(cx, svc, combo, id, dispatch)
	return true
}

func bindCombo(cx *core.Scope, svc *Service, combo, id string, dispatch func(string)) {
	opts := core.KeyOptions{}
	if isBareArrow(combo) {
		// KeyNotEditing：仅在非文本输入聚焦时触发，且从滑条/列表等其它聚焦控件
		// 手中抢键（core/keys.go 文档语义）。真机「方向键 seek 无效」根因 =
		// KeyAuto 默认把裸方向键让给聚焦控件（进度滑条/列表）。
		opts.When = core.KeyNotEditing
	}
	cx.OnKeyWith(combo, opts, func() {
		// 改绑后旧组合的映射已失效：查当前映射，不匹配则 no-op（幂等防 stale 触发）。
		if svc.ComboOf(id) == combo || hasAlias(svc, id, combo) {
			dispatch(id)
		}
	})
}

// isBareModifier 纯修饰键（无法作为触发组合）。
func isBareModifier(combo string) bool {
	switch combo {
	case "shift", "ctrl", "alt", "meta":
		return true
	}
	return false
}

func isBareArrow(combo string) bool {
	switch combo {
	case "left", "right", "up", "down":
		return true
	}
	return false
}

func hasAlias(svc *Service, id, combo string) bool {
	for _, a := range svc.Actions() {
		if a.ID != id {
			continue
		}
		for _, al := range a.Aliases {
			if svc.Normalize(al) == combo {
				return true
			}
		}
	}
	return false
}

// ComboFromEvent 录制态：KeyEvent → 规范组合串（纯修饰键按下返回 ""）。
func ComboFromEvent(e core.KeyEvent) string {
	s := e.Shortcut()
	// Shortcut 对单独修饰键返回其本身名（shift/ctrl/alt/meta），视为无有效组合
	switch s {
	case "shift", "ctrl", "alt", "meta", "":
		return ""
	}
	if strings.HasPrefix(s, "meta+") && len(s) == 5 {
		return ""
	}
	return s
}
