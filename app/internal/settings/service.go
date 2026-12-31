// Package settings 设置读写与默认值（R13/R14，08 §二「设置与快捷键」）。
package settings

import (
	"encoding/json"
	"errors"
	"sync"

	"swallowmusic/internal/storage"
)

// Service 设置服务，封装 SettingsRepo + 出厂默认。
//
// 读走内存缓存、写穿透到 SQLite（R13 ① 即时保存）：设置控件在 StyleFunc 里
// 频繁读取，逐次查库会拖慢界面响应；缓存由互斥锁保护，可跨协程读取。
type Service struct {
	repo *storage.SettingsRepo

	mu   sync.RWMutex
	vals map[string]json.RawMessage
}

// New 建设置服务并载入已有设置（坏值保留原样，读取时回落默认，R13 ③）。
func New(db *storage.DB) *Service {
	s := &Service{repo: storage.NewSettingsRepo(db), vals: map[string]json.RawMessage{}}
	if all, err := s.repo.LoadAll(); err == nil && all != nil {
		s.vals = all
	}
	return s
}

// Defaults 出厂默认（08 §三 settings 键集合）。
func Defaults() map[string]any {
	return map[string]any{
		"theme": "system", "colorPick": true, "spectrum": "on", "motion": true, "zebra": true, "dockEnabled": true,
		"defaultMode": "order", "autoPlay": false, "closeBehavior": "hide", "sleepAction": "pause",
		"volume": 100, "buffer": 512, "gapless": true, "bitPerfect": true, "linuxStatusNotifier": true,
		"updateSource": "github", "updateChannel": "stable", // R22 ①② 更新源/版本通道
		"launchAtLogin": false, "trayDisplay": "app", // R23/R24 开机启动 / 托盘显示（app|song|music）
	}
}

// decode 从缓存读取并反序列化；键缺失或坏值返回错误供调用方回落默认。
func (s *Service) decode(key string, out any) error {
	s.mu.RLock()
	raw, ok := s.vals[key]
	s.mu.RUnlock()
	if !ok {
		return errors.New("settings: 键不存在")
	}
	return json.Unmarshal(raw, out)
}

// String 读字符串设置，缺省或空回落 def。
func (s *Service) String(key, def string) string {
	var v string
	if err := s.decode(key, &v); err != nil || v == "" {
		return def
	}
	return v
}

// Bool 读布尔设置，缺省回落 def。
func (s *Service) Bool(key string, def bool) bool {
	var v bool
	if err := s.decode(key, &v); err != nil {
		return def
	}
	return v
}

// Int 读整型设置，缺省回落 def。
func (s *Service) Int(key string, def int) int {
	var v int
	if err := s.decode(key, &v); err != nil {
		return def
	}
	return v
}

// Set 写设置（R13 ① 即时保存）：先落库，成功后更新缓存。
func (s *Service) Set(key string, v any) error {
	if err := s.repo.Set(key, v); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.vals[key] = json.RawMessage(raw)
	s.mu.Unlock()
	return nil
}

// GetInto 读任意 JSON 结构（如 hotkeys 的 map[string]string）；键缺失/坏值返回 err。
func (s *Service) GetInto(key string, out any) error { return s.decode(key, out) }

// Delete 清除单键（自定义项回落默认，R16 恢复默认）。
func (s *Service) Delete(key string) error {
	if err := s.repo.Delete(key); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.vals, key)
	s.mu.Unlock()
	return nil
}

// Reset 恢复默认（R13 ③）：落库后以出厂默认重建缓存。
func (s *Service) Reset() error {
	defaults := Defaults()
	if err := s.repo.ResetDefaults(defaults); err != nil {
		return err
	}
	next := make(map[string]json.RawMessage, len(defaults))
	for k, v := range defaults {
		if raw, err := json.Marshal(v); err == nil {
			next[k] = json.RawMessage(raw)
		}
	}
	s.mu.Lock()
	s.vals = next
	s.mu.Unlock()
	return nil
}
