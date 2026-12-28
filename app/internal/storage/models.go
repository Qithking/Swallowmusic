// 实体结构体（08 系统设计 §三 数据模型）：字段与各表列名一一对应。
// 可空列在 Go 侧用零值表示——读取时 NULL→零值；写入时除 tracks.folder_id
// （0 视为「无归属」写 NULL，见 repo.go 的 folderIDArg）外一律按原值落库。
package storage

// Folder 一行 library_folders（R01）。
type Folder struct {
	ID      int64  `json:"id"`
	Path    string `json:"path"`
	AddedAt int64  `json:"addedAt"`
	State   string `json:"state"` // active / missing
}

// Folder 的 state 取值（08 §三）。
const (
	FolderStateActive  = "active"
	FolderStateMissing = "missing"
)

// Track 一行 tracks（R01/R08/R09/R10）。
type Track struct {
	ID          int64  `json:"id"`
	FolderID    int64  `json:"folderId"` // 0 = 无归属（拖入 / 打开方式进来的曲目），库里存 NULL
	Path        string `json:"path"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	Year        int64  `json:"year"`
	TrackNo     int64  `json:"trackNo"`
	DurationMS  int64  `json:"durationMs"`
	Format      string `json:"format"`
	SampleRate  int64  `json:"sampleRate"`
	BitDepth    int64  `json:"bitDepth"`
	BitrateKbps int64  `json:"bitrateKbps"`
	SizeBytes   int64  `json:"sizeBytes"`
	CoverKind   string `json:"coverKind"` // embedded / sidecar / none
	CoverHash   string `json:"coverHash"`
	LyricState  string `json:"lyricState"` // present / none
	MTimeMS     int64  `json:"mtimeMs"`
	Stale       bool   `json:"stale"` // true = 最近一次扫描未再出现（文件消失）
	Unsupported bool   `json:"unsupported"`
	IndexedAt   int64  `json:"indexedAt"`
}

// PlayState 一行 play_state（R03/R04/R14/R19）：上次播放曲目 + 位置 + 模式 + 音量 + 随机序。
type PlayState struct {
	TrackID      int64   `json:"trackId"`
	PositionMS   int64   `json:"positionMs"`
	Mode         string  `json:"mode"` // order / repeat / one / shuffle
	Volume       int     `json:"volume"`
	Muted        bool    `json:"muted"`
	ShuffleOrder []int64 `json:"shuffleOrder"` // 落库为 shuffle_order 列的 JSON 数组
	ShuffleIndex int64   `json:"shuffleIndex"`
	UpdatedAt    int64   `json:"updatedAt"`
}

// 播放模式取值（08 §三 mode 列）。
const (
	ModeOrder   = "order"
	ModeRepeat  = "repeat"
	ModeOne     = "one"
	ModeShuffle = "shuffle"
)

// LyricCacheEntry 一行 lyrics_cache（R10/R14）。
type LyricCacheEntry struct {
	TrackID   int64  `json:"trackId"`
	Path      string `json:"path"`
	MTimeMS   int64  `json:"mtimeMs"`
	SizeBytes int64  `json:"sizeBytes"`
	Encoding  string `json:"encoding"` // UTF-8 / GBK 自动识别结果
	Content   string `json:"content"`  // 已解析的 LRC 文本
}
