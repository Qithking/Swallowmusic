package hotkey

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDefaultsTable(t *testing.T) {
	acts := Defaults()
	if len(acts) != 14 {
		t.Fatalf("动作数=%d 应为 14（h1–h14）", len(acts))
	}
	seen := map[string]bool{}
	for _, a := range acts {
		if seen[a.ID] {
			t.Fatalf("重复动作 id：%s", a.ID)
		}
		seen[a.ID] = true
		if a.Label == "" || a.Default == "" {
			t.Fatalf("%s 缺标签或默认组合", a.ID)
		}
	}
}

func TestComboOfDefault(t *testing.T) {
	s := New(false)
	if got := s.ComboOf("h1"); got != "space" {
		t.Fatalf("h1=%q 应为 space", got)
	}
	if got := s.ComboOf("h3"); got != "alt+right" {
		t.Fatalf("h3=%q 应为 alt+right", got)
	}
	if got := s.ComboOf("nope"); got != "" {
		t.Fatalf("未知 id 应空，得 %q", got)
	}
	if s.Customized("h1") {
		t.Fatal("未改绑不应 Customized")
	}
}

func TestSetMergeAndNormalize(t *testing.T) {
	s := New(false)
	m, err := s.Set("h1", "Shift+Space")
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if m["h1"] != "shift+space" {
		t.Fatalf("持久化值=%q 应归一为 shift+space", m["h1"])
	}
	if s.ComboOf("h1") != "shift+space" {
		t.Fatalf("ComboOf=%q 应为新组合", s.ComboOf("h1"))
	}
	if !s.Customized("h1") {
		t.Fatal("改绑后应 Customized")
	}
	// 全部生效组合：h1 的新组合在内、旧组合 space 不再映射到 h1
	all := s.AllCombos()
	if all["shift+space"] != "h1" {
		t.Fatalf("AllCombos 缺新组合：%v", all)
	}
	if _, ok := all["space"]; ok {
		t.Fatal("改绑后旧组合 space 不应再映射")
	}
}

func TestSetRejectsConflicts(t *testing.T) {
	s := New(false)
	// 与其它动作冲突
	if _, err := s.Set("h1", "alt+right"); err == nil {
		t.Fatal("占用 h3 组合应报冲突")
	} else if _, ok := err.(*ErrConflictAction); !ok {
		t.Fatalf("应 ErrConflictAction，得 %T", err)
	}
	// 与系统保留键冲突
	if _, err := s.Set("h1", "meta+q"); err == nil {
		t.Fatal("系统常用键应拒绝")
	} else if _, ok := err.(*ErrReserved); !ok {
		t.Fatalf("应 ErrReserved，得 %T", err)
	}
	// 与别名冲突
	if _, err := s.Set("h2", "-"); err == nil {
		t.Fatal("占用 h5 别名应报冲突")
	}
	// 非法：纯修饰键 / 空
	if _, err := s.Set("h1", "ctrl"); err == nil {
		t.Fatal("纯修饰键应拒绝")
	}
	if _, err := s.Set("h1", ""); err == nil {
		t.Fatal("空组合应拒绝")
	}
	// 失败后映射未变
	if s.ComboOf("h1") != "space" {
		t.Fatalf("失败不应改映射，得 %q", s.ComboOf("h1"))
	}
}

func TestResetOneAndAll(t *testing.T) {
	s := New(false)
	if _, err := s.Set("h1", "shift+space"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set("h8", "j"); err != nil {
		t.Fatal(err)
	}
	m := s.ResetOne("h1")
	if s.ComboOf("h1") != "space" {
		t.Fatalf("恢复默认失败：%q", s.ComboOf("h1"))
	}
	if m["h8"] != "j" {
		t.Fatal("ResetOne 不应影响其它动作")
	}
	m = s.ResetAll()
	if len(m) != 0 {
		t.Fatalf("ResetAll 应清空，得 %v", m)
	}
	if s.ComboOf("h8") != "m" {
		t.Fatal("h8 应回默认 m")
	}
}

func TestRebindToOwnDefaultClears(t *testing.T) {
	s := New(false)
	if _, err := s.Set("h1", "shift+space"); err != nil {
		t.Fatal(err)
	}
	m, err := s.Set("h1", "space") // 显式绑回默认 = 视为恢复默认
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m["h1"]; ok {
		t.Fatalf("绑回默认应移除自定义项：%v", m)
	}
	if s.Customized("h1") {
		t.Fatal("不应再标记已改绑")
	}
}

func TestAllCombosIncludesAliases(t *testing.T) {
	s := New(false)
	all := s.AllCombos()
	for _, a := range []string{"+", "=", "-", "_"} {
		if all[a] == "" {
			t.Fatalf("音量别名 %q 未进映射", a)
		}
	}
	if all["ctrl+up"] != "h4" || all["ctrl+down"] != "h5" {
		t.Fatalf("音量默认组合映射错：%v", all)
	}
}

func TestUseCustomNormalized(t *testing.T) {
	s := New(false)
	s.UseCustom(map[string]string{"h1": "SHIFT+SPACE", "h2": "", "h99": "x"})
	if s.ComboOf("h1") != "shift+space" {
		t.Fatalf("UseCustom 归一失败：%q", s.ComboOf("h1"))
	}
	if s.ComboOf("h2") != "alt+left" {
		t.Fatal("空值应忽略回默认")
	}
	if s.ComboOf("h99") != "" {
		t.Fatal("未知 id 不应产生组合")
	}
}

func TestAppleDisplaySymbols(t *testing.T) {
	s := New(true)
	if !s.IsApple() {
		t.Fatal("IsApple 应 true")
	}
	// meta 在 apple 形 = command；NormalizeShortcut 统一展开到 meta
	if got := s.Normalize("cmd+shift+m"); got == "" || got != s.Normalize("meta+shift+m") {
		t.Fatalf("cmd/meta 归一不一致：%q", got)
	}
}

func TestComboFromEvent(t *testing.T) {
	cases := []struct {
		e    core.KeyEvent
		want string
	}{
		{core.KeyEvent{Key: "space"}, "space"},
		{core.KeyEvent{Key: "left", Modifiers: core.Modifiers{Alt: true}}, "alt+left"},
		{core.KeyEvent{Key: "k", Modifiers: core.Modifiers{Control: true, Shift: true}}, "ctrl+shift+k"},
		{core.KeyEvent{Key: "shift"}, ""}, // 纯修饰键
		{core.KeyEvent{Key: ""}, ""},
	}
	for _, c := range cases {
		if got := ComboFromEvent(c.e); got != c.want {
			t.Errorf("ComboFromEvent(%q)=%q 应为 %q", c.e.Key, got, c.want)
		}
	}
}
