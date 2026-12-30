package audio

import "github.com/nsgo-dev/nsgo/core"

// Player 把一段 PCM 经 NSGo audio.Output 播出（方案 A 出流验证雏形，R03/R06）。
// Render 回调在音频线程运行：只拷贝、不阻塞、不分配。
type Player struct {
	out     *core.AudioOutput
	pcm     *PCM
	frame   int // 当前帧索引
	playing bool
}

// NewPlayer 用当前作用域建输出流并绑定 PCM。
func NewPlayer(cx *core.Scope, pcm *PCM) (*Player, error) {
	p := &Player{pcm: pcm}
	out, err := newAudioOutput(cx, core.AudioOutputConfig{
		SampleRate: pcm.SampleRate,
		Channels:   pcm.Channels,
		Render:     p.render,
	})
	if err != nil {
		return nil, err
	}
	p.out = out
	return p, nil
}

// render 从 PCM 游标填充回调缓冲，返回写入帧数；非播放态返回 0（静音）。
func (p *Player) render(buf []float32) int {
	if !p.playing {
		return 0
	}
	ch := p.pcm.Channels
	if ch == 0 {
		return 0
	}
	frames := len(buf) / ch
	if remain := p.pcm.Frames() - p.frame; frames > remain {
		frames = remain
	}
	if frames <= 0 {
		p.playing = false
		return 0
	}
	start := p.frame * ch
	copy(buf[:frames*ch], p.pcm.Samples[start:start+frames*ch])
	p.frame += frames
	return frames
}

// Play 开始/继续播放。
func (p *Player) Play() error {
	p.playing = true
	return p.out.Start()
}

// Pause 暂停。
func (p *Player) Pause() {
	p.playing = false
	p.out.Pause()
}

// Close 释放输出流。
func (p *Player) Close() { p.out.Close() }

// Frame 返回当前帧位置。
func (p *Player) Frame() int { return p.frame }

// SeekFrame 跳到指定帧。
func (p *Player) SeekFrame(f int) {
	if f >= 0 && f <= p.pcm.Frames() {
		p.frame = f
	}
}
