// Package settings 设置读写与默认值（R13/R14，08 §二「设置与快捷键」）。
package settings

import "swallowmusic/internal/storage"

// Service 设置服务，封装 SettingsRepo + 出厂默认。
type Service struct{ repo *storage.SettingsRepo }

// New 建设置服务。
func New(db *storage.DB) *Service { return &Service{repo: storage.NewSettingsRepo(db)} }

// Defaults 出厂默认（08 §三 settings 键集合）。
func Defaults() map[string]any {
	return map[string]any{
		"theme": "system", "colorPick": true, "spectrum": "on", "motion": true, "zebra": true, "dockEnabled": true,
		"defaultMode": "order", "autoPlay": false, "closeBehavior": "hide", "sleepAction": "pause",
		"volume": 100, "buffer": 512, "gapless": true, "bitPerfect": true, "linuxStatusNotifier": true,
	}
}

// String 读字符串设置，缺省或空回落 def。
func (s *Service) String(key, def string) string {
	var v string
	if err := s.repo.GetInto(key, &v); err != nil || v == "" {
		return def
	}
	return v
}

// Bool 读布尔设置，缺省回落 def。
func (s *Service) Bool(key string, def bool) bool {
	var v bool
	if err := s.repo.GetInto(key, &v); err != nil {
		return def
	}
	return v
}

// Int 读整型设置，缺省回落 def。
func (s *Service) Int(key string, def int) int {
	var v int
	if err := s.repo.GetInto(key, &v); err != nil {
		return def
	}
	return v
}

// Set 写设置（R13 ① 即时保存）。
func (s *Service) Set(key string, v any) error { return s.repo.Set(key, v) }

// GetInto 读任意 JSON 结构（如 hotkeys 的 map[string]string）；键缺失/坏值返回 err。
func (s *Service) GetInto(key string, out any) error { return s.repo.GetInto(key, out) }

// Delete 清除单键（自定义项回落默认，R16 恢复默认）。
func (s *Service) Delete(key string) error { return s.repo.Delete(key) }

// Reset 恢复默认（R13 ③）。
func (s *Service) Reset() error { return s.repo.ResetDefaults(Defaults()) }
