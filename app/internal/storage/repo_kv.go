// 键值仓储（08 §4.1 SettingsRepo / UiStateRepo）——R13、R14、R16、R02。
//
// settings 与 ui_state 同型（key TEXT PK + value TEXT，value 是 JSON 编码），
// 共用一份实现 kvStore，各自包一层类型，避免两套读写代码走偏。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// SettingsRepo 读写 settings 表：主题、音频、播放、快捷键等全部设置项（R13/R16）。
// 值一律 JSON 编码，读取回原始 JSON 字节，由上层反序列化成自己的类型。
type SettingsRepo struct{ kv kvStore }

// NewSettingsRepo 绑定一个已建表的库。
func NewSettingsRepo(db *DB) *SettingsRepo {
	return &SettingsRepo{kv: kvStore{db: db, table: "settings"}}
}

// LoadAll 一次读出全部设置（R13 ②重启后设置保持、R14 ③设置损坏回落默认）。
// 空表返回空 map；值不是合法 JSON 的键保留原始文本，交由上层回落默认值。
func (r *SettingsRepo) LoadAll() (map[string]json.RawMessage, error) { return r.kv.loadAll() }

// Get 读单键：found=false 表示该键没存过（不是错误）。
func (r *SettingsRepo) Get(key string) (value json.RawMessage, found bool, err error) {
	return r.kv.get(key)
}

// GetInto 读单键并反序列化进 out；键不存在返回 sql.ErrNoRows（R13 ①）。
func (r *SettingsRepo) GetInto(key string, out any) error { return r.kv.getInto(key, out) }

// Set 单键即时写入（JSON 编码后 UPSERT）——R13 ①「每项修改即时保存」。
// value 传 nil 落 JSON null；传已编码的 json.RawMessage 原样存，不再二次编码。
func (r *SettingsRepo) Set(key string, value any) error { return r.kv.set(key, value) }

// Delete 删掉一个键（清掉自定义项让它回落到默认，R13/R16）。
func (r *SettingsRepo) Delete(key string) error { return r.kv.delete(key) }

// Keys 返回已存的键（升序）。
func (r *SettingsRepo) Keys() ([]string, error) { return r.kv.keys() }

// ResetDefaults 恢复默认：单事务里把 defaults 全量 UPSERT 进 settings（R13 ③、08 §4.1）。
// 表里存在但 defaults 没有的键一并删除，恢复后表内容与 defaults 完全一致；
// 任一步失败整体回滚，不会留下半套设置。
func (r *SettingsRepo) ResetDefaults(defaults map[string]any) error {
	return r.kv.resetDefaults(defaults)
}

// UiStateRepo 读写 ui_state 表：窗口尺寸、磁吸布局、区域显隐、视图、排序（R02/R14）。
// 与 SettingsRepo 同型，但落在独立表——设置恢复默认不该把窗口布局一起抹掉。
type UiStateRepo struct{ kv kvStore }

// NewUiStateRepo 绑定一个已建表的库。
func NewUiStateRepo(db *DB) *UiStateRepo {
	return &UiStateRepo{kv: kvStore{db: db, table: "ui_state"}}
}

// LoadAll 一次读出全部界面状态（R02 启动恢复布局）。
func (r *UiStateRepo) LoadAll() (map[string]json.RawMessage, error) { return r.kv.loadAll() }

// Get 读单键：found=false 表示该键没存过。
func (r *UiStateRepo) Get(key string) (value json.RawMessage, found bool, err error) {
	return r.kv.get(key)
}

// GetInto 读单键并反序列化进 out；键不存在返回 sql.ErrNoRows。
func (r *UiStateRepo) GetInto(key string, out any) error { return r.kv.getInto(key, out) }

// Set 保存单键（JSON 编码后 UPSERT）——窗口移动/缩放、视图切换时即时落库。
func (r *UiStateRepo) Set(key string, value any) error { return r.kv.set(key, value) }

// Delete 删掉一个界面状态键。
func (r *UiStateRepo) Delete(key string) error { return r.kv.delete(key) }

// Keys 返回已存的键（升序）。
func (r *UiStateRepo) Keys() ([]string, error) { return r.kv.keys() }

// kvStore 是两张键值表的共用实现；table 只可能是本包内的常量字面量，
// 不接受外部输入，表名拼接不构成注入面。
type kvStore struct {
	db    *DB
	table string
}

func (k kvStore) loadAll() (map[string]json.RawMessage, error) {
	rows, err := k.db.Query(`SELECT key, value FROM ` + k.table)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取 %s: %w", k.table, err)
	}
	defer rows.Close()

	out := map[string]json.RawMessage{}
	for rows.Next() {
		var (
			key string
			val sql.NullString
		)
		if err := rows.Scan(&key, &val); err != nil {
			return nil, fmt.Errorf("storage: 扫描 %s 行: %w", k.table, err)
		}
		if !val.Valid {
			out[key] = json.RawMessage("null")
			continue
		}
		out[key] = json.RawMessage(val.String)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历 %s: %w", k.table, err)
	}
	return out, nil
}

func (k kvStore) get(key string) (json.RawMessage, bool, error) {
	if strings.TrimSpace(key) == "" {
		return nil, false, fmt.Errorf("storage: 读取 %s: %w", k.table, ErrEmptyKey)
	}
	var val sql.NullString
	err := k.db.QueryRow(`SELECT value FROM `+k.table+` WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("storage: 读取 %s[%q]: %w", k.table, key, err)
	}
	if !val.Valid {
		return json.RawMessage("null"), true, nil
	}
	return json.RawMessage(val.String), true, nil
}

func (k kvStore) getInto(key string, out any) error {
	raw, found, err := k.get(key)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("storage: %s 键 %q: %w", k.table, key, sql.ErrNoRows)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("storage: 解析 %s[%q]: %w", k.table, key, err)
	}
	return nil
}

func (k kvStore) set(key string, value any) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("storage: 写入 %s: %w", k.table, ErrEmptyKey)
	}
	blob, err := encodeJSON(value)
	if err != nil {
		return fmt.Errorf("storage: 写入 %s[%q]: %w", k.table, key, err)
	}
	_, err = k.db.Exec(`INSERT INTO `+k.table+` (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, blob)
	if err != nil {
		return fmt.Errorf("storage: 写入 %s[%q]: %w", k.table, key, err)
	}
	return nil
}

func (k kvStore) delete(key string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("storage: 删除 %s: %w", k.table, ErrEmptyKey)
	}
	if _, err := k.db.Exec(`DELETE FROM `+k.table+` WHERE key = ?`, key); err != nil {
		return fmt.Errorf("storage: 删除 %s[%q]: %w", k.table, key, err)
	}
	return nil
}

func (k kvStore) keys() ([]string, error) {
	rows, err := k.db.Query(`SELECT key FROM ` + k.table + ` ORDER BY key ASC`)
	if err != nil {
		return nil, fmt.Errorf("storage: 读取 %s 键列表: %w", k.table, err)
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("storage: 扫描 %s 键: %w", k.table, err)
		}
		out = append(out, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("storage: 遍历 %s 键: %w", k.table, err)
	}
	return out, nil
}

func (k kvStore) resetDefaults(defaults map[string]any) error {
	tx, err := k.db.Begin()
	if err != nil {
		return fmt.Errorf("storage: 开启恢复默认事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM ` + k.table); err != nil {
		return fmt.Errorf("storage: 清空 %s: %w", k.table, err)
	}
	for key, value := range defaults {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("storage: 恢复 %s 默认值: %w", k.table, ErrEmptyKey)
		}
		blob, err := encodeJSON(value)
		if err != nil {
			return fmt.Errorf("storage: 编码 %s[%q]: %w", k.table, key, err)
		}
		if _, err := tx.Exec(`INSERT INTO `+k.table+` (key, value) VALUES (?, ?)`, key, blob); err != nil {
			return fmt.Errorf("storage: 写入 %s[%q]: %w", k.table, key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: 提交恢复默认: %w", err)
	}
	return nil
}

// encodeJSON 把值编成入库文本：json.RawMessage / []byte 视为「调用方已编码好的 JSON」
// 原样存（空视为 null，非法 JSON 报错）；nil 存 JSON null；其余类型（含 string）
// 一律走 encoding/json，所以 Set("theme", "dark") 落库是 "dark"（带引号的 JSON 字符串）。
func encodeJSON(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "null", nil
	case json.RawMessage:
		if len(v) == 0 {
			return "null", nil
		}
		if !json.Valid(v) {
			return "", fmt.Errorf("值不是合法 JSON")
		}
		return string(v), nil
	case []byte:
		return encodeJSON(json.RawMessage(v))
	default:
		blob, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(blob), nil
	}
}
