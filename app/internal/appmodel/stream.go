package appmodel

import (
	"time"

	"swallowmusic/internal/audio"
)

// Stream 是流式播放输出的抽象（与 appcore 的 streamSink 同构），供 ui 直接操作当前流。
type Stream interface {
	Play() error
	Pause()
	Seek(d time.Duration) error
	Position() time.Duration
	Ended() bool
	SetVolume(v float32)
	SetMuted(m bool)
	SampleRate() int
	Channels() int
	BitDepth() int
	SetGapless(bool)
	SetNext(dec audio.Decoder, onAdvance func())
	ClearNext()
	Close()
}
