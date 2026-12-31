package ui

import (
	"fmt"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"math"
	"swallowmusic/internal/appmodel"
	"time"
)

// panelNow 是播放区域：透明频谱背景 + 封面/信息/播控 + 进度行。
func panelNow(st Model) core.Node {
	return core.View{
		TestID: "panelNow",
		Style: core.Style{
			FlexShrink: core.NoShrink,
			Direction:  core.Column,
			Gap:        9,
			Padding:    core.Edges{Top: 12, Right: 12, Bottom: 11, Left: 12},
			Background: core.RGB(cPanel),
			Position:   core.Relative,
			Overflow:   core.Hidden,
		},
		Children: []core.Node{
			spectrumBackdrop(st),
			nowInfo(st),
			progRow(st),
		},
	}
}

// spectrumBackdrop 是铺满播放区域底层的透明频谱画布（原型 specMain：细柱 + 基线 + 峰值点）。
func spectrumBackdrop(st Model) core.Node {
	return core.View{
		TestID: "specBox",
		StyleFunc: func() core.Style {
			if mode := st.SpectrumMode().Get(); mode == "off" || (mode == "play" && !st.Playing().Get()) {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{
				Position:      core.Absolute,
				Top:           core.Pt(0),
				Right:         core.Pt(0),
				Bottom:        core.Pt(0),
				Left:          core.Pt(0),
				ZIndex:        0,
				PointerEvents: core.PointerEventsNone,
			}
		},
		Children: []core.Node{
			core.Canvas{
				TestID: "specMain",
				Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
				Draw: func(d *core.Drawing, size core.Size) {
					drawSpectrum(d, size, st)
				},
			},
		},
	}
}

const specBarsMax = 96

// specSeed 是原型 seedFor 的 FNV-1a 变体（固定可复现）。
func specSeed(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h % 2147483647
}

// drawSpectrum 在 4Hz 假节拍下画近似包络（暂停冻结：暂停时 tick 不再推进 frame）。
func drawSpectrum(d *core.Drawing, size core.Size, st Model) {
	w, h := float32(size.Width), float32(size.Height)
	if w <= 0 || h <= 0 {
		return
	}
	frame := st.Frame().Get()
	if !st.CfgBool("motion", true) {
		frame = 0 // 动效关闭：频谱停帧（静态包络）
	}
	_ = st.Playing().Get()
	name := st.Title().Get()

	n := int(math.Round(float64(w / 4.4)))
	if n < 44 {
		n = 44
	}
	if n > specBarsMax {
		n = specBarsMax
	}
	bw := float32(math.Floor(float64((w / float32(n)) * 0.58)))
	if bw < 1 {
		bw = 1
	}
	if bw > 2 {
		bw = 2
	}

	seed := specSeed(name + "|v4")
	bpm := float32(92 + int(specSeed(name)%76))
	energy := float32(1.0)
	state := seed
	rnd := func() float32 {
		state = (state*1103515245 + 12345) & 0x7fffffff
		return float32(state) / float32(0x7fffffff)
	}
	var phase, amp, wob [specBarsMax]float32
	for i := 0; i < specBarsMax; i++ {
		phase[i] = rnd() * 6.283
		amp[i] = energy * (0.35 + rnd()*0.65) * (1 - float32(i)/(float32(specBarsMax)*1.6))
		wob[i] = 0.5 + rnd()
	}

	base := h - 1
	areaH := base - 2
	slot := w / float32(n)
	beat := float32(frame) * 0.25 * (bpm / 60) * 6.2831855

	// 底部基线（TTPlayer 式 1px）。
	d.SetFillColor(core.RGBA(0x3C424E, 0.10)).FillRect(0, base, w, 1)

	ramp := accentRamp()
	grad := core.CanvasLinear(0, base, 0, base-areaH,
		core.GradientStop{Offset: 0, Color: core.RGB(ramp[0])},
		core.GradientStop{Offset: 0.45, Color: core.RGB(ramp[1])},
		core.GradientStop{Offset: 0.72, Color: core.RGB(ramp[2])},
		core.GradientStop{Offset: 0.90, Color: core.RGB(ramp[3])},
		core.GradientStop{Offset: 1, Color: core.RGB(ramp[4])},
	)
	vals := make([]float32, n)
	d.SetAlpha(0.14).SetFillGradient(grad)
	for i := 0; i < n; i++ {
		env := 0.5 + 0.5*float32(math.Sin(float64(beat*wob[i]+phase[i])))
		hi := 0.55 + 0.45*float32(math.Sin(float64(beat*2.7+phase[i]*1.7)))
		v := amp[i] * (env*0.72 + hi*0.28)
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		vals[i] = v
		bh := float32(math.Round(float64(v * areaH)))
		x := float32(math.Round(float64(float32(i)*slot + (slot-bw)/2)))
		if bh > 0 {
			d.FillRect(x, base-bh, bw, bh)
		}
	}
	d.SetAlpha(1)

	// 柱顶峰值保持小点（近似：略高于当前柱）。
	d.SetFillColor(core.RGBA(0x282E3A, 0.16))
	for i := 0; i < n; i++ {
		pv := vals[i] + 0.08
		if pv > 1 {
			pv = 1
		}
		py := base - float32(math.Round(float64(pv*areaH)))
		if py < base-1 {
			x := float32(math.Round(float64(float32(i)*slot + (slot-bw)/2)))
			d.FillRect(x, py, bw, 1)
		}
	}
}

// nowInfo 是封面 + 曲名/收藏 + 作者行 + 五圆钮/音量。
func nowInfo(st Model) core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignStretch, Gap: 12,
			MinHeight: core.Pt(96), Position: core.Relative, ZIndex: 1,
		},
		Children: []core.Node{
			core.View{
				TestID: "coverBox",
				Style: core.Style{
					Width: core.Pt(96), Height: core.Pt(96), CornerRadius: 8, Overflow: core.Hidden,
					Gradients:   coverGradient(),
					BorderWidth: 1, BorderColor: core.RGBA(0x0F172A, 0.06),
					Shadows: []core.BoxShadow{{Offset: core.Point{Y: 6}, Blur: 18, Color: core.RGBA(0x000000, 0.22)}},
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return st.Cover() != nil && len(st.Cover().Get()) > 0 },
						Then: func(*core.Scope) core.Node {
							return core.Image{
								TestID:     "coverImg",
								SourceFunc: func() core.ImageSource { return core.ImageSource{Data: st.Cover().Get()} },
								ResizeMode: core.Cover,
								Style:      core.Style{Width: core.Pct(100), Height: core.Pct(100)},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 5},
				Children: []core.Node{
					// 第一行：曲名（marquee 位置）+ ♥ 收藏
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.View{
								TestID: "mqBox",
								Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Overflow: core.Hidden},
								Children: []core.Node{
									core.Text{
										TestID:      "mqText",
										ContentFunc: st.Title().Get,
										Style: core.Style{
											FontSize: 15, FontWeight: core.FontWeightSemibold,
											Color: core.RGB(cText1), LetterSpacing: 0.2, LineHeight: 20,
										},
										MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
									},
								},
							},
							base.Button{
								TestID:  "btnFav",
								OnPress: func(core.PressEvent) { st.ToggleCurrentFav() },
								StyleFunc: func() core.Style {
									s := core.Style{
										Width: core.Pt(28), Height: core.Pt(28), CornerRadius: 999,
										AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
										Hover: &core.Style{Background: core.RGB(cSurface2)},
									}
									if st.Fav().Get() {
										s.Background = colAccentSoft()
									}
									return s
								},
								Children: []core.Node{
									core.Icon{
										SVG: lucide.Heart(),
										StyleFunc: func() core.Style {
											c := colText3()
											if st.Fav().Get() {
												c = core.RGB(cAccentHi)
											}
											return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: c}
										},
									},
								},
							},
						},
					},
					// 第二行：艺术家 · 专辑 · 年份（原型用 Span 分色；NSGo 无头模型不展开 Span.ContentFunc；这里用两个 Text 拼一行，颜色口径与原型一致）。
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{
								TestID:      "niArtist",
								ContentFunc: st.Artist().Get,
								Style:       core.Style{FontSize: 11, LineHeight: 15, Color: colText2()},
								MaxLines:    1, EllipsizeMode: core.EllipsizeTail,
							},
							core.Text{
								ContentFunc: func() string {
									return " · " + st.Album().Get() + " · " + fmt.Sprintf("%d", st.Year().Get())
								},
								Style:    core.Style{FontSize: 11, LineHeight: 15, Color: colText3()},
								MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
							},
						},
					},
					nowCtrl(st),
				},
			},
		},
	}
}

// nowCtrl 是播放控制行：随机 / 上一首 / 播放暂停 / 下一首 / 模式 + 音量。
func nowCtrl(st Model) core.Node {
	var volRef core.Ref
	// active 可选：钮处于激活态时显示 accent 底 + accent-hi 图标（原型 .cbtn.on）。
	circleBtn := func(testID string, svg *core.SVG, svgFunc func() *core.SVG, size core.Points, iconSize core.Points, bordered bool, onPress func(), active func() bool) core.Node {
		isOn := func() bool { return active != nil && active() }
		return base.Button{
			TestID: testID,
			OnPress: func(e core.PressEvent) {
				if onPress != nil {
					onPress()
				}
			},
			StyleFunc: func() core.Style {
				s := core.Style{
					Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 999,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Hover:  &core.Style{Background: core.RGB(cSurface2)},
					Active: &core.Style{Opacity: core.Alpha(0.88)},
				}
				if bordered {
					s.BorderWidth = 1
					s.BorderColor = core.RGB(cBorder)
				}
				if isOn() {
					s.Background = colAccentSoft()
				}
				return s
			},
			Children: []core.Node{
				core.Icon{
					SVG: svg, SVGFunc: svgFunc,
					StyleFunc: func() core.Style {
						c := colText2()
						if isOn() {
							c = core.RGB(cAccentHi)
						}
						return core.Style{Width: core.Pt(iconSize), Height: core.Pt(iconSize), Color: c}
					},
				},
			},
		}
	}

	playBtn := base.Button{
		TestID: "play-pause",
		OnPress: func(core.PressEvent) {
			st.SetPlaying(!st.Playing().GetUntracked())
		},
		StyleFunc: func() core.Style {
			bg := core.RGB(cAccent)
			if st.Playing().Get() {
				bg = core.RGB(cAccentHi)
			}
			return core.Style{
				Width: core.Pt(36), Height: core.Pt(36), CornerRadius: 999,
				Background:     bg,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Shadows:        []core.BoxShadow{{Offset: core.Point{Y: 4}, Blur: 14, Spread: -4, Color: core.RGBA(cAccent, 0.55)}},
				Hover:          &core.Style{Opacity: core.Alpha(0.92)},
				Active:         &core.Style{Opacity: core.Alpha(0.84)},
			}
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					if st.Playing().Get() {
						return lucide.Pause()
					}
					return lucide.Play()
				},
				StyleFunc: func() core.Style {
					c := core.RGB(0xFFFFFF)
					if st.Playing().Get() {
						c = core.RGB(0x06251F)
					}
					return core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: c}
				},
			},
		},
	}

	modeBtn := circleBtn("btnMode", nil, func() *core.SVG {
		m := st.Mode().Get()
		if m < 0 || m >= len(appmodel.FakeModes) {
			m = 0
		}
		return appmodel.FakeModes[m].Icon()
	}, 30, 14, false, func() {
		st.SetMode((st.Mode().GetUntracked() + 1) % len(appmodel.FakeModes))
	}, nil)

	volFill := core.View{
		TestID: "volFill",
		StyleFunc: func() core.Style {
			s := core.Style{Height: core.Pt(5), CornerRadius: 999}
			if st.Muted().Get() {
				s.Width = core.Pct(0)
				s.Background = colText3()
			} else {
				s.Width = core.Pct(float32(st.Volume().Get()))
				s.Gradients = accentFill()
			}
			return s
		},
	}

	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Margin: core.Edges{Top: 2}},
		Children: []core.Node{
			circleBtn("btnShuffle", lucide.Shuffle(), nil, 30, 14, false, func() {
				// 原型 main-v4.js：随机钮点击 = shuffle ↔ order 切换
				if st.Mode().GetUntracked() == appmodel.ModeShuffle {
					st.SetMode(0)
				} else {
					st.SetMode(appmodel.ModeShuffle)
				}
			}, func() bool { return st.Mode().Get() == appmodel.ModeShuffle }),
			circleBtn("btnPrev", lucide.ChevronsLeft(), nil, 30, 14, true, func() { st.PrevTrack() }, nil),
			playBtn,
			circleBtn("btnNext", lucide.ChevronsRight(), nil, 30, 14, true, func() { st.NextTrack() }, nil),
			modeBtn,
			core.View{
				TestID: "ncVol",
				Style:  core.Style{FlexGrow: 1, MinWidth: core.Pt(70), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Margin: core.Edges{Left: 2}},
				Children: []core.Node{
					core.View{
						TestID: "volHit",
						Ref:    &volRef,
						OnPress: func(e core.PressEvent) {
							if st.Ps() == nil {
								return
							}
							if b, ok := volRef.Bounds(); ok && b.Size.Width > 0 {
								frac := float32(e.Position.X) / float32(b.Size.Width)
								frac = max(0, min(1, frac))
								_ = st.Ps().SetVolume(int(frac * 100))
								if st.Stream() != nil {
									st.Stream().SetVolume(frac)
									st.Volume().Set(st.Ps().Volume())
								}
								st.SyncFromPlayer()
							}
						},
						OnPan: func(e core.PanEvent) {
							if st.Ps() == nil {
								return
							}
							if b, ok := volRef.Bounds(); ok && b.Size.Width > 0 {
								frac := float32(e.Position.X) / float32(b.Size.Width)
								frac = max(0, min(1, frac))
								if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
									_ = st.Ps().SetVolume(int(frac * 100)) // 松手才落库（R03 ③）
								} else {
									st.Ps().SetVolumeTransient(int(frac * 100)) // 拖动中不写库，防卡顿
								}
								st.Volume().Set(st.Ps().Volume())
								if st.Stream() != nil {
									st.Stream().SetVolume(frac)
								}
							}
						},
						Style: core.Style{
							FlexGrow: 1, MinWidth: core.Pt(46), Height: core.Pt(18),
							Direction: core.Column, JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{
							core.View{
								TestID: "volBar",
								Style: core.Style{
									Height: core.Pt(5), CornerRadius: 999,
									Background: core.RGB(cSurface2), Overflow: core.Hidden,
									Shadows: []core.BoxShadow{{Inset: true, Spread: 1, Color: colHairline()}},
								},
								Children: []core.Node{volFill},
							},
						},
					},
					base.Button{
						TestID: "btnVolIcon",
						OnPress: func(core.PressEvent) {
							st.ToggleMute()
						},
						Style: core.Style{
							Width: core.Pt(22), Height: core.Pt(22), CornerRadius: 6,
							AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
							Hover: &core.Style{Background: core.RGB(cSurface2)},
						},
						Children: []core.Node{
							core.Icon{
								SVGFunc: func() *core.SVG {
									if st.Muted().Get() {
										return lucide.VolumeX()
									}
									return lucide.Volume2()
								},
								StyleFunc: func() core.Style {
									c := colText2()
									if st.Muted().Get() {
										c = core.RGB(cStateWarn)
									}
									return core.Style{Width: core.Pt(15), Height: core.Pt(15), Color: c}
								},
							},
						},
					},
				},
			},
		},
	}
}

// progRow 是进度行：当前时间 — 进度轨 — 总时长。
func progRow(st Model) core.Node {
	var progRef core.Ref
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Position: core.Relative, ZIndex: 1},
		Children: []core.Node{
			core.Text{TestID: "timeNow", ContentFunc: func() string { return appmodel.ClockText(st.Elapsed().Get()) }, Style: mono10Text3()},
			core.View{
				TestID: "progHit",
				Ref:    &progRef,
				OnPress: func(e core.PressEvent) {
					if st.Ps() == nil {
						return
					}
					if b, ok := progRef.Bounds(); ok && b.Size.Width > 0 {
						frac := float32(e.Position.X) / float32(b.Size.Width)
						frac = max(0, min(1, frac))
						st.SeekTo(time.Duration(float64(frac) * float64(st.Total().Get())))
					}
				},
				OnPan: func(e core.PanEvent) {
					if st.Ps() == nil {
						return
					}
					b, ok := progRef.Bounds()
					if !ok || b.Size.Width <= 0 {
						return
					}
					frac := float32(e.Position.X) / float32(b.Size.Width)
					frac = max(0, min(1, frac))
					pos := time.Duration(float64(frac) * float64(st.Total().Get()))
					if e.Phase == core.GestureEnded { // R03② 松手才提交跳转
						st.SeekTo(pos)
						return
					}
					st.Elapsed().Set(pos) // 拖动中仅预览
				},
				Style: core.Style{
					FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(18),
					Direction: core.Column, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.View{
						TestID: "progress",
						Style: core.Style{
							Height: core.Pt(5), CornerRadius: 999,
							Background: core.RGB(cSurface2), Overflow: core.Hidden,
							Shadows: []core.BoxShadow{{Inset: true, Spread: 1, Color: colHairline()}},
						},
						Children: []core.Node{
							core.View{
								TestID: "progressFill",
								StyleFunc: func() core.Style {
									total := float64(st.Total().Get())
									if total <= 0 {
										total = float64(appmodel.FakeTotal)
									}
									frac := float32(float64(st.Elapsed().Get()) / total)
									if frac < 0 {
										frac = 0
									}
									if frac > 1 {
										frac = 1
									}
									return core.Style{
										Width: core.Pct(frac * 100), Height: core.Pt(5), CornerRadius: 999,
										Gradients: accentFill(),
									}
								},
							},
						},
					},
				},
			},
			core.Text{TestID: "timeTotal", ContentFunc: func() string { return appmodel.ClockText(st.Total().Get()) }, Style: mono10Text3()},
		},
	}
}
