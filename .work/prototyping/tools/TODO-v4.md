# v4 高保真补完 · 差距清单（审计结果 2026-12-27）

审计方式：`node tools/selfcheck.mjs`（headless Chrome + puppeteer-core，http://127.0.0.1:8931）
基线：47 通过 / 20 失败 + 1 条 pageerror。

## A. 需求缺口（03 表二 17:47 新两条）
| # | 缺口 | 位置 |
|---|---|---|
| A1 | 歌词仍是列表面板内的 tab（`#tabLyric` + `.l-lyric` 绝对定位覆盖层），未做右侧独立面板 | index.html / app-v4.css / ui-v4.js |
| A2 | 频谱仍是 32 根宽柱 + 峰值横线，无底部基线、无峰值保持点、暂停是衰减归零而非冻结 | js/spec.js |

## B. 实现缺陷（真 bug）
| # | 现象 | 根因 |
|---|---|---|
| B1 | 拖入非法/合法文件后 pageerror `t.size.toFixed` | dnd.intake 造的库外新曲缺 kbps/size，renderStatus 直接 toFixed |
| B2 | 关窗行为 tray：mini 面板瞬间被自己关掉 | tlClose 点击冒泡到 document 的「mac 失焦即关」逻辑 |
| B3 | 设置·音频改设备无「系统默认」提示 | changeDevice toast 未带设备名（R07 ①） |
| B4 | 页脚「恢复默认」无效 | 测试未点确认框 OK；同时 btnRestart 无图标不可点 |
| B5 | mini 面板被演示坞 #kdList 盖住 | .dock z-index 80 > .mini 50 |
| B6 | 列表仅显示约 3 行，行 3 以后被 .l-rows 裁切 → 拖行/双击/右键落在错误元素上 | 需 scrollIntoView（测试）+ 行高与窗口高度配比复核 |
| B7 | LED 已播显示 `01:23` 与其余处 `1:23` 不一致 | led-v4 hhmmss 补零 |
| B8 | 标题栏 #btnLyricBar / 工具条 #btnLyricPanel 无样式（.tb-panel 未定义） | app-v4.css |

## C. 自检脚本自身缺陷（需修脚本，非实现）
| # | 断言 | 问题 |
|---|---|---|
| C1 | 播放/暂停按钮态 | 期望写反（pause→'playing'） |
| C2 | LED 画布实像素 | 只数红通道 >120，青绿 accent 红通道本就低 |
| C3 | marquee | 先 set 长文本再 play()，play 触发 renderStatus 覆盖回短曲名 |
| C4 | 恢复默认队列 | `store` 未在浏览器作用域（应 SW.store） |
| C5 | quit 关窗行为 | 末尾 `SW.store && 0;` 写在 Node 作用域 → ReferenceError |
| C6 | mini 三端 × 3 | `before` 闭包进 evaluate（浏览器无此变量） |
| C7 | 拖行/遮罩合法 | 同上，`before` 闭包 |
| C8 | 右键菜单 | 行被裁切 → 找不到菜单项后 `mi.click()` 抛错 |
| C9 | 恢复默认（页脚） | dismissModal 不点 OK，confirm Promise 悬挂 |
| C10 | 歌词 tab 断言 | 需整体改写为「独立面板显隐 + 跟随 + 点行 seek + 恢复跟随」 |
| C11 | 频谱衰减归零断言 | 新基线为「暂停冻结」，需改写 |

## D. 文档
- README：v4 说明 + R01–R20 映射需按「独立歌词面板 / TTPlayer 频谱」更新，加变更记录。
- tools/shoot.mjs：仍是 rev.1 选择器（`[data-view="lyric"]`、`#segPage`、`#btnMenuBar`…），需适配 v4 但**不执行截图**。
