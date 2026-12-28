/* v4 高保真原型自检（headless Chrome + puppeteer-core）
   用法：node tools/selfcheck.mjs            （默认 http://127.0.0.1:8931/index.html）
        SELFCHECK_URL=file:///path/to/index.html node tools/selfcheck.mjs
   依赖：puppeteer-core（与 tools/shoot.mjs 同源启动方式；本机装在 /tmp/shoottmp）
   覆盖：双面板骨架 + 独立歌词面板（03 表二 #5）+ TTPlayer 式频谱（细柱/基线/峰值点/暂停冻结）
        + rev.1 全部交互资产（四模式/seek/音量/LED/marquee/搜索/排序/拖行/拖入/右键/
          设置五组/关窗三选/mini 三端/快捷键录制冲突/R17–R20/主题/三端壳/持久化/空态/扫描态）
   退出码：0＝全部通过且无 console/pageerror。
*/
import puppeteer from 'puppeteer-core';

const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const BASE = process.env.SELFCHECK_URL || 'http://127.0.0.1:8931/index.html';
const browser = await puppeteer.launch({ executablePath: CHROME, headless: 'shell', args: ['--no-sandbox', '--hide-scrollbars', '--force-color-profile=srgb'], protocolTimeout: 240000 });
const page = await browser.newPage();
await page.setViewport({ width: 1600, height: 1000, deviceScaleFactor: 2 });
const errs = [];
page.on('pageerror', (e) => errs.push('PAGEERR ' + e.message));
page.on('console', (m) => { if (['error', 'warning'].includes(m.type())) errs.push(m.type() + ': ' + m.text()); });
page.on('requestfailed', (r) => errs.push('REQFAIL ' + r.url()));
const ext = [];
page.on('request', (r) => { if (!/^(data:|about:)/.test(r.url()) && !r.url().startsWith(BASE.slice(0, BASE.lastIndexOf('/'))) ) ext.push(r.url()); });

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const ev = (fn, ...a) => page.evaluate(fn, ...a);
let pass = 0; const results = [];
async function T(name, fn) {
  try {
    const r = await fn();
    if (r === true) { pass++; results.push([name, '✓', '']); console.log('  ✓ ' + name); }
    else { results.push([name, '✗', String(r)]); console.log('  ✗ ' + name + '  → ' + r); }
  } catch (e) { results.push([name, '✗ (throw)', e.message]); console.log('  ✗ ' + name + '  THROW ' + e.message); }
}
const dismissModal = async (ok = true) => {
  await ev((v) => {
    const m = document.getElementById('modalMask');
    if (!m.classList.contains('on')) return;
    const b = m.querySelector(v ? '[data-x="1"]' : '[data-x="0"]');
    if (b) b.click(); else { m.classList.remove('on'); document.getElementById('modal').innerHTML = ''; }
  }, ok);
  await wait(150);
};
const rowVisible = async (sel) => { await ev((s) => { const e = document.querySelector(s); if (e) e.scrollIntoView({ block: 'center' }); }, sel); await wait(160); };
/* CDP 合成 dblclick：第二次按下需带 clickCount=2（page.mouse.click({clickCount:2}) 不产生 dblclick 事件） */
const dblAt = async (x, y) => { await page.mouse.move(x, y); await page.mouse.down(); await page.mouse.up(); await wait(60); await page.mouse.down({ clickCount: 2 }); await page.mouse.up({ clickCount: 2 }); };
const toasts = () => ev(() => [...document.querySelectorAll('#toasts .toast')].map((t) => t.textContent));

await page.goto(BASE, { waitUntil: 'networkidle0' });
await ev(() => localStorage.clear());
await page.reload({ waitUntil: 'networkidle0' });
await wait(2600);

/* ============ A. v6 骨架：四区域 + 磁吸（03 表二 #10） ============ */
console.log('\n【A】四区域骨架（播放 / 列表 / 歌词 ＋ 设置独立小窗）');
await T('组合面板默认 420×660（420×660 起可缩放，R14）', () => ev(() => { const w = document.getElementById('win'); return (w.offsetWidth === 420 && w.offsetHeight === 660) || 'actual ' + w.offsetWidth + '×' + w.offsetHeight; }));
await T('播放区域：封面/曲名/作者/标签/♥收藏/LCD时钟/频谱/五圆钮/音量/进度 全在 panelNow 内', () => ev(() => {
  const p = document.getElementById('panelNow');
  const ids = ['coverBox', 'niArtist', 'btnFav', 'mqBox', 'specMain', 'btnShuffle', 'btnPrev', 'btnPlay', 'btnNext', 'btnMode', 'progress', 'volBar', 'timeNow', 'timeTotal'];
  const miss = ids.filter((i) => !p.contains(document.getElementById(i)));
  return miss.length ? 'missing in panelNow: ' + miss : true;
}));
await T('列表区域：tab 行/汇总/列头/双行条目/底部条(+−↑↓·快速搜索·Fx·歌词秀) 全在 panelList 内', () => ev(() => {
  const p = document.getElementById('panelList');
  const ids = ['tabs', 'tabFav', 'tabLibrary', 'lmSum', 'lmSize', 'listHead', 'listBody', 'quickInput', 'btnTbAdd', 'btnTbRemove', 'btnTbUp', 'btnTbDown', 'btnLyricPanel'];
  const miss = ids.filter((i) => !p.contains(document.getElementById(i)));
  return miss.length ? 'missing in panelList: ' + miss : true;
}));
await T('Fx 钮已删除（03 表二 #12：2026-12-28 确认不保留）', () => ev(() => !document.getElementById('btnFx') && !document.getElementById('nowSub') ? true : 'residue'));
await T('歌词区域＝独立小窗（frame1）：自带标题栏「歌词名称/作者」+ 磁吸圆点', () => ev(() => {
  const reg = document.getElementById('regLyric'), win = document.getElementById('win');
  if (!reg || win.contains(reg)) return 'lyric region missing / inside win';
  const bar = document.getElementById('barLyric');
  const r = reg.getBoundingClientRect(), w = win.getBoundingClientRect(), b = bar.getBoundingClientRect();
  return (r.left >= w.right - 1 && r.width >= 200 && Math.round(b.height) === 34 && bar.contains(document.getElementById('btnDockLyric')) && (document.getElementById('lyricBarTitle').textContent || '').length > 0)
    || 'reg=' + JSON.stringify([Math.round(r.left), Math.round(r.width)]) + ' winRight=' + Math.round(w.right) + ' barH=' + Math.round(b.height);
}));
await T('第 4 区域＝设置独立小窗（不在任何 frame 内，默认隐藏）', () => ev(() => { const w = document.getElementById('settingsWin'); return ![...document.querySelectorAll('.frame')].some((f) => f.contains(w)) && w.hidden === true; }));
await T('三区各自带可隐藏标题栏 + 磁吸钮 + 缝上分离钮', () => ev(() => {
  const need = [['regNow', 'titlebar', 'btnDockNow'], ['regList', 'barList', 'btnDockList'], ['regLyric', 'barLyric', 'btnDockLyric']];
  const bad = need.filter(([reg, bar, btn]) => { const r = document.getElementById(reg); return !(r.contains(document.getElementById(bar)) && r.contains(document.getElementById(btn)) && r.querySelector('.seam')); });
  return bad.length === 0 || 'bad=' + bad.map((b) => b[0]);
}));
await T('v6.3：播放区设备行已删除（无 #chipRow；设备信息在 设置·音频）', () => ev(() => !document.getElementById('chipRow')));
await T('曲目行=双行（标题+艺术家·专辑）+格式+时长；当前行高亮存在', () => ev(() => {
  const r = document.querySelector('#listBody .row.current');
  return !!(r && r.querySelector('.nm b') && r.querySelector('.nm span') && r.querySelector('.fm') && r.querySelector('.dur'));
}));
await T('交替纹（.row.alt 存在且随设置开关）', () => ev(() => {
  const alt = document.querySelectorAll('#listBody .row.alt').length;
  return (alt > 0 && document.getElementById('win').dataset.zebra === 'true') || 'alt=' + alt;
}));
await T('图标全部内联 SVG，应用窗内无 emoji 图标', () => ev(() => {
  const scope = ['#win', '#settingsWin', '#mini', '#regLyric', '#frame1'];
  const emoji = /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{FE0F}▶⇚⇛‖⏏☰]/u;
  const bad = [];
  scope.forEach((sel) => document.querySelectorAll(sel + ' button, ' + sel + ' .badge, ' + sel + ' .chip').forEach((b) => {
    const own = [...b.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('');
    if (emoji.test(own)) bad.push(b.id || b.className);
  }));
  const svgN = document.querySelectorAll('.frame svg, #settingsWin svg').length;
  return (bad.length === 0 && svgN > 20) || 'bad=' + JSON.stringify(bad) + ' svg=' + svgN;
}));

/* ============ A2. v6 磁吸状态机（03 表二 #10 · 本次核心） ============ */
console.log('\n【A2】磁吸：合并 / 内层标题栏隐藏 / 分离 / 预设 / 持久化 / 拖近吸附');
const barH = (id) => ev((x) => Math.round(document.getElementById(x).getBoundingClientRect().height), id);
await T('默认组合＝播放+列表磁吸（一个外框），歌词独立成窗', () => ev(() => {
  const g = SW.dock.layout().map((x) => x.join('+')).join('|');
  return (g === 'now+list|lyric' && document.getElementById('regList').parentElement.id === 'fBody0' && document.getElementById('regLyric').parentElement.id === 'fBody1') || 'layout=' + g;
}));
await T('磁吸后内层标题栏隐藏（用户原话：列表区域的页面标题栏就不显示了）', async () => {
  await ev(() => SW.dock.preset('nl')); await wait(500);
  const h = await barH('barList');
  const collapsed = await ev(() => getComputedStyle(document.getElementById('barList')).height === '0px' && document.getElementById('regList').dataset.dock === 'merged');
  return (h === 0 && collapsed) || 'barList height=' + h;
});
await T('合并只剩首位统一标题栏 + 一条发丝分隔线（列表区顶边 hairline）', () => ev(() => {
  const win = document.getElementById('win');
  const bars = [...win.querySelectorAll('.r-bar')].filter((b) => b.getBoundingClientRect().height > 0);
  const list = document.getElementById('regList');
  const sep = getComputedStyle(list).borderTopWidth, sepC = getComputedStyle(list).borderTopColor;
  const hair = getComputedStyle(document.getElementById('titlebar')).borderBottomWidth;
  return (bars.length === 1 && bars[0].id === 'titlebar' && parseFloat(sep) <= 1 && parseFloat(hair) >= 1) || 'bars=' + bars.map((b) => b.id) + ' sep=' + sep + '/' + sepC + ' hair=' + hair;
}));
await T('合并区顶边有「分离」钮（hover 出现，点击回独立窗口）', async () => {
  const st = await ev(() => { const b = document.querySelector('#regList .seam'); return [!!b, b.hidden, b.dataset.undock]; });
  await ev(() => document.querySelector('#regList .seam').click()); await wait(600);
  const after = await ev(() => [SW.dock.layout().map((x) => x.join('+')).join('|'), document.getElementById('regList').parentElement.id, Math.round(document.getElementById('barList').getBoundingClientRect().height)]);
  return (st[0] && st[1] === false && st[2] === 'list' && after[0] === 'now|list|lyric' && after[1] === 'fBody1' && after[2] === 34) || 'st=' + st + ' after=' + after;
});
await T('分离后列表区域自带标题栏与小窗阴影（独立形态可拖）', () => ev(() => {
  const f = document.getElementById('regList').closest('.frame');
  const cs = getComputedStyle(f);
  return (f.id !== 'win' && parseFloat(cs.boxShadow.split('rgba').length > 1 ? '1' : cs.boxShadow === 'none' ? '0' : '1') === 1 && f.dataset.regions === 'list') || 'frame=' + f.id + ' shadow=' + cs.boxShadow.slice(0, 24);
}));
await T('磁吸钮可反向合并（列表标题栏「磁吸」钮 → 并入播放区域）', async () => {
  await page.click('#btnDockList'); await wait(600);
  const st = await ev(() => [SW.dock.layout().map((x) => x.join('+')).join('|'), Math.round(document.getElementById('barList').getBoundingClientRect().height), document.getElementById('btnDockList').classList.contains('on')]);
  return (st[0] === 'now+list|lyric' && st[1] === 0 && st[2]) || 'st=' + st;
});
await T('组合预设「全部独立」：三区各成小窗，各自标题栏可见', async () => {
  await page.click('#segDock button[data-dock="sep"]'); await wait(700);
  const st = await ev(() => [SW.dock.layout().map((x) => x.join('+')).join('|'), ['titlebar', 'barList', 'barLyric'].map((id) => Math.round(document.getElementById(id).getBoundingClientRect().height)), [...document.querySelectorAll('.frame')].filter((f) => !f.hidden).length]);
  return (st[0] === 'now|list|lyric' && st[1].every((h) => h === 34) && st[2] === 3) || 'st=' + JSON.stringify(st);
});
await T('组合预设「播放+列表+歌词」：三区并成一个面板，只剩一条统一标题栏', async () => {
  await page.click('#segDock button[data-dock="all"]'); await wait(700);
  const st = await ev(() => {
    const win = document.getElementById('win');
    const bars = [...win.querySelectorAll('.r-bar')].filter((b) => b.getBoundingClientRect().height > 0);
    return [SW.dock.layout().map((x) => x.join('+')).join('|'), bars.map((b) => b.id).join(','), [...win.querySelectorAll('.f-body > .region')].filter((r) => !r.hidden).map((r) => r.dataset.region).join('+'), document.querySelectorAll('.frame:not([hidden])').length];
  });
  return (st[0] === 'now+list+lyric' && st[1] === 'titlebar' && st[3] === 1) || 'st=' + JSON.stringify(st);
});
await T('独立窗口可拖动位置（沿用拖壳逻辑，位置持久化）', async () => {
  await page.click('#segDock button[data-dock="sep"]'); await wait(700);
  const f = await ev(() => { const el = document.getElementById('regList').closest('.frame'); el.id = el.id; const r = el.getBoundingClientRect(); return [r.x + 20, r.y + 16, el.id]; });
  await page.mouse.move(f[0], f[1]); await page.mouse.down(); await page.mouse.move(f[0] + 120, f[1] + 60, { steps: 8 }); await page.mouse.up(); await wait(400);
  const st = await ev(() => { const el = document.getElementById('regList').closest('.frame'); return [el.style.left, el.style.top, Object.keys(SW.store.get().ui.framePos).length]; });
  return (parseFloat(st[0]) > 0 && parseFloat(st[1]) > 0 && st[2] >= 1) || 'st=' + JSON.stringify(st);
});
await T('拖近吸附：独立窗拖到组合边缘 ≤24px → 蓝色指示线 → 松手合并', async () => {
  await ev(() => { SW.dock.preset('nl'); SW.store.update('ui', (x) => Object.assign({}, x, { framePos: {} })); SW.ui.renderChrome(); }); await wait(500);
  const start = await ev(() => { const r = document.getElementById('frame1').getBoundingClientRect(); return [r.x + 20, r.y + 16]; });
  const gap0 = await ev(() => Math.round(document.getElementById('frame1').getBoundingClientRect().left - document.getElementById('win').getBoundingClientRect().right));
  await page.mouse.move(start[0], start[1]); await page.mouse.down();
  await page.mouse.move(start[0] - (gap0 - 10), start[1], { steps: 10 }); await wait(160);
  const line = await ev(() => { const l = document.getElementById('snapLine'); const r = l.getBoundingClientRect(); return [l.classList.contains('on'), l.classList.contains('v'), Math.round(r.height)]; });
  await page.mouse.up(); await wait(700);
  const after = await ev(() => [SW.dock.layout().map((x) => x.join('+')).join('|'), document.getElementById('snapLine').classList.contains('on')]);
  await ev(() => { SW.dock.preset('nl'); SW.store.update('ui', (x) => Object.assign({}, x, { framePos: {} })); SW.ui.renderChrome(); }); await wait(400);
  return (gap0 > 24 && line[0] && line[1] && line[2] > 100 && after[0] === 'now+list+lyric' && !after[1]) || 'gap0=' + gap0 + ' line=' + line + ' after=' + after;
});
await T('磁吸布局持久化：刷新后保持组合形态（R14）', async () => {
  await ev(() => { SW.dock.set([['now', 'list'], ['lyric']]); SW.store.persist(); }); await wait(900);
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2400);
  const st = await ev(() => [SW.dock.layout().map((x) => x.join('+')).join('|'), Math.round(document.getElementById('barList').getBoundingClientRect().height), document.getElementById('regLyric').closest('.frame').id, document.getElementById('segDock').querySelector('[aria-pressed="true"]').dataset.dock]);
  return (st[0] === 'now+list|lyric' && st[1] === 0 && st[2] === 'frame1' && st[3] === 'nl') || 'st=' + JSON.stringify(st);
});
await T('磁吸/分离动画 200ms（标题栏折叠过渡 + 面板滑入）', () => ev(() => {
  const bar = getComputedStyle(document.getElementById('barList')).transitionDuration;
  const reg = getComputedStyle(document.querySelector('.region[data-dock="merged"]')).animationDuration || '';
  return (bar.indexOf('0.2s') >= 0 && (reg === '' || reg.indexOf('0.2s') >= 0)) || 'bar=' + bar + ' anim=' + reg;
}));
await T('列表区域隐藏（F2）与磁吸正交：合并态隐藏 → 外框只剩播放区域并贴合', async () => {
  await ev(() => { SW.dock.preset('nl'); SW.ui.togglePanel(); }); await wait(600);
  const st = await ev(() => [document.getElementById('regList').hidden, document.getElementById('win').dataset.regions, document.getElementById('win').dataset.fit, document.getElementById('win').getBoundingClientRect().height < 400]);
  await ev(() => { SW.ui.togglePanel(); }); await wait(400);
  const back = await ev(() => document.getElementById('win').dataset.regions);
  return (st[0] && st[1] === 'now' && st[2] === '1' && st[3] && back === 'now+list') || 'st=' + JSON.stringify(st) + ' back=' + back;
});
await T('三区标题栏磁吸钮 + 统一标题栏磁吸钮均在位（图标内联 SVG）', () => ev(() => {
  const ids = ['btnDockNow', 'btnDockList', 'btnDockLyric'];
  return ids.every((i) => document.getElementById(i).querySelector('svg')) || 'missing svg';
}));

/* ============ B. 播放内核 ============ */
console.log('\n【B】播放内核');
await T('四模式循环：order→repeat→one→shuffle→order（点 btnMode）', async () => {
  await ev(() => SW.player.setMode('order')); await wait(120);
  const seq = [];
  for (let i = 0; i < 4; i++) { await page.click('#btnMode'); await wait(140); seq.push(await ev(() => SW.store.get().play.mode)); }
  return seq.join(',') === 'repeat,one,shuffle,order' || 'seq=' + seq;
});
await T('模式钮图标随模式变化（list-ordered/repeat/repeat-1/shuffle）', async () => {
  const seen = [];
  for (const m of ['order', 'repeat', 'one', 'shuffle']) { await ev((x) => SW.player.setMode(x), m); await wait(120); seen.push(await ev(() => document.querySelector('#btnMode svg').innerHTML.length)); }
  return new Set(seen).size >= 3 || 'path len set=' + JSON.stringify(seen);
});
await T('seek：点进度轨道 50% → pos 更新（R03 ②）', async () => {
  await ev(() => SW.player.playTrack('t01', { pos: 0, playing: true })); await wait(400);
  const box = await page.$eval('#progress', (e) => { const r = e.getBoundingClientRect(); return [r.x, r.y + r.height / 2, r.width]; });
  await page.mouse.click(box[0] + box[2] * 0.5, box[1]); await wait(350);
  const pos = await ev(() => SW.store.get().play.pos);
  return (pos > 110 && pos < 145) || 'pos=' + pos;
});
await T('音量：点音量轨道 30% → volume；滚轮 +5', async () => {
  const box = await page.$eval('#volBar', (e) => { const r = e.getBoundingClientRect(); return [r.x, r.y + r.height / 2, r.width]; });
  await page.mouse.click(box[0] + box[2] * 0.3, box[1]); await wait(250);
  const v1 = await ev(() => SW.store.get().play.volume);
  await page.mouse.move(box[0] + box[2] * 0.3, box[1]);
  await page.mouse.wheel({ deltaY: -120 }); await wait(250);
  const v2 = await ev(() => SW.store.get().play.volume);
  return (v1 >= 25 && v1 <= 35 && v2 === v1 + 5) || 'v1=' + v1 + ' v2=' + v2;
});
await T('静音/恢复（图标 volume-x）', async () => {
  await page.click('#btnVolIcon'); await wait(200);
  const m = await ev(() => [SW.store.get().play.muted, document.querySelector('#btnVolIcon svg').innerHTML.includes('m22 9')]);
  await page.click('#btnVolIcon'); await wait(200);
  const u = await ev(() => !SW.store.get().play.muted);
  return (m[0] && m[1] && u) || 'muted=' + m + ' restore=' + u;
});
await T('播放/暂停按钮态 + data-state 切换', async () => {
  await ev(() => SW.player.pause()); await wait(200);
  const a = await ev(() => document.getElementById('btnPlay').dataset.state + ':' + document.querySelector('#btnPlay svg').innerHTML.includes('polygon'));
  await ev(() => SW.player.play()); await wait(200);
  const b = await ev(() => document.getElementById('btnPlay').dataset.state + ':' + document.querySelector('#btnPlay svg').innerHTML.includes('rect'));
  return (a === 'paused:true' && b === 'playing:true') || a + ' | ' + b;
});

/* ============ C. LED / marquee / 频谱（TTPlayer 式） ============ */
console.log('\n【C】LED 时钟 · marquee · TTPlayer 式频谱');
await T('v6.2：LED 时钟行已删除（无 #ledClock/#ledCanvas，设置无数字时钟行）', () => ev(() => !document.getElementById('ledClock') && !document.getElementById('ledCanvas') && !document.getElementById('nowMeta') && !document.getElementById('fmtBadge')));
await T('v6.2：频谱＝播放区域背景（.spec-bg 绝对铺满 panelNow，内容 z-index 在上）', () => ev(() => {
  const b = document.getElementById('specBox'), pn = document.getElementById('panelNow');
  const cs = getComputedStyle(b), cps = getComputedStyle(pn);
  return (pn.contains(b) && cs.position === 'absolute' && cps.position === 'relative' && b.getBoundingClientRect().width >= pn.getBoundingClientRect().width - 2) || 'bad';
}));
await T('v6.2：进度行时间仍可用（timeNow/timeTotal 随 seek 更新）', async () => {
  await ev(() => { SW.player.setTrack('t01', { pos: 83, playing: true }); });
  await wait(350);
  return await ev(() => document.getElementById('timeNow').textContent) === '1:23' || 't=' + await ev(() => document.getElementById('timeNow').textContent);
});
await T('v6.2 严格图：信息列内五钮（随机/上一/播放/下一/循环）+音量滑轨+喇叭，无停止/重复附加钮', () => ev(() => {
  const row = document.querySelector('.now-ctrl');
  return !!(row && row.querySelector('#btnShuffle') && row.querySelector('#btnPrev') && row.querySelector('#btnPlay') && row.querySelector('#btnNext') && row.querySelector('#btnMode') && row.querySelector('#volBar') && !row.querySelector('#btnStop') && !row.querySelector('#btnRepeat')) || 'ctrl row mismatch';
}));
await T('marquee：长曲名可滚动 + 播放中位移>0 + 暂停回起点', async () => {
  await ev(() => {
    SW.player.playTrack('t01', { pos: 40, playing: true });
    const keep = SW.ui.renderStatus;
    SW.ui.renderStatus = function () { keep.call(SW.ui); SW.marquee.set('这是一首名字非常非常长的曲子用于触发跑马灯滚动滚动滚动'); };
    SW.marquee.set('这是一首名字非常非常长的曲子用于触发跑马灯滚动滚动滚动');
    SW.player.play();
  });
  await wait(2600);
  const sc = await ev(() => document.getElementById('mqBox').dataset.scrollable);
  const d1 = await ev(() => SW.marquee.offset());
  await ev(() => SW.player.pause()); await wait(400);
  const d2 = await ev(() => SW.marquee.offset());
  await ev(() => SW.ui.renderStatus());
  return (sc === 'true' && d1 > 8 && d2 === 0) || 'scrollable=' + sc + ' d1=' + d1 + ' d2=' + d2;
});
await T('频谱样式：柱数 ≥40 且柱宽 ≤2px（TTPlayer 密集细柱）', async () => {
  await ev(() => { SW.store.set({ settings: { spectrum: 'on' } }); SW.player.playTrack('t03', { pos: 20, playing: true }); });
  await wait(1400);
  const st = await ev(() => [SW.spec.bars(), SW.spec.barW(), SW.spec.running(), SW.spec.frames(), SW.spec.level()]);
  return (st[0] >= 40 && st[1] <= 2 && st[2] && st[3] > 0 && st[4] > 0.1) || 'bars=' + st[0] + ' barW=' + st[1] + ' running=' + st[2] + ' frames=' + st[3] + ' level=' + st[4];
});
await T('频谱样式：底部 1px 基线（横贯暗亮线）', () => ev(() => {
  const c = document.getElementById('specMain'); const ctx = c.getContext('2d');
  const y = c.height - 1;
  const d = ctx.getImageData(0, y, c.width, 1).data;
  const light = document.documentElement.dataset.theme === 'light';
  let hit = 0;
  for (let i = 0; i < d.length; i += 4) {
    if (d[i + 3] === 0) continue;
    if (light ? (d[i] < 200 && d[i + 1] < 200) : (d[i] > 120 && d[i + 1] > 120)) hit++;
  }
  return hit > d.length / 4 * 0.5 || 'baseline hit=' + hit + '/' + (d.length / 4) + ' light=' + light;
}));
await T('频谱样式：柱顶峰值保持小点存在', async () => {
  await ev(() => SW.player.play());
  await wait(1200);
  const pk = await ev(() => { let n = 0; for (let i = 0; i < SW.spec.bars(); i++) if (SW.spec.peak(i) > SW.spec.val(i) + 0.02) n++; return [n, SW.spec.bars()]; });
  return (pk[0] >= 3) || 'peaks above bars=' + pk[0] + '/' + pk[1];
});
await T('v6.5 频谱浓度：柱体半透明且色阶青绿系（非实心深红），不抢前景视觉', async () => {
  await ev(() => { SW.store.set({ settings: { spectrum: 'on', theme: 'light' } }); SW.system.applyTheme(); SW.player.playTrack('t03', { pos: 20, playing: true }); SW.player.play(); });
  await wait(1000);
  return await ev(() => {
    const c = document.getElementById('specMain');
    const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
    let maxA = 0, opaque = 0, teal = 0, redish = 0;
    for (let i = 0; i < d.length; i += 4) {
      const a = d[i + 3]; if (a < 8) continue;
      if (a > maxA) maxA = a;
      if (a > 120) opaque++;
      if (d[i + 1] > d[i] + 15 && d[i + 2] > d[i] + 10) teal++;
      if (d[i] > d[i + 1] + 20) redish++;
    }
    return (maxA >= 12 && maxA <= 110 && opaque === 0 && teal > 200 && redish < 20) ||
      'maxA=' + maxA + ' opaque=' + opaque + ' teal=' + teal + ' redish=' + redish;
  });
});
await T('频谱启停：暂停＝冻结（柱高不变、帧继续），播放＝推进', async () => {
  await ev(() => SW.player.play()); await wait(900);
  const a = await ev(() => Array.from({ length: SW.spec.bars() }, (_, i) => +SW.spec.val(i).toFixed(4)));
  await ev(() => SW.player.pause()); await wait(900);
  const b = await ev(() => [Array.from({ length: SW.spec.bars() }, (_, i) => +SW.spec.val(i).toFixed(4)), SW.spec.frozen(), SW.spec.running()]);
  const same = a.length === b[0].length && a.every((v, i) => Math.abs(v - b[0][i]) < 1e-6);
  return (same && b[1] && b[2]) || 'frozen=' + b[1] + ' running=' + b[2] + ' same=' + same;
});
await T('频谱 off（F1 三态）：canvas 只剩屏底+基线，data-spec=off', async () => {
  await ev(() => { SW.store.set({ settings: { spectrum: 'on' } }); SW.ui.toggleSpectrum(); SW.ui.toggleSpectrum(); }); await wait(400);
  const st = await ev(() => [SW.store.get().settings.spectrum, document.getElementById('win').dataset.spec]);
  const px = await ev(() => { const c = document.getElementById('specMain'); const d = c.getContext('2d').getImageData(0, 0, c.width, Math.round(c.height * 0.6)).data; let bright = 0; for (let i = 0; i < d.length; i += 4) if (d[i] > 90 && d[i + 1] > 120) bright++; return bright; });
  await ev(() => SW.store.set({ settings: { spectrum: 'on' } }));
  return (st[0] === 'off' && st[1] === 'off' && px === 0) || 'st=' + st + ' brightpx=' + px;
});
await T('封面取色 → --accent 为派生色（不铺底）', async () => {
  await ev(() => SW.player.playTrack('t03'));
  await wait(2400);
  const a = await ev(() => getComputedStyle(document.documentElement).getPropertyValue('--accent').trim());
  const st = await ev(() => [getComputedStyle(document.querySelector('.panel-now')).backgroundColor, getComputedStyle(document.getElementById('win')).backgroundColor]);
  return (/rgb\(/.test(a) && st[0].startsWith('rgb(') && st[1].startsWith('rgb(')) || 'accent=' + a + ' panelBg=' + st;
});

/* ============ D. 歌词秀独立面板（03 表二 #5） ============ */
console.log('\n【D】歌词秀独立面板');
await T('恢复默认队列 + 队列视图', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue', search: '' } }); SW.ui.renderAll(); });
  await wait(300);
  return (await ev(() => document.querySelectorAll('#listBody .row').length)) === 7 || 'rows!=7';
});
await T('歌词区域显隐：L / 底部「歌词秀」钮 / 区域 ✕ 三处可切换（外框随之隐藏）', async () => {
  await ev(() => { SW.ui.toggleLyricPanel(true); SW.player.playTrack('t01', { pos: 40, playing: true }); }); await wait(400);
  const on = await ev(() => { const c = document.getElementById('regLyric'); return [c.hidden === false, document.getElementById('frame1').hidden === false, c.getBoundingClientRect().width]; });
  await page.click('#btnLyricClose'); await wait(400);
  const off = await ev(() => { const c = document.getElementById('regLyric'); return [c.hidden === true, document.getElementById('frame1').hidden === true, document.getElementById('win').offsetWidth]; });
  await page.click('#btnLyricPanel'); await wait(350);
  const viaTool = await ev(() => document.getElementById('regLyric').hidden === false);
  await page.click('#btnLyricPanel'); await wait(300);
  await page.keyboard.press('KeyL'); await wait(400);
  const back = await ev(() => [document.getElementById('regLyric').hidden === false, SW.store.get().ui.lyricOpen]);
  return (on[0] && on[1] && on[2] >= 200 && off[0] && off[1] && off[2] === 420 && viaTool && back[0] && back[1]) || 'on=' + on + ' off=' + off + ' tool=' + viaTool + ' back=' + back;
});
await T('面板内当前行居中高亮 + 上下渐隐遮罩 + 已唱/未唱透明度', async () => {
  await ev(() => { SW.ui.toggleLyricPanel(true); SW.player.setTrack('t01', { pos: 62, playing: true }); }); await wait(600);
  const st = await ev(() => {
    const cur = document.querySelector('#paneLyric .lyric-row.cur');
    const win = document.getElementById('lyricWin');
    if (!cur || !win) return null;
    const cr = cur.getBoundingClientRect(), wr = win.getBoundingClientRect();
    const past = document.querySelector('#paneLyric .lyric-row.past');
    const next = document.querySelector('#paneLyric .lyric-row.next');
    return {
      n: document.querySelectorAll('#paneLyric .lyric-row').length,
      off: Math.round(cr.top + cr.height / 2 - (wr.top + wr.height / 2)),
      curO: +getComputedStyle(cur).opacity,
      pastO: past ? +getComputedStyle(past).opacity : 1,
      nextO: next ? +getComputedStyle(next).opacity : 1,
      fade: document.querySelectorAll('#regLyric .lc-fade').length,
    };
  });
  return (st && st.n >= 15 && Math.abs(st.off) <= 2 && st.curO === 1 && st.pastO < 0.4 && st.nextO > st.pastO && st.fade === 2) || JSON.stringify(st);
});
await T('点行 seek（R10 ②）', async () => {
  await ev(() => { SW.ui.toggleLyricPanel(true); SW.player.setTrack('t01', { pos: 10, playing: true }); }); await wait(700);
  const sel = '#paneLyric .lyric-row[data-t="68"]';
  const b = await (await page.$(sel)).boundingBox();
  await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2); await wait(400);
  const pos = await ev(() => SW.store.get().play.pos);
  return (pos >= 67.5 && pos < 72) || 'pos=' + pos;
});
await T('手滚出「恢复跟随」→ 点按钮恢复跟随', async () => {
  await ev(() => { SW.ui.toggleLyricPanel(true); SW.player.setTrack('t01', { pos: 100, playing: true }); }); await wait(700);
  const box = await ev(() => { const r = document.getElementById('lyricWin').getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; });
  await page.mouse.move(box[0], box[1]);
  await page.mouse.wheel({ deltaY: 220 }); await wait(300);
  const a = await ev(() => [SW.lyric.isManual(), document.getElementById('followBtn').classList.contains('on'), document.querySelector('#lqFollow').classList.contains('manual')]);
  await page.click('#followBtn'); await wait(300);
  const b = await ev(() => [SW.lyric.isManual(), document.getElementById('followBtn').classList.contains('on')]);
  return (a[0] && a[1] && a[2] && b[0] === false && b[1] === false) || 'manual=' + a + ' restored=' + b;
});
await T('手滚后 3s 自动恢复跟随', async () => {
  await ev(() => SW.ui.toggleLyricPanel(true)); await wait(300);
  const c = await ev(() => { const r = document.getElementById('lyricWin').getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; });
  await page.mouse.move(c[0], c[1]);
  await page.mouse.wheel({ deltaY: 160 }); await wait(300);
  const a = await ev(() => SW.lyric.isManual());
  await wait(3400);
  const b = await ev(() => [SW.lyric.isManual(), document.getElementById('followBtn').classList.contains('on')]);
  return (a === true && b[0] === false && b[1] === false) || 'manualFirst=' + a + ' after=' + b;
});
await T('切歌/seek 后面板立即跳位跟随（R10 ②）', async () => {
  await ev(() => { SW.player.playTrack('t16', { pos: 120, playing: true }); }); await wait(700);
  const st = await ev(() => {
    const cur = document.querySelector('#paneLyric .lyric-row.cur');
    const win = document.getElementById('lyricWin');
    if (!cur || !win) return null;
    const cr = cur.getBoundingClientRect(), wr = win.getBoundingClientRect();
    return { t: cur.textContent, off: Math.round(cr.top + cr.height / 2 - (wr.top + wr.height / 2)), foot: document.getElementById('lqFoot').textContent };
  });
  return (st && Math.abs(st.off) <= 2 && st.foot.includes('行')) || JSON.stringify(st);
});
await T('无歌词曲目 → 面板显示提示卡，不报错（R10 ③）', async () => {
  await ev(() => SW.player.playTrack('t02')); await wait(500);
  const st = await ev(() => [document.querySelectorAll('#paneLyric .lyric-empty').length, document.getElementById('lqFoot').textContent.includes('无歌词'), document.getElementById('regLyric').hidden]);
  return (st[0] === 1 && st[1] && st[2] === false) || JSON.stringify(st);
});
await T('面板显隐状态持久化（R14）', async () => {
  await ev(() => { SW.ui.toggleLyricPanel(false); SW.store.persist(); }); await wait(900);
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2400);
  const st = await ev(() => [document.getElementById('regLyric').hidden, SW.store.get().ui.lyricOpen]);
  await ev(() => { SW.ui.toggleLyricPanel(true); SW.store.persist(); }); await wait(600);
  return (st[0] === true && st[1] === false) || JSON.stringify(st);
});

/* ============ E. 列表面板交互 ============ */
console.log('\n【E】列表面板');
await T('快速搜索：输入即过滤 + 命中计数 + 高亮 + Esc 清空', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue', search: '' } }); SW.ui.renderAll(); });
  await page.click('#quickInput'); await page.keyboard.type('夜'); await wait(350);
  const a = await ev(() => [document.querySelectorAll('#listBody .row').length, document.getElementById('quickCount').textContent.includes('命中'), document.querySelectorAll('#listBody .hit').length]);
  await page.keyboard.press('Escape'); await wait(250);
  const b = await ev(() => document.querySelectorAll('#listBody .row').length);
  return (a[0] < 7 && a[0] >= 1 && a[1] && a[2] >= 1 && b === 7) || 'a=' + a + ' b=' + b;
});
await T('表头排序：时长升序 → 再点降序', async () => {
  await page.click('#listHead .th[data-sort="dur"]'); await wait(300);
  const asc = await ev(() => [...document.querySelectorAll('#listBody .row .dur')].map((e) => e.textContent));
  await page.click('#listHead .th[data-sort="dur"]'); await wait(300);
  const desc = await ev(() => [...document.querySelectorAll('#listBody .row .dur')].map((e) => e.textContent));
  const sec = (arr) => arr.map((t) => { const [m, s] = t.split(':').map(Number); return m * 60 + s; });
  const A = sec(asc), D = sec(desc);
  const okA = A.every((v, i) => i === 0 || A[i - 1] <= v), okD = D.every((v, i) => i === 0 || D[i - 1] >= v);
  await ev(() => { SW.ui.sort.key = ''; SW.ui.renderRows(); });
  return (okA && okD) || 'asc=' + asc + ' desc=' + desc;
});
await T('拖行排序：拖第 1 行到第 3 行下 → 顺序变化且长度不变（R05 ②）', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(300);
  const before = await ev(() => SW.store.get().queue.slice());
  await rowVisible('#listBody .row:nth-child(1)');
  const b1 = await (await page.$('#listBody .row:nth-child(1)')).boundingBox();
  const b3 = await (await page.$('#listBody .row:nth-child(3)')).boundingBox();
  await page.mouse.move(b1.x + b1.width / 2, b1.y + b1.height / 2);
  await page.mouse.down();
  await page.mouse.move(b1.x + b1.width / 2, b1.y + b1.height / 2 + 14, { steps: 4 });
  await page.mouse.move(b3.x + b3.width / 2, b3.y + b3.height - 2, { steps: 10 });
  await page.mouse.up(); await wait(400);
  const after = await ev(() => SW.store.get().queue.slice());
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); });
  return (after.length === before.length && after[0] === before[1] && after.indexOf(before[0]) >= 2) || 'before=' + before + ' after=' + after;
});
await T('队列 ⇄ 音乐库视图切换 + 库行双击=整库入队播放（R05）', async () => {
  await page.click('#tabLibrary'); await wait(350);
  const libRows = await ev(() => document.querySelectorAll('#listBody .row').length);
  await rowVisible('#listBody .row:nth-child(4)');
  const r = await page.$('#listBody .row:nth-child(4)'); const b = await r.boundingBox();
  await dblAt(b.x + b.width / 2, b.y + b.height / 2); await wait(700);
  const q = await ev(() => SW.store.get().queue.length);
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue' } }); SW.ui.renderAll(); });
  return (libRows >= 17 && q >= 16) || 'libRows=' + libRows + ' q=' + q;
});
await T('右键菜单（行）：弹出 → 移出队列生效（R05 ④）', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(300);
  await rowVisible('#listBody .row:nth-child(2)');
  const b = await (await page.$('#listBody .row:nth-child(2)')).boundingBox();
  await page.mouse.click(b.x + 40, b.y + b.height / 2, { button: 'right' }); await wait(350);
  const open = await ev(() => document.getElementById('ctxMenu').classList.contains('on'));
  const q = await ev(() => { const mi = [...document.querySelectorAll('#ctxMenu .mi')].find((x) => x.textContent.includes('移出队列')); if (mi) mi.click(); return SW.store.get().queue.length; });
  await wait(400);
  const after = await ev(() => SW.store.get().queue.length);
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); });
  return (open && after === 6) || 'open=' + open + ' q=' + q + '→' + after;
});
await T('主菜单（☰）+ 长按模式菜单 + 托盘菜单含睡眠子菜单（R12/R20）', async () => {
  await page.click('#btnMenuMain'); await wait(300);
  const m1 = await ev(() => document.querySelectorAll('#ctxMenu .mi').length >= 8);
  await page.mouse.click(20, 20); await wait(200);
  await ev(() => SW.menu.mode(document.getElementById('btnNext'))); await wait(250);
  const m2 = await ev(() => document.querySelectorAll('#ctxMenu .mi').length === 4);
  await ev(() => SW.menu.close()); await wait(150);
  await page.click('#btnTrayMenu'); await wait(350);
  await ev(() => { const mi = [...document.querySelectorAll('#trayMenu .mi')].find((x) => x.textContent.includes('睡眠定时')); if (mi) mi.dispatchEvent(new MouseEvent('mouseenter', { bubbles: true })); });
  await wait(350);
  const m3 = await ev(() => document.querySelectorAll('.menu.nested .mi').length >= 6);
  await page.keyboard.press('Escape'); await wait(200);
  return (m1 && m2 && m3) || 'm1=' + m1 + ' m2=' + m2 + ' m3=' + m3;
});
await T('清空队列走确认框（R05 ③）', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); }); await wait(250);
  await page.click('#btnClearQueue'); await wait(350);
  const shown = await ev(() => document.getElementById('modalMask').classList.contains('on'));
  await dismissModal(true); await wait(400);
  const q = await ev(() => SW.store.get().queue.length);
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); SW.player.playTrack('t01'); }); await wait(300);
  return (shown && q === 0) || 'modal=' + shown + ' q=' + q;
});

/* ============ F. 设置独立小窗（R13 五组） ============ */
console.log('\n【F】设置独立小窗');
await T('汇总行 ⚙ 打开独立小窗（560×≥400）', async () => {
  await page.click('#btnSettings'); await wait(450);
  const st = await ev(() => { const w = document.getElementById('settingsWin'); const r = w.getBoundingClientRect(); return [!w.hidden, Math.round(r.width), Math.round(r.height)]; });
  return (st[0] && st[1] === 560 && st[2] >= 400) || JSON.stringify(st);
});
await T('五组导航（外观/音频/音乐库/播放/快捷键）', () => ev(() => {
  const g = [...document.querySelectorAll('#setNav button[data-g]')].map((b) => b.dataset.g);
  return g.join(',') === 'appearance,audio,library,playback,hotkeys' || g.join(',');
}));
await T('外观组：五行可交互（v6.2 数字时钟行已删；切 zebra 即生效）', async () => {
  const n = await ev(() => document.querySelectorAll('.set-group[data-g="appearance"] .srow').length);
  const before = await ev(() => SW.store.get().settings.zebra);
  await page.click('.set-group[data-g="appearance"] [data-sw="zebra"]'); await wait(300);
  const after = await ev(() => SW.store.get().settings.zebra);
  await page.click('.set-group[data-g="appearance"] [data-sw="zebra"]'); await wait(200);
  return (n === 5 && before !== after) || 'rows=' + n + ' toggled=' + (before !== after);
});
await T('音频组：设备下拉 → 徽标同步 + 续播提示（R07）', async () => {
  await ev(() => document.querySelector('#setNav [data-g="audio"]').click()); await wait(300);
  await ev(() => { const s = document.querySelector('[data-sel="device"]'); s.value = 'sys'; s.dispatchEvent(new Event('change')); }); await wait(500);
  const st = await ev(() => [SW.store.get().settings.device, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('系统默认')), document.querySelector('[data-sel="device"]').value === 'sys']);
  await ev(() => { SW.store.set({ settings: { device: 'dac' } }); SW.ui.renderChips(); }); await wait(200);
  return (st[0] === 'sys' && st[1] && st[2]) || JSON.stringify(st);
});
await T('音乐库组：文件夹/添加/重扫/重建库 四件在位（R01/R14）', async () => {
  await ev(() => document.querySelector('#setNav [data-g="library"]').click()); await wait(300);
  const st = await ev(() => {
    const g = document.querySelector('.set-group[data-g="library"]');
    return [!!g.querySelector('[data-fol="remove"]'), !!g.querySelector('[data-act="add-folder"]'), !!g.querySelector('[data-act="rescan"]'), !!g.querySelector('[data-act="rebuild-db"]'), g.querySelectorAll('.srow').length];
  });
  return (st[0] && st[1] && st[2] && st[3] && st[4] >= 4) || JSON.stringify(st);
});
await T('播放组：关闭窗口行为三选可改（R11 ③）', async () => {
  await ev(() => document.querySelector('#setNav [data-g="playback"]').click()); await wait(300);
  const opts = await ev(() => [...document.querySelectorAll('[data-sel="closeBehavior"] option')].map((o) => o.value).join(','));
  await ev(() => { const s = document.querySelector('[data-sel="closeBehavior"]'); s.value = 'tray'; s.dispatchEvent(new Event('change')); }); await wait(300);
  const v = await ev(() => SW.store.get().settings.closeBehavior);
  await ev(() => { SW.store.set({ settings: { closeBehavior: 'hide' } }); });
  return (opts === 'hide,tray,quit' && v === 'tray') || 'opts=' + opts + ' v=' + v;
});
await T('快捷键组：14 行动作表 + 媒体键演示按钮（R16/R15）', async () => {
  await ev(() => document.querySelector('#setNav [data-g="hotkeys"]').click()); await wait(300);
  const st = await ev(() => [document.querySelectorAll('.hot-table tbody tr').length, document.querySelectorAll('[data-media]').length]);
  return (st[0] === 14 && st[1] === 3) || JSON.stringify(st);
});
await T('保存并关闭：持久化 + 隐藏（R13 ①）', async () => {
  await ev(() => { document.querySelector('#setNav [data-g="appearance"]').click(); SW.store.set({ settings: { buffer: 256 } }); }); await wait(250);
  await page.click('#btnSetSave'); await wait(450);
  const st = await ev(() => [document.getElementById('settingsWin').hidden, SW.store.get().settings.buffer, JSON.parse(localStorage.getItem('swallowmusic.prototype.v4')).settings.buffer]);
  return (st[0] && st[1] === 256 && st[2] === 256) || JSON.stringify(st);
});
await T('关窗行为 × 按钮＝直接关闭小窗', async () => {
  await page.click('#btnSettings'); await wait(350);
  await page.click('#btnSetClose'); await wait(300);
  return (await ev(() => document.getElementById('settingsWin').hidden)) === true;
});
await T('页脚「恢复默认」经确认后生效（R13 ③）', async () => {
  await ev(() => SW.store.set({ settings: { zebra: false, buffer: 128 } })); await wait(200);
  await page.click('#btnSettings'); await wait(300);
  await page.click('#btnSetReset'); await wait(350);
  const shown = await ev(() => document.getElementById('modalMask').classList.contains('on'));
  await dismissModal(true); await wait(500);
  const st = await ev(() => [SW.store.get().settings.zebra, SW.store.get().settings.buffer]);
  await page.click('#btnSetClose'); await wait(200);
  return (shown && st[0] === true && st[1] === 512) || 'modal=' + shown + ' st=' + st;
});

/* ============ G. 关窗行为三选（R11） ============ */
console.log('\n【G】关窗行为三选（R11）');
await T('hide：✕ → 窗隐藏、播放继续、频谱/LED 停帧、占位出现', async () => {
  await ev(() => { SW.store.set({ settings: { closeBehavior: 'hide' } }); SW.player.playTrack('t01', { playing: true }); }); await wait(300);
  await page.click('#tlClose'); await wait(450);
  const st = await ev(() => [document.getElementById('win').hidden, document.getElementById('stageNote').classList.contains('on'), SW.store.get().play.playing, !SW.spec.running(), !SW.led.running()]);
  await dismissModal(false); await page.click('#btnShowMain'); await wait(500);
  return st.join(',') === 'true,true,true,true,true' || JSON.stringify(st);
});
await T('tray：✕ → 隐藏并弹出 mini（不被同轮点击关掉）', async () => {
  await ev(() => SW.store.set({ settings: { closeBehavior: 'tray' } })); await wait(150);
  await page.click('#tlClose'); await wait(500);
  const st = await ev(() => [document.getElementById('win').hidden, document.getElementById('mini').classList.contains('on'), Math.round(document.getElementById('mini').getBoundingClientRect().width)]);
  await dismissModal(false); await page.click('#btnShowMain'); await wait(400);
  await ev(() => SW.store.set({ settings: { closeBehavior: 'hide' } }));
  return (st[0] && st[1] && st[2] === 320) || JSON.stringify(st);
});
await T('quit：✕ → 进程结束占位 → 重新启动恢复（R12 ④/R14）', async () => {
  await ev(() => SW.store.set({ settings: { closeBehavior: 'quit' } })); await wait(150);
  await page.click('#tlClose'); await wait(600);
  const q = await ev(() => [document.getElementById('quitNote').classList.contains('on'), !SW.spec.running(), SW.store.get().play.playing === false]);
  await page.click('#btnRestart'); await wait(900);
  const r = await ev(() => [!document.getElementById('win').hidden, document.getElementById('quitNote').classList.contains('on') === false, SW.spec.running()]);
  await dismissModal(false); await ev(() => SW.store.set({ settings: { closeBehavior: 'hide' } }));
  return (q[0] && q[1] && q[2] && r[0] && r[1] && r[2]) || 'quit=' + q + ' restore=' + r;
});
await T('缩放手柄：拖大 → windowSize 更新且 ≥ 最小 380×480', async () => {
  const b = await (await page.$('#resizeHandle')).boundingBox();
  await page.mouse.move(b.x + 4, b.y + 4); await page.mouse.down();
  await page.mouse.move(b.x + 84, b.y + 64, { steps: 8 }); await page.mouse.up(); await wait(400);
  const ws = await ev(() => SW.store.get().windowSize);
  const after = await ev(() => [document.getElementById('win').offsetWidth, document.getElementById('frame1').getBoundingClientRect().width]);
  await ev(() => { SW.store.set({ windowSize: { w: 420, h: 660 } }); SW.store.update('ui', (u) => Object.assign({}, u, { framePos: {} })); SW.ui.renderChrome(); }); await wait(250);
  return (ws.w >= b.width + 60 && ws.h >= b.height + 40 && after[0] === ws.w) || 'store=' + JSON.stringify(ws) + ' start=' + b.width + '×' + b.height + ' dom=' + after;
});

/* ============ H. mini 三端（R12） ============ */
console.log('\n【H】mini 面板三端 320×204');
for (const os of ['macos', 'windows', 'linux']) {
  await T('mini @' + os + '：320×204 + 与主窗双向同步', async () => {
    await ev((o) => SW.system.setOs(o), os); await wait(450);
    await ev(() => { SW.player.playTrack('t01', { pos: 30, playing: true }); SW.system.openMini(); }); await wait(450);
    const st = await ev(() => { const m = document.getElementById('mini'); const r = m.getBoundingClientRect(); return [m.classList.contains('on'), Math.round(r.width), Math.round(r.height)]; });
    const before = await ev(() => SW.store.get().play.playing);
    const mb = await (await page.$('#miniPlay')).boundingBox();
    if (!mb) return 'miniPlay 无盒子（mini 未渲染）';
    const cover = await ev(([x, y]) => { const e = document.elementFromPoint(x, y); if (!e) return 'none'; return e.id || (typeof e.className === 'string' && e.className) || e.tagName; }, [mb.x + mb.width / 2, mb.y + mb.height / 2]);
    await page.mouse.click(mb.x + mb.width / 2, mb.y + mb.height / 2); await wait(320);
    const synced = await ev((b) => SW.store.get().play.playing !== b && document.getElementById('btnPlay').dataset.state === (SW.store.get().play.playing ? 'playing' : 'paused'), before);
    await ev(() => document.getElementById('miniMode').click()); await wait(350);
    const modeSync = await ev(() => document.getElementById('btnMode').title.includes(SW.MODES.find((x) => x.id === SW.store.get().play.mode).label));
    await ev(() => { SW.system.closeMini(); SW.system.setOs('macos'); }); await wait(350);
    return (st[0] && st[1] === 320 && st[2] === 204 && synced && modeSync) || 'st=' + st + ' synced=' + synced + ' mode=' + modeSync + ' cover=' + cover;
  });
}

/* ============ I. 快捷键（R16） ============ */
console.log('\n【I】快捷键');
await T('全局键：Space 播停 / M 静音 / → +5s / L 歌词面板', async () => {
  await ev(() => { SW.keys.resetAll(); SW.player.playTrack('t01', { pos: 40, playing: true }); SW.ui.toggleLyricPanel(true); }); await wait(300);
  await page.click('#win', { offset: { x: 6, y: 60 } }); await wait(150);
  const p0 = await ev(() => SW.store.get().play.playing);
  await page.keyboard.press('Space'); await wait(250);
  const p1 = await ev(() => SW.store.get().play.playing);
  await page.keyboard.press('KeyM'); await wait(250);
  const mm = await ev(() => SW.store.get().play.muted);
  await page.keyboard.press('KeyM'); await wait(200);
  await page.keyboard.press('ArrowRight'); await wait(250);
  const pp = await ev(() => SW.store.get().play.pos);
  await page.keyboard.press('KeyL'); await wait(350);
  const ly = await ev(() => document.getElementById('regLyric').hidden);
  await page.keyboard.press('KeyL'); await wait(300);
  const ly2 = await ev(() => document.getElementById('regLyric').hidden);
  return (p0 !== p1 && mm && pp > 44 && ly === true && ly2 === false) || 'p=' + p0 + '>' + p1 + ' mute=' + mm + ' pos=' + pp + ' lyric=' + ly + '/' + ly2;
});
await T('录制 + 冲突：h9 录 Ctrl+Shift+M（系统占用）→ 拒绝保留原值并提示（R16 ③）', async () => {
  await ev(() => SW.ui.openSettings('hotkeys')); await wait(450);
  await page.click('.kbd[data-rec="h9"]'); await wait(300);
  const rec = await ev(() => SW.keys.isRecording && !!document.getElementById('kbdRecording'));
  await page.keyboard.down('Control'); await page.keyboard.down('Shift'); await page.keyboard.press('KeyM'); await page.keyboard.up('Shift'); await page.keyboard.up('Control');
  await wait(500);
  const st = await ev(() => [SW.keys.isRecording === false, SW.keys.conflict && SW.keys.conflict.combo, !SW.store.get().settings.hotkeys.h9, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('占用'))]);
  return (rec && st[0] && st[1] === 'Ctrl+Shift+M' && st[2] && st[3]) || 'rec=' + rec + ' st=' + st;
});
await T('自定义生效 + 恢复默认（R16 ②）', async () => {
  await page.click('.kbd[data-rec="h8"]'); await wait(300);
  await page.keyboard.press('KeyK'); await wait(400);
  const assigned = await ev(() => SW.store.get().settings.hotkeys.h8 === 'K');
  await page.click('#btnSetClose'); await wait(300);
  await page.click('#win', { offset: { x: 6, y: 60 } }); await wait(150);
  const before = await ev(() => SW.store.get().play.muted);
  await page.keyboard.press('KeyK'); await wait(300);
  const acted = await ev((b) => SW.store.get().play.muted !== b, before);
  await page.keyboard.press('KeyK'); await wait(200);
  await ev(() => SW.keys.resetOne('h8')); await wait(250);
  const reset = await ev(() => !SW.store.get().settings.hotkeys.h8);
  return (assigned && acted && reset) || 'assigned=' + assigned + ' acted=' + acted + ' reset=' + reset;
});
await T('F1 频谱三态 / F2 列表面板显隐', async () => {
  await ev(() => SW.store.set({ settings: { spectrum: 'on' } })); await wait(150);
  await page.keyboard.press('F1'); await wait(250);
  const s1 = await ev(() => SW.store.get().settings.spectrum);
  await page.keyboard.press('F2'); await wait(300);
  const p1 = await ev(() => [SW.store.get().ui.panelOpen, document.getElementById('win').dataset.panel]);
  await page.keyboard.press('F2'); await wait(300);
  const p2 = await ev(() => SW.store.get().ui.panelOpen);
  return (s1 === 'play' && p1[0] === false && p1[1] === 'off' && p2 === true) || 'spec=' + s1 + ' panel=' + p1 + '/' + p2;
});

/* ============ J. 演示态（R01/R07/R17–R20） ============ */
console.log('\n【J】演示态');
await T('R17 单实例：模拟再次启动 → 唤起主界面 + toast', async () => {
  await ev(() => SW.system.setVisible(false)); await wait(300); await dismissModal(false);
  await page.click('#btnInstance'); await wait(600);
  const st = await ev(() => [!document.getElementById('win').hidden, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('单实例'))]);
  return (st[0] && st[1]) || JSON.stringify(st);
});
await T('R18 打开方式：入队并播放 + 当前行高亮', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(250);
  await page.click('#btnOpenWith'); await wait(700);
  const st = await ev(() => [SW.store.get().queue.includes('t04'), SW.store.get().play.trackId, SW.store.get().play.playing, document.querySelectorAll('#listBody .row.current').length]);
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); });
  return (st[0] && st[1] === 't04' && st[2] && st[3] === 1) || JSON.stringify(st);
});
await T('R19 续播：persist 位置 >3s → 刷新后从上次位置继续', async () => {
  await ev(() => { SW.store.set({ play: { trackId: 't01', pos: 130, playing: false } }); SW.store.persist(); }); await wait(900);
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2600);
  const st = await ev(() => [SW.store.get().play.pos > 100, SW.store.get().play.trackId]);
  return (st[0] && st[1] === 't01') || JSON.stringify(st);
});
await T('R20 睡眠到点：设定 → 触发暂停 + 清定时器', async () => {
  await ev(() => { SW.store.set({ settings: { sleepAction: 'pause' } }); SW.player.playTrack('t01', { playing: true }); }); await wait(300);
  await page.click('#btnSleep'); await wait(1500);
  const st = await ev(() => [SW.store.get().play.playing, SW.store.get().settings.sleepMin, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('定时结束'))]);
  return (st[0] === false && st[1] === 0 && st[2]) || JSON.stringify(st);
});
await T('R20 睡眠定时仅预设档位：设置无自定义分钟行、托盘子菜单无自定义项', async () => {
  await ev(() => SW.ui.openSettings('playback')); await wait(400);
  const st = await ev(() => {
    const pb = document.querySelector('#setBody .set-group[data-g="playback"]');
    const inSet = !document.getElementById('sleepCustom') && !document.querySelector('[data-act="sleep-custom"]') && !!pb && !pb.textContent.includes('自定义');
    const items = SW.menu.sleepItems().map((x) => x.label || '');
    return [inSet, items.some((l) => l.includes('自定义')), typeof SW.sleep.custom, items.join('|')];
  });
  await page.click('#btnSetClose'); await wait(250);
  return (st[0] && st[1] === false && st[2] === 'undefined') || JSON.stringify(st);
});
await T('R07 设备拔出：切回系统默认 + 原进度续播提示', async () => {
  await ev(() => { SW.store.set({ settings: { device: 'dac' } }); SW.player.playTrack('t01', { pos: 60, playing: true }); }); await wait(300);
  await page.click('#btnDevice'); await wait(600);
  const st = await ev(() => [SW.store.get().settings.device === 'sys', SW.store.get().play.pos > 55, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('切回系统默认'))]);
  await ev(() => { SW.store.set({ settings: { device: 'dac' } }); SW.ui.renderChips(); });
  return st.join(',') === 'true,true,true' || JSON.stringify(st);
});
await T('空态：清空队列 → 空态卡 + 提示 + 播放不报错', async () => {
  await page.click('#btnEmpty'); await wait(600);
  const st = await ev(() => [document.getElementById('emptyState').classList.contains('on'), document.getElementById('win').dataset.empty, document.getElementById('emptyTitle').textContent, SW.store.get().play.playing]);
  await ev(() => SW.player.play()); await wait(300);
  const warn = await ev(() => [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('队列为空')));
  await page.click('#btnRestore'); await wait(700); await dismissModal(false);
  return (st[0] && st[1] === 'true' && st[2].includes('队列') && st[3] === false && warn) || JSON.stringify(st) + ' warn=' + warn;
});
await T('扫描态：标题栏/汇总行进度 → 完成出结果（R01）', async () => {
  await page.click('#btnScan'); await wait(900);
  const mid = await ev(() => [!document.getElementById('tbScan').hidden, document.getElementById('tbScan').textContent.includes('正在索引'), !document.getElementById('lmScan').hidden]);
  await wait(3600);
  const fin = await ev(() => [document.getElementById('tbScan').hidden, !!(SW.store.get().ui.scanResult && SW.store.get().ui.scanResult.text.includes('跳过'))]);
  return (mid[0] && mid[1] && mid[2] && fin[0] && fin[1]) || 'mid=' + mid + ' fin=' + fin;
});

/* ============ K. 拖文件入窗（R05 ① / R08 ②） ============ */
console.log('\n【K】拖文件入窗');
await T('遮罩（合法）：出现 → 松开入队播放（无 JS 报错）', async () => {
  await ev(() => { SW.store.set({ queue: [] }); SW.player.stop(); SW.ui.renderAll(); }); await wait(300);
  const before = await ev(() => SW.LIB.length);
  await page.click('#btnDrag'); await wait(600);
  const on = await ev(() => [document.getElementById('drop').classList.contains('on'), document.getElementById('dropCard').textContent.includes('松开以加入队列')]);
  await wait(1800);
  const st = await ev((n) => [SW.store.get().queue.length >= 3, SW.store.get().play.playing, SW.LIB.length > n, document.getElementById('drop').classList.contains('on') === false, document.getElementById('coverBox').title.length > 0], before);
  return (on[0] && on[1] && st[0] && st[1] && st[2] && st[3]) || 'overlay=' + on + ' after=' + st;
});
await T('拖入新曲后可播放（元数据推导补齐 · R09）', async () => {
  const st = await ev(() => {
    const id = SW.store.get().queue[0];
    SW.player.playTrack(id, { pos: 10, playing: true });
    const t = SW.track(id);
    return [typeof t.size === 'number', typeof t.kbps === 'number', document.getElementById('coverBox').title, document.getElementById('drop') ? 1 : 1];
  });
  await wait(300);
  return (st[0] && st[1] && st[2] !== '—') || JSON.stringify(st);
});
await T('遮罩（非法类型）：warn 文案 + 不入队 + 自动撤下 + toast', async () => {
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice() }); SW.ui.renderAll(); }); await wait(300);
  const q0 = await ev(() => SW.store.get().queue.length);
  await page.click('#btnBadDrag'); await wait(600);
  const st = await ev(() => [document.getElementById('drop').classList.contains('warn'), document.getElementById('dropCard').textContent.includes('仅支持 MP3/AAC/ALAC/FLAC/WAV/AIFF/OGG/Opus')]);
  await wait(2600);
  const after = await ev(() => [SW.store.get().queue.length, document.getElementById('drop').classList.contains('on') === false, [...document.querySelectorAll('.toast')].some((t) => t.textContent.includes('类型不支持'))]);
  return (st[0] && st[1] && after[0] === q0 && after[1] && after[2]) || 'st=' + st + ' after=' + after;
});

/* ============ L. 主题 / 三端壳 / 持久化 ============ */
console.log('\n【L】主题 · 外壳 · 持久化');
await T('明暗主题：默认浅色白底（v6.2）→ 切 dark 底色变化 → 切回 light 恢复', async () => {
  const light0 = await ev(() => [document.documentElement.dataset.theme, getComputedStyle(document.querySelector('.panel-now')).backgroundColor, getComputedStyle(document.querySelector('.panel-lyric')).backgroundColor]);
  await page.click('#segTheme button[data-theme="dark"]'); await wait(800);
  const dark = await ev(() => [document.documentElement.dataset.theme, getComputedStyle(document.querySelector('.panel-now')).backgroundColor, getComputedStyle(document.querySelector('.panel-lyric')).backgroundColor]);
  await page.click('#segTheme button[data-theme="light"]'); await wait(800);
  const back = await ev(() => [document.documentElement.dataset.theme, getComputedStyle(document.querySelector('.panel-now')).backgroundColor]);
  return (light0[0] === 'light' && dark[0] === 'dark' && dark[1] !== light0[1] && dark[2] !== light0[2] && back[1] === light0[1]) || 'light0=' + light0 + ' dark=' + dark + ' back=' + back;
});
await T('三端壳：windows 任务栏/窗控 · linux GNOME 顶栏 · macos 红黄绿', async () => {
  await ev(() => SW.system.setOs('windows')); await wait(450);
  const w = await ev(() => [document.getElementById('taskbar').hidden === false, document.getElementById('tbActions').style.display !== 'none', document.getElementById('tbTraffic').style.display === 'none']);
  await ev(() => SW.system.setOs('linux')); await wait(450);
  const l = await ev(() => [document.getElementById('sysbar').hidden === false, document.getElementById('sysbar').classList.contains('gnome')]);
  await ev(() => SW.system.setOs('macos')); await wait(450);
  const m = await ev(() => [document.getElementById('tbTraffic').style.display === 'flex', document.getElementById('taskbar').hidden === true]);
  return (w.every(Boolean) && l.every(Boolean) && m.every(Boolean)) || 'w=' + w + ' l=' + l + ' m=' + m;
});
await T('歌词独立小窗位置三端一致（紧邻组合面板右侧）', async () => {
  await ev(() => { SW.store.update('ui', (u) => Object.assign({}, u, { lyricOpen: true, framePos: {} })); SW.ui.renderChrome(); }); await wait(400);
  const out = [];
  for (const os of ['macos', 'windows', 'linux']) {
    await ev((o) => SW.system.setOs(o), os); await wait(400);
    out.push(await ev(() => {
      const c = document.getElementById('frame1').getBoundingClientRect(), w = document.getElementById('win').getBoundingClientRect();
      return [Math.round(c.left - w.right), c.top === w.top, c.left > w.right];
    }));
  }
  await ev(() => SW.system.setOs('macos')); await wait(300);
  const ok = out.every((x) => x[1] && x[2] && x[0] >= 8 && x[0] <= 48);
  return ok || 'delta=' + JSON.stringify(out);
});
await T('Linux 无 StatusNotifier → 主窗顶 56px mini 条（03 #7）', async () => {
  await ev(() => { SW.system.setOs('linux'); SW.store.set({ settings: { linuxStatusNotifier: false } }); SW.ui.renderMinibar(); }); await wait(450);
  const st = await ev(() => { const b = document.getElementById('minibar'); return [b.classList.contains('on'), Math.round(b.getBoundingClientRect().height)]; });
  await ev(() => { SW.store.set({ settings: { linuxStatusNotifier: true } }); SW.ui.renderMinibar(); SW.system.setOs('macos'); }); await wait(350);
  return (st[0] && st[1] === 56) || JSON.stringify(st);
});
await T('持久化：设置/队列/模式/音量/关窗行为 → 刷新恢复（R14 ①）', async () => {
  await ev(() => { SW.store.set({ queue: ['t05', 't02', 't09'], play: { mode: 'repeat', volume: 33 }, settings: { closeBehavior: 'tray', spectrum: 'play' }, ui: { lyricOpen: true } }); SW.store.persist(); }); await wait(1100);
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2600);
  const st = await ev(() => [SW.store.get().queue.join(','), SW.store.get().play.mode, SW.store.get().play.volume, SW.store.get().settings.closeBehavior, SW.store.get().settings.spectrum]);
  await ev(() => { SW.store.set({ queue: SW.store.defaults.queue.slice(), settings: { closeBehavior: 'hide', spectrum: 'on' }, play: { volume: 62 } }); SW.ui.renderAll(); }); await wait(300);
  return (st[0] === 't05,t02,t09' && st[1] === 'repeat' && st[2] === 33 && st[3] === 'tray' && st[4] === 'play') || JSON.stringify(st);
});
await T('设置损坏 → 回落默认不崩溃（R13 ③）', async () => {
  await ev(() => localStorage.setItem('swallowmusic.prototype.v4', '{broken json!!'));
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2400);
  return (await ev(() => SW.store.get().queue.length)) === 7 || 'queue not default';
});

/* ============ M. 收尾 ============ */
console.log('\n【M】收尾');
await T('零外部请求（无 CDN，file:// 可开前提）', () => (ext.length === 0 ? true : 'external: ' + ext.join(', ')));
await T('重置到出厂演示态', async () => {
  await ev(() => localStorage.clear());
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2400);
  return (await ev(() => SW.store.get().queue.length)) === 7;
});

console.log('\n================ 断言汇总 ================');
let fails = 0;
results.forEach(([n, ok, why]) => { if (ok !== '✓') { fails++; console.log('✗ ' + n + '  → ' + why); } });
console.log('通过 ' + pass + ' / ' + results.length + '；console/pageerror 收集：' + (errs.length ? '\n' + errs.slice(0, 12).join('\n') : '0 条'));
await browser.close();
process.exit(fails === 0 && errs.length === 0 ? 0 : 1);
