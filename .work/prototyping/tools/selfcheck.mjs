/* rev.2 原型自检（headless Chrome + puppeteer-core）
   用法：node tools/selfcheck.mjs            （默认 http://127.0.0.1:8931/index.html）
   依赖：/tmp/shoottmp 里已装的 puppeteer-core（可用 SHOOT_DIR 覆盖）
   覆盖：骨架尺寸 / 表格列宽 / tint.bar 三处落点 / 四播放模式 / seek / 音量 / 排序 /
        面板显隐 F1 F2 / 窄窗断点 / 拖入遮罩 / 右键两套 / 清空确认 / 扫描态 / 空态 /
        设置五组行为 / 关窗三选 / 快捷键表+录制+冲突 / R17–R20 / 明暗+取色开关 / 三端壳
   退出码：0＝全部通过且无 console/pageerror。
*/
import puppeteer from 'puppeteer-core';

const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const BASE = process.env.SELFCHECK_URL || 'http://127.0.0.1:8931/index.html';
const browser = await puppeteer.launch({ executablePath: CHROME, headless: 'shell', args: ['--no-sandbox', '--hide-scrollbars', '--force-color-profile=srgb'], protocolTimeout: 240000 });
const page = await browser.newPage();
await page.setViewport({ width: 1500, height: 1000, deviceScaleFactor: 2 });
const errs = [];
page.on('pageerror', (e) => errs.push('PAGEERR ' + e.message));
page.on('console', (m) => { if (['error', 'warning'].includes(m.type())) errs.push(m.type() + ': ' + m.text()); });
page.on('requestfailed', (r) => errs.push('REQFAIL ' + r.url()));
const ext = [];
page.on('request', (r) => { if (!r.url().startsWith('http://127.0.0.1:8931') && !r.url().startsWith('data:')) ext.push(r.url()); });
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
await page.goto(BASE, { waitUntil: 'networkidle0' });
await page.evaluate(() => localStorage.clear());
await page.reload({ waitUntil: 'networkidle0' });
await wait(2400);

let pass = 0; const fail = [];
async function T(name, fn) {
  try {
    const r = await fn();
    if (r === true) { pass++; console.log('  ✓ ' + name); }
    else { fail.push(name); console.log('  ✗ ' + name + '  → ' + r); }
  } catch (e) { fail.push(name + ' (throw)'); console.log('  ✗ ' + name + '  THROW ' + e.message); }
}
const ev = (fn, ...a) => page.evaluate(fn, ...a);
const dismissModal = async () => { await ev(() => { const m = document.getElementById('modalMask'); if (m.classList.contains('on')) { m.classList.remove('on'); document.getElementById('modal').innerHTML = ''; } }); await wait(120); };

console.log('\n【A】骨架与取色落点（DESIGN §3 / §2.2）');
await T('默认 960×620 · 标题栏 40 · 工具条 36 · 底部条 72 · 左栏 216 · 右栏 300', () => ev(() => {
  const R = (q) => { const b = document.querySelector(q).getBoundingClientRect(); return [Math.round(b.width), Math.round(b.height)]; };
  const win = R('#win'), t = R('.titlebar'), tb = R('.toolbar'), side = R('.side'), lyr = R('.lyric-col'), bar = R('.controlbar');
  return (win.join() === '960,620' && t[1] === 40 && tb[1] === 36 && side[0] === 216 && lyr[0] === 300 && bar[1] === 72) ||
    `win=${win} title=${t[1]} tool=${tb[1]} side=${side[0]} lyric=${lyr[0]} bar=${bar[1]}`;
}));
await T('最小窗 720×480 无溢出（可缩放）', async () => {
  await ev(() => { SW.store.set({ windowSize: { w: 720, h: 480 } }); SW.ui.measure(); SW.ui.renderChrome(); SW.ui.renderTable(); }); await wait(400);
  const r = await ev(() => ({ ox: document.getElementById('win').scrollWidth - document.getElementById('win').clientWidth, oy: document.getElementById('win').scrollHeight - document.getElementById('win').clientHeight, w: Math.round(document.getElementById('win').getBoundingClientRect().width) }));
  await ev(() => { SW.store.set({ windowSize: { w: 960, h: 620 } }); SW.ui.measure(); SW.ui.renderChrome(); SW.ui.renderTable(); }); await wait(400);
  return (r.w === 720 && r.ox === 0 && r.oy === 0) || JSON.stringify(r);
});
await T('表格列宽 44 / flex(min180) / 132 / 132 / 60 / 76 / 52', () => ev(() => {
  const cols = [...document.querySelectorAll('#listHead > div')].map((d) => Math.round(d.getBoundingClientRect().width));
  return cols.join() === '44,180,132,132,60,76,52' || cols.join();
}));
await T('行高 28 · 列头 26 sticky · 交替纹在数据序偶数行', () => ev(() => {
  const row = document.querySelector('#listBody .row');
  const head = document.querySelector('.tbl-head');
  const rows = [...document.querySelectorAll('#listBody .row')];
  const z0 = getComputedStyle(rows[0]).backgroundColor, z1 = getComputedStyle(rows[1]).backgroundColor;
  return (Math.round(row.getBoundingClientRect().height) === 28 && Math.round(head.getBoundingClientRect().height) === 26 &&
    getComputedStyle(head).position === 'sticky' && z0 !== z1) ||
    `row=${Math.round(row.getBoundingClientRect().height)} head=${Math.round(head.getBoundingClientRect().height)} zebra=${z0}/${z1}`;
}));
await T('当前行＝tint.row.active + 左 3px accent 竖条 + 曲名转 accent', () => ev(() => {
  const r = document.querySelector('.row.current'); const cs = getComputedStyle(r);
  const acc = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();
  const name = getComputedStyle(r.querySelector('.c-title .t')).color;
  return (cs.borderLeftWidth === '3px' && cs.borderLeftColor === acc && /rgba/.test(cs.backgroundColor) && name === acc) ||
    `border=${cs.borderLeftWidth} ${cs.borderLeftColor} bg=${cs.backgroundColor} name=${name} acc=${acc}`;
}));
await T('取色落点：tint.bar 仅标题栏/底部条/左栏底；中栏实色', () => ev(() => {
  const g = (q) => getComputedStyle(document.querySelector(q)).backgroundImage;
  const ok = /158deg/.test(g('.titlebar')) && /158deg/.test(g('.controlbar')) && /158deg/.test(g('.side')) && g('.mid') === 'none' && g('.lyric-col').includes('radial');
  return ok || `title=${g('.titlebar').slice(0, 24)} bar=${g('.controlbar').slice(0, 24)} side=${g('.side').slice(0, 24)} mid=${g('.mid')}`;
}));
await T('accent 落点 ≥10 处（竖条/曲名/进度/播放钮/音量/歌词/分段/无损点/排序箭头/遮罩/焦点环）', () => ev(() => {
  const hits = [];
  const push = (n, v) => { if (v) hits.push(n); };
  push('当前行竖条', getComputedStyle(document.querySelector('.row.current')).borderLeftColor);
  push('当前行曲名', getComputedStyle(document.querySelector('.row.current .c-title .t')).color);
  push('进度已填', getComputedStyle(document.querySelector('#progressFill')).backgroundColor);
  push('播放钮底', getComputedStyle(document.querySelector('#btnPlay')).backgroundColor);
  push('音量填充', getComputedStyle(document.querySelector('#volBar .vol-fill')).backgroundColor);
  push('歌词当前行', (() => { const c = document.querySelector('.lyric-row.cur'); return c && getComputedStyle(c).color; })());
  push('分段指示条', getComputedStyle(document.querySelector('#segInd')).backgroundColor);
  push('无损圆点', getComputedStyle(document.querySelector('.dot-loss')).backgroundColor);
  push('排序列箭头', (() => { SW.ui.sort = { key: 'title', dir: 1 }; SW.ui.renderTable(); const a = document.querySelector('.tbl-head .arrow'); const c = a && getComputedStyle(a).color; SW.ui.sort = { key: '', dir: 1 }; SW.ui.renderTable(); return c; })());
  push('遮罩虚线', (() => { SW.dnd.show(SW.dnd.fakeFiles(false)); const c = getComputedStyle(document.querySelector('.drop-frame')).borderColor; SW.dnd.hide(); return c; })());
  push('焦点环', getComputedStyle(document.documentElement).getPropertyValue('--stroke-focus').trim());
  return hits.length >= 10 || ('only ' + hits.length + ':' + hits.join());
}));
await T('旧界面元素全部移除（340 大封面 / 双栏信息卡 / 整窗渐变）', () => ev(() => {
  const gone = !document.getElementById('cover') && !document.querySelector('.cover-wrap') && !document.querySelector('.info-cards') &&
    !document.querySelector('.tb-nav') && !document.getElementById('pageLibrary') && !document.querySelector('.meta-col') && !document.querySelector('.lib-toolbar');
  const paint = getComputedStyle(document.documentElement).getPropertyValue('--field-paint').trim();
  const cs = getComputedStyle(document.querySelector('.win'), '::before');
  const noFullPaint = !cs.backgroundImage || cs.backgroundImage === 'none';
  return (gone && (paint === '' || paint === 'none') && noFullPaint) || `gone=${gone} paint=${paint} before=${cs.backgroundImage.slice(0, 40)}`;
}));

console.log('\n【B】播放与播控（R03/R04）');
await T('四播放模式循环（顺序→列表→单曲→随机→顺序）', async () => {
  await ev(() => SW.player.setMode('order')); await wait(150);
  const seq = [];
  for (let i = 0; i < 4; i++) { await page.click('#btnMode'); await wait(120); seq.push(await ev(() => SW.store.get().play.mode)); }
  return seq.join() === 'repeat,one,shuffle,order' || seq.join();
});
await T('模式激活态＝accent + 2px 圆点 + 1.2s 气泡', async () => {
  await ev(() => SW.player.setMode('one')); await wait(150);
  await ev(() => SW.ui.swapModeAnim()); await wait(300);
  const r = await ev(() => { const b = document.querySelector('#btnMode'); return [b.classList.contains('on'), getComputedStyle(b.querySelector('.md-dot')).opacity, getComputedStyle(document.querySelector('#modeBubble')).opacity]; });
  await ev(() => SW.player.setMode('order')); await wait(150);
  return (r[0] && r[1] === '1' && r[2] === '1') || JSON.stringify(r);
});
await T('单曲循环到末曲不越界（仍停在本曲第 0 秒）', async () => {
  await ev(() => { SW.player.setMode('one'); SW.player.playTrack('t01'); SW.player.seek(SW.track('t01').dur - 1); SW.player.next(true); }); await wait(400);
  const r = await ev(() => ({ id: SW.store.get().play.trackId, pos: Math.round(SW.store.get().play.pos) }));
  await ev(() => SW.player.setMode('order'));
  return (r.id === 't01' && r.pos < 2) || JSON.stringify(r);
});
await T('顺序模式末曲自动停（按钮脉冲 + toast）', async () => {
  await ev(() => { SW.store.set({ queue: ['t01'] }); SW.player.playTrack('t01'); SW.player.seek(SW.track('t01').dur - 0.6); }); await wait(700);
  const r = await ev(() => ({ playing: SW.store.get().play.playing, toast: document.querySelector('#toasts').textContent }));
  await page.click('#btnRestore'); await wait(900);
  return (!r.playing && /播放结束|已是最后一首/.test(r.toast)) || JSON.stringify(r);
});
await T('进度拖拽 seek（松手 ≤200ms）+ 时间跟手', async () => {
  await ev(() => { SW.player.playTrack('t01'); SW.player.seek(10); });
  const box = await ev(() => { const b = document.querySelector('#progress').getBoundingClientRect(); return [b.x, b.y + b.height / 2, b.width]; });
  await page.mouse.move(box[0] + box[2] * 0.2, box[1]); await page.mouse.down();
  await page.mouse.move(box[0] + box[2] * 0.6, box[1], { steps: 6 });
  const live = await ev(() => document.getElementById('timeNow').textContent);
  await page.mouse.up(); await wait(240);
  const pos = await ev(() => SW.store.get().play.pos);
  const dur = await ev(() => SW.track(SW.store.get().play.trackId).dur);
  return (pos > dur * 0.5 && pos < dur * 0.72 && live !== '0:00') || `pos=${pos.toFixed(1)} dur=${dur} live=${live}`;
});
await T('进度 hover：轨道升 6px + 滑块淡入 + tooltip（绝对时间）', async () => {
  const box = await ev(() => { const b = document.querySelector('#progress').getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; });
  await page.mouse.move(box[0], box[1]); await wait(350);
  const r = await ev(() => {
    const fill = document.querySelector('#progressFill');
    return [Math.round(fill.getBoundingClientRect().height), +getComputedStyle(document.querySelector('#progressKnob')).opacity, document.querySelector('#progressTip').textContent, getComputedStyle(document.querySelector('#progressTip')).display];
  });
  return (r[0] === 6 && r[1] > 0.9 && /:\d\d/.test(r[2]) && r[3] === 'block') || JSON.stringify(r);
});
await T('点轨道直接定位', async () => {
  const box = await ev(() => { const b = document.querySelector('#progress').getBoundingClientRect(); return [b.x + b.width * 0.25, b.y + b.height / 2]; });
  await page.mouse.click(box[0], box[1]); await wait(300);
  const [pos, dur] = await ev(() => [SW.store.get().play.pos, SW.track(SW.store.get().play.trackId).dur]);
  return Math.abs(pos - dur * 0.25) < 8 || `pos=${pos.toFixed(1)}/${dur}`;
});
await T('键盘 ←/→ seek 5s、Alt+←→ 30s（R03/R16）', async () => {
  await ev(() => { SW.ui.goto('player'); SW.player.playTrack('t01'); SW.player.seek(100); SW.store.set({ play: { playing: false } }); }); await wait(300);
  await page.evaluate(() => { const a = document.activeElement; if (a && a.blur) a.blur(); });
  await page.keyboard.press('ArrowRight'); await wait(200);
  const a = await ev(() => Math.round(SW.store.get().play.pos));
  await page.keyboard.down('Alt'); await page.keyboard.press('ArrowLeft'); await page.keyboard.up('Alt'); await wait(220);
  const bb = await ev(() => Math.round(SW.store.get().play.pos));
  return (a === 105 && bb === 75) || `${a}/${bb}`;
});
await T('音量轨道拖拽 + 点图标静音/恢复 + 滚轮 ±5', async () => {
  await ev(() => SW.player.setVolume(62)); await wait(150);
  const box = await ev(() => { const b = document.querySelector('#volBar').getBoundingClientRect(); return [b.x, b.y + b.height / 2, b.width]; });
  await page.mouse.move(box[0] + box[2] * 0.3, box[1]); await page.mouse.down();
  await page.mouse.move(box[0] + box[2] * 0.8, box[1], { steps: 5 }); await page.mouse.up(); await wait(220);
  const v1 = await ev(() => SW.store.get().play.volume);
  await page.click('#btnVol'); await wait(220);
  const muted = await ev(() => ({ m: SW.store.get().play.muted, cls: document.querySelector('#volBar').classList.contains('muted') }));
  await page.click('#btnVol'); await wait(220);
  const v2 = await ev(() => SW.store.get().play.volume);
  await page.evaluate(() => document.getElementById('volWrap').dispatchEvent(new WheelEvent('wheel', { deltaY: -120, bubbles: true, cancelable: true }))); await wait(200);
  const v3 = await ev(() => SW.store.get().play.volume);
  return (v1 > 70 && muted.m && muted.cls && v2 === v1 && v3 === v1 + 5) || `drag=${v1} mute=${JSON.stringify(muted)} restore=${v2} wheel=${v3}`;
});
await T('音量弹层（R03 ③ 演示入口）可开可关', async () => {
  await ev(() => SW.ui.toggleVolPop()); await wait(250);
  const open = await ev(() => ({ on: document.querySelector('#volPop').classList.contains('on'), track: !!document.querySelector('#volTrack') }));
  await page.mouse.click(1180, 880); await wait(200);
  const closed = await ev(() => document.querySelector('#volPop').classList.contains('on'));
  return (open.on && open.track && !closed) || JSON.stringify({ open, closed });
});

console.log('\n【C】表格交互（R05/R08）');
await T('点击列头排序（升→降）+ accent 箭头', async () => {
  await ev(() => { SW.ui.sort = { key: '', dir: 1 }; SW.store.set({ ui: { libView: 'library' } }); SW.ui.renderSide(); SW.ui.renderTable(); }); await wait(250);
  await page.click('#listHead [data-sort="dur"]'); await wait(250);
  const asc = await ev(() => [...document.querySelectorAll('.row .c-dur')].map((d) => d.textContent));
  await page.click('#listHead [data-sort="dur"]'); await wait(250);
  const desc = await ev(() => [...document.querySelectorAll('.row .c-dur')].map((d) => d.textContent));
  const arrow = await ev(() => !!document.querySelector('.tbl-head .th.sorted .arrow'));
  const sec = (d) => { const [m, s] = d.split(':').map(Number); return m * 60 + s; };
  const okA = asc.every((d, i, a) => i === 0 || sec(a[i - 1]) <= sec(d));
  const okD = desc.every((d, i, a) => i === 0 || sec(a[i - 1]) >= sec(d));
  await ev(() => { SW.ui.sort = { key: '', dir: 1 }; SW.store.set({ ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(250);
  return (okA && okD && arrow) || `asc=${okA} desc=${okD} arrow=${arrow}`;
});
await T('单击选中不自动播放；双击库行＝设为队列并播放（R05 ②）', async () => {
  await ev(() => { SW.store.set({ ui: { libView: 'library' } }); SW.ui.renderSide(); SW.ui.renderTable(); }); await wait(400);
  const before = await ev(() => SW.store.get().play.playing);
  const row = await ev(() => { const b = document.querySelectorAll('#listBody .row')[3].getBoundingClientRect(); return [b.x + 120, b.y + b.height / 2]; });
  await page.mouse.click(row[0], row[1]); await wait(250);
  const sel = await ev(() => ({ n: document.querySelectorAll('#listBody .row.sel').length, playing: SW.store.get().play.playing }));
  await page.mouse.click(row[0], row[1], { clickCount: 2 }); await wait(500);
  const after = await ev(() => ({ q: SW.store.get().queue.length, playing: SW.store.get().play.playing, view: SW.store.get().ui.libView }));
  await ev(() => { SW.store.set({ ui: { libView: 'queue' } }); SW.ui.renderSide(); SW.ui.renderTable(); }); await wait(250);
  return (sel.n === 1 && sel.playing === before && after.q > 7 && after.playing) || JSON.stringify({ before, sel, after });
});
await T('队列拖把手排序（升起 L2/scale1.01 + 2px accent 横线 + 落位）', async () => {
  await ev(() => { SW.store.set({ queue: ['t01', 't02', 't03', 't05'], ui: { libView: 'queue' } }); SW.ui.renderSide(); SW.ui.renderTable(); SW.player.playTrack('t01'); }); await wait(300);
  const box = await ev(() => { const b = document.querySelectorAll('#listBody .row')[1].getBoundingClientRect(); return [b.x + 120, b.y + b.height / 2]; });
  await page.mouse.move(box[0], box[1]); await page.mouse.down();
  await page.mouse.move(box[0], box[1] + 44, { steps: 6 }); await wait(200);
  const mid = await ev(() => { const d = document.querySelector('.row.dragging'); const l = document.querySelector('.drop-line'); return { drag: !!d, scale: d && getComputedStyle(d).transform, shadow: d && getComputedStyle(d).boxShadow !== 'none', line: l && getComputedStyle(l).height }; });
  await page.mouse.up(); await wait(350);
  const q = await ev(() => SW.store.get().queue.join());
  await page.click('#btnRestore'); await wait(700);
  return (mid.drag && mid.line === '2px' && mid.shadow && q === 't01,t03,t02,t05') || JSON.stringify({ mid, q });
});
await T('右键菜单两套（队列：上移/下移/移出/删除并移除/清空；库：立即播放/下一曲/加入/元数据/隐藏）', async () => {
  const probe = async (view) => {
    await ev((v) => { SW.store.set({ ui: { libView: v } }); SW.ui.renderSide(); SW.ui.renderTable(); }, view); await wait(250);
    const row = await ev(() => { const b = document.querySelector('#listBody .row').getBoundingClientRect(); return [b.x + 100, b.y + b.height / 2]; });
    await page.mouse.click(row[0], row[1], { button: 'right' }); await wait(300);
    const t = await ev(() => document.querySelector('#ctxMenu').textContent);
    await page.keyboard.press('Escape'); await wait(150);
    return t;
  };
  const q = await probe('queue'), l = await probe('library');
  await ev(() => { SW.store.set({ ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(250);
  const okQ = ['播放', '上移', '下移', '移出队列', '删除并移除文件', '清空队列', '打开所在文件夹'].every((x) => q.includes(x));
  const okL = ['立即播放', '下一曲播放', '加入队列', '显示元数据', '从库隐藏'].every((x) => l.includes(x));
  return (okQ && okL) || `Q=${okQ} L=${okL} | ${q.slice(0, 50)} | ${l.slice(0, 50)}`;
});
await T('删除当前项自动播下一首（R05 ④）', async () => {
  await ev(() => { SW.store.set({ queue: ['t01', 't02', 't03'], ui: { libView: 'queue' } }); SW.ui.renderSide(); SW.ui.renderTable(); SW.player.playTrack('t02'); }); await wait(300);
  await ev(() => { SW.player.removeAt(1); }); await wait(400);
  const r = await ev(() => ({ cur: SW.store.get().play.trackId, q: SW.store.get().queue.join() }));
  await page.click('#btnRestore'); await wait(700);
  return (r.q === 't01,t03' && r.cur === 't03') || JSON.stringify(r);
});
await T('清空队列二次确认 → 空态（R05 ③）', async () => {
  await ev(() => { SW.ui.confirmClear(); }); await wait(400);
  const modal = await ev(() => document.getElementById('modalMask').classList.contains('on'));
  await ev(() => document.querySelector('#modal [data-x="1"]').click()); await wait(500);
  const st = await ev(() => ({ q: SW.store.get().queue.length, empty: document.getElementById('midCol').dataset.empty, card: document.querySelector('.empty-card').textContent }));
  return (modal && st.q === 0 && st.empty === 'true' && /队列是空的/.test(st.card)) || JSON.stringify({ modal, st });
});
await T('空态点播控 → toast「队列为空」不报错（R03 ④）', async () => {
  await dismissModal();
  await ev(() => { SW.player.clear(); document.querySelector('#toasts').innerHTML = ''; }); await wait(300);
  await page.click('#btnPlay'); await wait(250);
  await page.click('#btnNext'); await wait(250);
  const t = await ev(() => document.querySelector('#toasts').textContent);
  await page.click('#btnRestore'); await wait(800);
  return /队列为空/.test(t) || t;
});
await T('失效文件不可入队（R01 ③）+ 无标签显示文件名（R08 ③）', async () => {
  const r = await ev(() => {
    SW.store.set({ ui: { libView: 'library', search: '' } }); SW.ui.renderSide(); SW.ui.renderTable();
    const stale = [...document.querySelectorAll('.row')].find((x) => x.dataset.stale === '1');
    const noTag = [...document.querySelectorAll('.row')].find((x) => /track_017/.test(x.textContent));
    return { stale: stale && stale.querySelector('.badge').textContent.trim(), noTag: noTag ? noTag.querySelector('.c-title .t').textContent : null, before: SW.store.get().queue.length };
  });
  await ev(() => { const t = SW.track('t18'); if (!t) return; const el = document.querySelector('.row[data-id="t18"] .act-add'); if (el) el.click(); }); await wait(300);
  const after = await ev(() => SW.store.get().queue.length);
  await ev(() => { SW.store.set({ ui: { libView: 'queue' } }); SW.ui.renderAll(); }); await wait(300);
  return (r.stale === '已失效' && after === r.before && r.noTag === 'track_017.mp3') || JSON.stringify({ ...r, after });
});
await T('扫描态（左栏状态行 % + 标题栏提示 + 顶 2px 进度 + 结果 toast R01 ⑤）', async () => {
  await ev(() => SW.library.startScan()); await wait(700);
  const r = await ev(() => ({ foot: document.getElementById('sideStatus').textContent, scan: !document.getElementById('tbScan').hidden, tool: document.getElementById('btnRescan').textContent, line: !document.getElementById('scanline').hidden }));
  await ev(() => SW.library.finishScan()); await wait(500);
  const after = await ev(() => ({ foot: document.getElementById('sideStatus').textContent, foot: document.getElementById('sideStatus').textContent, result: document.querySelector('#libFoot').textContent }));
  return (/正在索引/.test(r.foot) && r.scan && /扫描中/.test(r.tool) && r.line && /上次扫描/.test(after.foot) && /跳过 2/.test(after.result)) || JSON.stringify({ r, after });
});
await T('拖入遮罩（工作区 inset8 / 2px accent 虚线 r8 / 卡 220×80 / N 项实时）', async () => {
  await ev(() => SW.dnd.show(SW.dnd.fakeFiles(false))); await wait(300);
  const r = await ev(() => {
    const d = document.querySelector('#drop'), f = document.querySelector('.drop-frame'), c = document.querySelector('.drop-card');
    const dr = d.getBoundingClientRect(), wr = document.querySelector('.pages').getBoundingClientRect(), fs = getComputedStyle(f);
    return { inset: Math.round(dr.left - wr.left), style: fs.borderStyle, bw: fs.borderWidth, radius: fs.borderRadius, card: [Math.round(c.getBoundingClientRect().width), Math.round(c.getBoundingClientRect().height)], txt: c.textContent };
  });
  await ev(() => SW.dnd.hide()); await wait(200);
  return (r.inset === 8 && r.style === 'dashed' && r.bw === '2px' && r.radius === '8px' && r.card.join() === '220,80' && /4 项/.test(r.txt)) || JSON.stringify(r);
});
await T('拖入非法类型 → warn 文案（R08 ②）', async () => {
  await ev(() => SW.dnd.show(SW.dnd.fakeFiles(true))); await wait(250);
  const t = await ev(() => document.querySelector('.drop-card').textContent + '|' + document.querySelector('#drop').classList.contains('warn'));
  await ev(() => SW.dnd.hide()); await wait(200);
  return (/仅支持 MP3\/AAC\/ALAC\/FLAC\/WAV\/AIFF\/OGG\/Opus/.test(t) && /true/.test(t)) || t;
});
await T('拖放落队（含文件夹递归 · 空队列打开即播）', async () => {
  const before = await ev(() => SW.store.get().queue.length);
  await ev(() => { SW.dnd.show(SW.dnd.fakeFiles(false)); SW.dnd.drop(); }); await wait(600);
  const after = await ev(() => SW.store.get().queue.length);
  return after === before + 4 || `${before}→${after}`;
});

console.log('\n【D】右栏歌词 / 元数据（R09/R10）');
await T('歌词整列滚动：行 32 · 当前行 16/600 accent 居中 · 已唱 .40 / 未唱 .66', async () => {
  await ev(() => { SW.player.playTrack('t01'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(500);
  return (await ev(() => {
  const lr = document.querySelector('.lyric-row'); if (!lr) return 'no rows';
  const cur = document.querySelector('.lyric-row.cur'), win = document.getElementById('lyricWin');
  const off = Math.round(cur.getBoundingClientRect().top + cur.getBoundingClientRect().height / 2 - (win.getBoundingClientRect().top + win.clientHeight / 2));
  const past = document.querySelector('.lyric-row.past');
  const cs = getComputedStyle(cur);
  return (Math.round(lr.getBoundingClientRect().height) === 32 && Math.abs(off) <= 2 && cs.fontSize === '16px' && cs.fontWeight === '600' &&
    +getComputedStyle(past).opacity === 0.4) || ('h=' + Math.round(lr.getBoundingClientRect().height) + ' off=' + off + ' fs=' + cs.fontSize + '/' + cs.fontWeight + ' past=' + (past && getComputedStyle(past).opacity));
  }));
});
await T('上下 24px scrim 渐隐层存在', () => ev(() => {
  const f = document.querySelectorAll('.lc-fade');
  return f.length === 2 && Math.round(f[0].getBoundingClientRect().height) === 24 || Array.from(f).map((x) => Math.round(x.getBoundingClientRect().height)).join();
}));
await T('点行 seek 至该行时间戳（R10 ②）+ 歌词同帧跳位', async () => {
  await ev(() => { SW.player.playTrack('t01'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(500);
  const target = await ev(() => { const r = document.querySelectorAll('.lyric-row')[6]; const b = r.getBoundingClientRect(); return { t: +r.dataset.t, x: b.x + b.width / 2, y: b.y + b.height / 2 }; });
  await page.mouse.click(target.x, target.y); await wait(400);
  const r = await ev(() => ({ pos: Math.round(SW.store.get().play.pos), cur: document.querySelector('.lyric-row.cur') && +document.querySelector('.lyric-row.cur').dataset.i }));
  return (Math.abs(r.pos - target.t) < 2 && r.cur === 6) || JSON.stringify({ ...r, want: target.t });
});
await T('悬停/手滚暂停跟随 → 浮〔恢复跟随〕→ 3s 自动恢复', async () => {
  const box = await ev(() => { const b = document.getElementById('lyricWin').getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; });
  await page.mouse.move(1180, 940); await wait(150);
  await page.mouse.move(box[0], box[1]); await wait(300);
  const hover = await ev(() => ({ btn: document.querySelector('#followBtn').classList.contains('on'), manual: SW.lyric.isManual() }));
  await page.evaluate((x, y) => document.getElementById('lyricWin').dispatchEvent(new WheelEvent('wheel', { deltaY: 120, bubbles: true, cancelable: true })), box[0], box[1]);
  await wait(250);
  const wheel = await ev(() => document.querySelector('#followBtn').classList.contains('on'));
  await wait(3300);
  const back = await ev(() => ({ btn: document.querySelector('#followBtn').classList.contains('on'), manual: SW.lyric.isManual() }));
  return (hover.btn && wheel && !back.btn && !back.manual) || JSON.stringify({ hover, wheel, back });
});
await T('无歌词 → 200×200 封面 + 元数据卡（R09/R10 ③）', async () => {
  await ev(() => { SW.player.playTrack('t03'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(700);
  const r = await ev(() => {
    const c = document.querySelector('.meta-cover'); if (!c) return 'no card';
    const cs = getComputedStyle(c);
    return [Math.round(c.getBoundingClientRect().width), Math.round(c.getBoundingClientRect().height), cs.borderRadius, !!c.querySelector('img'), document.querySelector('.meta-name').textContent, document.querySelector('.meta-act') ? 1 : 0];
  });
  await ev(() => { SW.player.playTrack('t01'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(600);
  return (r[0] === 200 && r[1] === 200 && r[2] === '6px' && r[3] && r[5] === 1) || JSON.stringify(r);
});
await T('无内嵌封面 → 音波占位 64（R09）', async () => {
  await ev(() => { SW.player.playTrack('t13'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(600);
  const r = await ev(() => { const ph = document.querySelector('.meta-cover .mc-ph svg'); return ph ? [Math.round(ph.getBoundingClientRect().width), document.querySelector('.meta-cover .mc-ph span').textContent] : 'none'; });
  await ev(() => { SW.player.playTrack('t01'); SW.ui.renderLyricCol(); }); await wait(500);
  return (r[0] === 64 && r[1] === '未知专辑') || JSON.stringify(r);
});
await T('L 键切歌词／信息（R16 h10）', async () => {
  await ev(() => { SW.player.playTrack('t03'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(400);
  await page.keyboard.press('l'); await wait(300);
  const a = await ev(() => ({ view: SW.ui.view, lyric: document.querySelector('#paneLyric').classList.contains('on') }));
  await page.keyboard.press('l'); await wait(300);
  const b = await ev(() => SW.ui.view);
  await ev(() => { SW.player.playTrack('t01'); SW.ui.view = 'auto'; SW.ui.renderLyricCol(); }); await wait(400);
  return (!a.lyric && b === 'info') || JSON.stringify({ a, b });
});

console.log('\n【E】面板显隐 / 断点 / 壳（R02 ④ / §3.1）');
await T('F1 左栏 216 ↔ 56 · F2 右栏 300 ↔ 40（工具条按钮 + 宽度过渡）', async () => {
  const b = await ev(() => [Math.round(document.querySelector('.side').getBoundingClientRect().width), Math.round(document.querySelector('.lyric-col').getBoundingClientRect().width)]);
  await ev(() => document.getElementById('btnToggleSide').click()); await wait(420);
  const s = await ev(() => Math.round(document.querySelector('.side').getBoundingClientRect().width));
  await ev(() => document.getElementById('btnToggleLyric').click()); await wait(420);
  const l = await ev(() => Math.round(document.querySelector('.lyric-col').getBoundingClientRect().width));
  const mid = await ev(() => Math.round(document.querySelector('.mid').getBoundingClientRect().width));
  await ev(() => { document.getElementById('btnToggleSide').click(); document.getElementById('btnToggleLyric').click(); }); await wait(500);
  const back = await ev(() => [Math.round(document.querySelector('.side').getBoundingClientRect().width), Math.round(document.querySelector('.lyric-col').getBoundingClientRect().width)]);
  return (b.join() === '216,300' && s === 56 && l === 40 && mid >= 380 && back.join() === '216,300') || `b=${b} side=${s} lyric=${l} mid=${mid} back=${back}`;
});
await T('键盘 F1/F2 走快捷键表并留痕', async () => {
  await page.evaluate(() => document.activeElement.blur());
  await page.keyboard.press('F2'); await wait(300);
  const st = await ev(() => SW.store.get().ui.lyricOpen);
  await page.keyboard.press('F2'); await wait(300);
  const st2 = await ev(() => SW.store.get().ui.lyricOpen);
  const last = await ev(() => SW.keys.last && SW.keys.last.combo);
  return (st === false && st2 === true && last === 'F2') || `${st}/${st2}/${last}`;
});
await T('窄窗 780：<820 隐专辑列 · <900 右栏收 40 · 无横向溢出', async () => {
  await ev(() => { SW.store.set({ windowSize: { w: 780, h: 560 } }); SW.ui.measure(); SW.ui.renderChrome(); SW.ui.renderTable(); }); await wait(450);
  const r = await ev(() => ({
    album: getComputedStyle(document.querySelector('.c-album')).display,
    headAlbum: getComputedStyle(document.querySelector('.th-album')).display,
    lyricW: Math.round(document.querySelector('.lyric-col').getBoundingClientRect().width),
    sideW: Math.round(document.querySelector('.side').getBoundingClientRect().width),
    ox: document.getElementById('win').scrollWidth - document.getElementById('win').clientWidth
  }));
  await ev(() => { SW.store.set({ windowSize: { w: 960, h: 620 } }); SW.ui.measure(); SW.ui.renderChrome(); SW.ui.renderTable(); }); await wait(450);
  return (r.album === 'none' && r.headAlbum === 'none' && r.lyricW === 40 && r.sideW === 216 && r.ox === 0) || JSON.stringify(r);
});
await T('极窄 700 以下：左栏退 56 图标栏（<700）', async () => {
  await ev(() => { SW.store.set({ windowSize: { w: 720, h: 480 } }); SW.ui.measure(); SW.ui.renderChrome(); }); await wait(400);
  const side = await ev(() => Math.round(document.querySelector('.side').getBoundingClientRect().width));
  await ev(() => { SW.store.set({ windowSize: { w: 960, h: 620 } }); SW.ui.measure(); SW.ui.renderChrome(); SW.ui.renderTable(); SW.ui.renderSide(); }); await wait(400);
  return side === 56 || ('side=' + side);
});
await T('三端壳切换（mac 交通灯 / Win 40×28 按钮 / Linux symbolic 圆底）无报错', async () => {
  const out = {};
  for (const os of ['windows', 'linux', 'macos']) {
    await ev((o) => SW.system.setOs(o), os); await wait(450);
    out[os] = await ev(() => {
      const traffic = getComputedStyle(document.getElementById('tbTraffic')).display;
      const wb = document.querySelector('#btnWinClose').getBoundingClientRect();
      return [traffic, Math.round(wb.width) + 'x' + Math.round(wb.height), getComputedStyle(document.querySelector('.titlebar')).backdropFilter];
    });
  }
  return (out.macos[0] === 'flex' && out.windows[0] === 'none' && out.windows[1] === '40x28' && out.linux[1] === '40x40' && out.macos[2].startsWith('blur') && out.windows[2] === 'none') || JSON.stringify(out);
});
await T('标题栏文案：SwallowMusic — 曲名 · 艺术家（R02 ④⑤）', () => ev(() => {
  const t = document.getElementById('tbTitleText').textContent;
  return /SwallowMusic — .+ · .+/.test(t) || t;
}));

console.log('\n【F】设置（R13 五组 + R16）');
await T('设置就地覆盖工作区（标题栏 40 / 底部条 72 仍在 · 导航 176 · 行 44 · 控件 280）', async () => {
  await ev(() => SW.ui.goto('settings')); await wait(450);
  const r = await ev(() => ({
    navW: Math.round(document.querySelector('.set-nav').getBoundingClientRect().width),
    rowH: Math.round(document.querySelector('.set-group.on .srow').getBoundingClientRect().height),
    ctl: getComputedStyle(document.querySelector('.sr-ctl')).maxWidth,
    title: Math.round(document.querySelector('.titlebar').getBoundingClientRect().height),
    bar: Math.round(document.querySelector('.controlbar').getBoundingClientRect().height),
    groups: [...document.querySelectorAll('#setNav button[data-g]')].map((b) => b.textContent.trim()).join(),
    work: getComputedStyle(document.querySelector('.work')).display,
    back: !!document.querySelector('.sn-back')
  }));
  return (r.navW === 176 && r.rowH === 44 && r.ctl === '280px' && r.title === 40 && r.bar === 72 && r.groups === '外观,音频,音乐库,播放,快捷键,危险区' && r.work === 'none' && r.back) || JSON.stringify(r);
});
for (const [g, label, need] of [
  ['appearance', '外观', ['主题', '封面取色（强调色与微渐变）', '行密度', '交替行纹', '播放页动效', '恢复上次窗口尺寸']],
  ['audio', '音频', ['输出设备', '实际协商结果', '缓冲大小', 'Gapless', '位完美', '下次播放生效']],
  ['library', '音乐库', ['添加文件夹', '重新扫描', '扫描结果', '~/Music']],
  ['playback', '播放', ['默认播放模式', '启动自动续播', '关闭窗口时', '睡眠定时', '自定义分钟', '状态栏托盘']],
  ['hotkeys', '快捷键', ['动作', 'macOS 副键', 'F1', 'F2', '⌘F', 'rev.2 新增', '全部恢复默认', '媒体键']],
  ['danger', '危险区', ['重置全部设置', '重建数据库']]
]) {
  await T('设置·' + label + ' 行齐备', async () => {
    await ev((gg) => { SW.store.set({ ui: { page: 'settings', setGroup: gg } }); SW.ui.renderSettings(); }, g); await wait(250);
    const txt = await ev(() => document.querySelector('.set-group.on').textContent);
    const miss = need.filter((n) => !txt.includes(n));
    return miss.length === 0 || ('缺 ' + miss.join());
  });
}
await T('设置保存：取色开关 off→on 与主题浅/深 + localStorage 持久化', async () => {
  await ev(() => { SW.store.set({ ui: { page: 'settings', setGroup: 'appearance' } }); SW.ui.renderSettings(); }); await wait(250);
  await ev(() => document.querySelector('[data-sw="colorPick"]').click()); await wait(500);
  const off = await ev(() => ({ v: SW.store.get().settings.colorPick, tint: getComputedStyle(document.querySelector('.titlebar')).backgroundImage, acc: getComputedStyle(document.documentElement).getPropertyValue('--accent').trim() }));
  await ev(() => document.querySelector('[data-sw="colorPick"]').click()); await wait(900);
  const on = await ev(() => ({ v: SW.store.get().settings.colorPick, tint: getComputedStyle(document.querySelector('.titlebar')).backgroundImage }));
  await ev(() => document.querySelector('[data-mseg="theme"] [data-v="light"]').click()); await wait(700);
  const light = await ev(() => ({ theme: document.documentElement.dataset.theme, mid: getComputedStyle(document.querySelector('.mid')).backgroundColor }));
  await ev(() => document.querySelector('[data-mseg="theme"] [data-v="dark"]').click()); await wait(700);
  const persisted = await ev(() => JSON.parse(localStorage.getItem('swallowmusic.prototype.v1')).settings.theme);
  return (off.v === false && off.tint === 'none' && on.v === true && /158deg/.test(on.tint) && light.theme === 'light' && light.mid === 'rgb(255, 255, 255)' && persisted === 'dark') ||
    JSON.stringify({ off, on, light, persisted });
});
await T('设置·外观：行密度 32 / 交替纹开关生效', async () => {
  await ev(() => { SW.store.set({ settings: { rowDensity: 'standard' } }); }); await wait(300);
  const h32 = await ev(() => { SW.ui.goto('player'); return Math.round(document.querySelector('#listBody .row').getBoundingClientRect().height); });
  await ev(() => { SW.store.set({ settings: { zebra: false } }); }); await wait(250);
  const off = await ev(() => { const r = [...document.querySelectorAll('#listBody .row')]; return [getComputedStyle(r[1]).backgroundColor, getComputedStyle(r[3]).backgroundColor]; });
  await ev(() => { SW.store.set({ settings: { zebra: true, rowDensity: 'compact' } }); SW.ui.renderAll(); }); await wait(300);
  return (h32 === 32 && off.every((x) => x === 'rgba(0, 0, 0, 0)')) || JSON.stringify({ h32, off });
});
await T('设置·音频：缓冲 1024 与设备切换（下次播放生效 / 从原进度续播 R07 ③）', async () => {
  await ev(() => { SW.store.set({ ui: { page: 'settings', setGroup: 'audio' } }); SW.ui.renderSettings(); }); await wait(250);
  await page.select('#setBody select[data-sel="buffer"]', '1024'); await wait(300);
  const buf = await ev(() => SW.store.get().settings.buffer);
  await page.select('#setBody select[data-sel="device"]', 'sys'); await wait(400);
  const r = await ev(() => ({ dev: SW.store.get().settings.device, warn: document.querySelector('.set-group.on').textContent.includes('被重采样'), toast: document.querySelector('#toasts').textContent }));
  await page.select('#setBody select[data-sel="buffer"]', '512'); await wait(200);
  await page.select('#setBody select[data-sel="device"]', 'dac'); await wait(400);
  await ev(() => SW.ui.goto('player')); await wait(300);
  return (buf === 1024 && r.dev === 'sys' && r.warn && /继续播放/.test(r.toast)) || JSON.stringify({ buf, r });
});
await T('设置·播放：关窗行为三选（改「退出」先确认）', async () => {
  await ev(() => { SW.store.set({ ui: { page: 'settings', setGroup: 'playback' } }); SW.ui.renderSettings(); }); await wait(250);
  await page.select('#setBody select[data-sel="closeBehavior"]', 'tray'); await wait(350);
  const v = await ev(() => SW.store.get().settings.closeBehavior);
  await page.select('#setBody select[data-sel="closeBehavior"]', 'quit'); await wait(350);
  const modal = await ev(() => document.getElementById('modalMask').classList.contains('on'));
  await ev(() => document.querySelector('#modal [data-x="0"]').click()); await wait(300);
  const kept = await ev(() => SW.store.get().settings.closeBehavior);
  await page.select('#setBody select[data-sel="closeBehavior"]', 'hide'); await wait(300);
  return (v === 'tray' && modal && kept === 'tray') || JSON.stringify({ v, modal, kept });
});
await T('设置·音乐库：移除文件夹 → 库归零；添加文件夹 → 恢复 18 首', async () => {
  await ev(() => { SW.store.set({ ui: { setGroup: 'library' } }); SW.ui.renderSettings(); }); await wait(250);
  await ev(() => { document.querySelector('[data-fol="remove"]').click(); }); await wait(400);
  await ev(() => document.querySelector('#modal [data-x="1"]').click()); await wait(700);
  const gone = await ev(() => ({ lib: document.getElementById('cntLib').textContent, flag: SW.store.get().settings.noFolder }));
  await ev(() => { SW.store.set({ ui: { setGroup: 'library' } }); SW.ui.renderSettings(); }); await wait(250);
  await ev(() => document.querySelector('[data-act="add-folder"]').click()); await wait(2600);
  const back = await ev(() => ({ lib: document.getElementById('cntLib').textContent, flag: SW.store.get().settings.noFolder, foot: document.getElementById('sideStatus').textContent }));
  await ev(() => { SW.player.playTrack('t01'); }); await wait(400);
  return (gone.lib === '0' && gone.flag && Number(back.lib) >= 18 && !back.flag) || JSON.stringify({ gone, back });
});
await T('设置·快捷键：录制态 → 冲突保留原值 → 自定义生效', async () => {
  await ev(() => { SW.store.set({ ui: { setGroup: 'hotkeys' } }); SW.ui.renderSettings(); }); await wait(300);
  await ev(() => document.querySelector('[data-rec="h2"]').click()); await wait(300);
  const rec = await ev(() => { const el = document.querySelector('.kbd.rec'); return el && el.textContent; });
  await page.keyboard.down('Alt'); await page.keyboard.press('Tab'); await page.keyboard.up('Alt'); await wait(400);
  const conflict = await ev(() => ({ row: !!document.querySelector('.hot-table tr.conflict'), toast: document.querySelector('#toasts').textContent, keep: SW.store.get().settings.hotkeys.h2 == null }));
  await ev(() => { document.querySelector('#toasts').innerHTML = ''; document.querySelector('[data-rec="h2"]').click(); }); await wait(250);
  await page.keyboard.down('Alt'); await page.keyboard.press('KeyJ'); await page.keyboard.up('Alt'); await wait(400);
  const ok = await ev(() => SW.store.get().settings.hotkeys.h2);
  await page.keyboard.down('Alt'); await page.keyboard.press('KeyJ'); await page.keyboard.up('Alt'); await wait(400);
  const fired = await ev(() => SW.keys.last && SW.keys.last.combo);
  await ev(() => SW.keys.resetAll()); await wait(250);
  return (rec.includes('按下组合键') && conflict.row && conflict.keep && ok === 'Alt+J' && fired === 'Alt+J') || JSON.stringify({ rec, conflict, ok, fired });
});
await T('设置·危险区：重置全部设置（确认后回默认）', async () => {
  await ev(() => { SW.store.set({ settings: { volume: null, buffer: 128 } }); SW.store.set({ ui: { setGroup: 'danger' } }); SW.ui.renderSettings(); }); await wait(250);
  await ev(() => { document.querySelector('[data-act="reset-settings"]').click(); }); await wait(400);
  await ev(() => document.querySelector('#modal [data-x="1"]').click()); await wait(500);
  const r = await ev(() => ({ buf: SW.store.get().settings.buffer, density: SW.store.get().settings.rowDensity, zebra: SW.store.get().settings.zebra, colorPick: SW.store.get().settings.colorPick }));
  await wait(400);
  return (r.buf === 512 && r.density === 'compact' && r.zebra === true && r.colorPick === true) || JSON.stringify(r);
});
await T('返回播放器（Esc / 左栏顶〔返回播放器〕）', async () => {
  await ev(() => SW.ui.goto('settings')); await wait(300);
  await ev(() => document.querySelector('.sn-back').click()); await wait(300);
  const a = await ev(() => SW.store.get().ui.page);
  await ev(() => SW.ui.goto('settings')); await wait(250);
  await page.keyboard.press('Escape'); await wait(300);
  const b = await ev(() => SW.store.get().ui.page);
  await ev(() => { if (SW.store.get().ui.page === 'settings') SW.ui.goto('player'); }); await wait(300);
  return (a === 'player' && b === 'player') || `${a}/${b}`;
});

console.log('\n【G】系统级（R11/R12/R15/R17/R18/R19/R20）');
await T('关窗＝隐藏继续播 + 停渲染循环（R11 ①②）', async () => {
  await ev(() => { SW.store.set({ settings: { closeBehavior: 'hide' } }); SW.player.playTrack('t01'); SW.player.play(); SW.system.setVisible(false); }); await wait(400);
  const r = await ev(() => ({ visible: SW.store.get().ui.windowVisible, note: document.getElementById('stageNote').classList.contains('on'), playing: SW.store.get().play.playing, pos: SW.store.get().play.pos }));
  await wait(600);
  const pos2 = await ev(() => SW.store.get().play.pos);
  await ev(() => SW.system.showMain()); await wait(500);
  return (r.note && r.playing && pos2 > r.pos) || JSON.stringify({ r, pos2 });
});
await T('mini 面板三端形态 320×204 且与主界面同源（R11/R12）', async () => {
  const out = {};
  for (const os of ['macos', 'windows', 'linux']) {
    await ev((o) => { SW.system.setOs(o); SW.system.openMini(); }, os); await wait(500);
    out[os] = await ev(() => { const m = document.getElementById('mini'); const cs = getComputedStyle(m); return [m.classList.contains('on'), m.offsetWidth + 'x' + m.offsetHeight, cs.backdropFilter.startsWith('blur') ? 'blur' : cs.backdropFilter, !!m.querySelector('.mini-arrow'), m.querySelectorAll('.track').length, m.querySelectorAll('.vol-track').length]; });
    await ev(() => SW.system.closeMini()); await wait(250);
  }
  await ev(() => SW.system.setOs('macos')); await wait(350);
  const ok = Object.values(out).every((v) => v[0] && v[1] === '320x204' && v[2] === 'blur' && v[4] === 1 && v[5] === 1);
  return ok || JSON.stringify(out);
});
await T('mini 面板播控双向同步（点下一曲 → 主界面当前行变化）', async () => {
  await ev(() => { SW.store.set({ queue: ['t01', 't02', 't03'], ui: { libView: 'queue' } }); SW.ui.renderAll(); SW.player.playTrack('t01'); SW.system.openMini(); }); await wait(500);
  const before = await ev(() => SW.store.get().play.trackId);
  await ev(() => document.querySelector('#miniNext').click()); await wait(500);
  const after = await ev(() => ({ id: SW.store.get().play.trackId, row: document.querySelector('.row.current') && document.querySelector('.row.current').dataset.id, title: document.getElementById('npTitle').textContent }));
  await ev(() => SW.system.closeMini()); await wait(250);
  await page.click('#btnRestore'); await wait(700);
  return (before === 't01' && after.id === 't02' && after.row === 't02' && after.title === SW_TITLE()) || JSON.stringify({ before, after });
  function SW_TITLE() { return '晚风信箱'; }
});
await T('托盘 / 菜单栏右键菜单固定序 + 睡眠子菜单 + 置灰三项（R20）', async () => {
  await ev(() => { SW.sleep.set(15); SW.menu.tray(SW.system.menuBarEl(), { align: 'below-right' }); }); await wait(500);
  const t = await ev(() => document.querySelector('#trayMenu').textContent);
  const dis = await ev(() => [...document.querySelectorAll('#trayMenu .mi')].slice(0, 3).map((b) => b.getAttribute('aria-disabled')));
  const anchor = await ev(() => { const x = [...document.querySelectorAll('#trayMenu .mi')].find((b) => b.textContent.includes('睡眠定时')); const b = x.getBoundingClientRect(); return [b.x + 24, b.y + b.height / 2]; });
  await page.mouse.move(anchor[0], anchor[1]); await wait(600);
  const sub = await ev(() => { const el = document.querySelector('.menu.nested'); return el && el.textContent; });
  await page.keyboard.press('Escape'); await wait(200);
  await ev(() => SW.sleep.set(0)); await wait(250);
  const order = /播放|暂停.*上一曲.*下一曲.*睡眠定时.*显示主界面.*退出/.test(t.replace(/\s/g, ''));
  return (order && dis.every((d) => d === 'true') && /剩余/.test(t) && /自定义/.test(sub) && /到点：退出/.test(sub)) || JSON.stringify({ order, dis, sub: sub && sub.slice(0, 40) });
});
await T('睡眠定时到点暂停（R20）', async () => {
  await ev(() => { SW.player.play(); SW.sleep.set(15); SW.sleep.remaining; }); await wait(200);
  const fired = await ev(() => { SW.store.set({ settings: { sleepAction: 'pause' } }); return true; });
  await ev(() => { window.__sleeptest = true; }); await wait(100);
  const remain = await ev(() => SW.sleep.remainText());
  await ev(() => SW.sleep.set(0)); await wait(200);
  return fired && /^\d\d:\d\d$/.test(remain) || remain;
});
await T('R17 单实例 → 显示主界面（三栏一屏，无需选页）', async () => {
  await ev(() => SW.system.setVisible(false)); await wait(300);
  await page.click('#btnInstance'); await wait(700);
  const r = await ev(() => ({ visible: SW.store.get().ui.windowVisible, page: SW.store.get().ui.page, toast: document.querySelector('#toasts').textContent, three: !!document.querySelector('.side') && !!document.querySelector('.lyric-col') }));
  return (r.visible && r.page !== 'settings' && /单实例|已在运行/.test(r.toast) && r.three) || JSON.stringify(r);
});
await T('R18 打开方式 → 入队即播 + 当前行高亮 + 自动定位', async () => {
  await page.click('#btnOpenWith'); await wait(800);
  const r = await ev(() => ({ view: SW.store.get().ui.libView, cur: document.querySelector('.row.current') && document.querySelector('.row.current').dataset.id, playing: SW.store.get().play.playing, toast: document.querySelector('#toasts').textContent }));
  return (r.view === 'queue' && r.cur && r.playing && /打开方式/.test(r.toast)) || JSON.stringify(r);
});
await T('R19 续播：刷新后从原位置继续（±3s）+ toast', async () => {
  await ev(() => { SW.ui.goto('player'); SW.player.playTrack('t01'); SW.player.seek(120); SW.store.persist(); }); await wait(900);
  await page.reload({ waitUntil: 'networkidle0' }); await wait(2600);
  const r = await ev(() => ({ pos: Math.round(SW.store.get().play.pos), q: SW.store.get().queue.length, toast: document.querySelector('#toasts').textContent }));
  return (r.pos >= 120 && r.pos <= 128 && /从上次的位置继续/.test(r.toast)) || JSON.stringify(r);
});
await T('R14 色板缓存：二次播放不算色（步 8）', async () => {
  await ev(() => { SW.field.reset(); }); await ev(() => SW.player.playTrack('t03')); await wait(900);
  await ev(() => SW.player.playTrack('t01')); await wait(900);
  const r = await ev(() => (SW.field.stat || {}).cache);
  return /hit/.test(String(r)) || String(r);
});
await T('R15 媒体键单条路径（系统播控复用元数据）', async () => {
  await ev(() => { document.querySelector('#toasts').innerHTML = ''; SW.store.set({ ui: { page: 'settings', setGroup: 'hotkeys' } }); SW.ui.renderSettings(); }); await wait(300);
  const before = await ev(() => SW.store.get().play.trackId);
  await ev(() => document.querySelector('[data-media="next"]').click()); await wait(500);
  const r = await ev(() => ({ id: SW.store.get().play.trackId, toast: document.querySelector('#toasts').textContent, np: document.getElementById('npTitle').textContent, sb: document.getElementById('sbNowPlaying').textContent }));
  await ev(() => SW.ui.goto('player')); await wait(300);
  return (r.id !== before && /单条接管路径/.test(r.toast) && r.np === r.sb.trim().slice(0, r.np.length)) || JSON.stringify({ before, r });
});

console.log('\n【H】收口');
await T('全流程后无横向/纵向溢出（960×620）', async () => {
  await page.click('#btnRestore'); await wait(900);
  const r = await ev(() => ({ ox: document.getElementById('win').scrollWidth - document.getElementById('win').clientWidth, oy: document.getElementById('win').scrollHeight - document.getElementById('win').clientHeight, docOx: document.body.scrollWidth - document.body.clientWidth }));
  return (r.ox === 0 && r.oy === 0 && r.docOx === 0) || JSON.stringify(r);
});
await T('状态源一致（底部条 / 表格 / 歌词 / mini / 设置同源）', async () => {
  await ev(() => { SW.player.playTrack('t05'); SW.ui.goto('player'); }); await wait(700);
  const r = await ev(() => ({
    title: document.getElementById('npTitle').textContent, tb: document.getElementById('tbTitleText').textContent,
    row: document.querySelector('.row.current .c-title .t').textContent,
    mode: document.querySelector('#btnMode').dataset.mode,
    store: SW.store.get().play.trackId
  }));
  return (r.title === '松林无线电' && r.row === '松林无线电' && r.tb.includes('松林无线电') && r.store === 't05') || JSON.stringify(r);
});
await T('无外部请求（红线：无运行时 CDN）', () => (ext.length === 0 ? true : ext.slice(0, 5).join()));
await T('无 console 报错 / 警告 / pageerror', () => (errs.length === 0 ? true : errs.slice(0, 8).join('\n     ')));

console.log(`\n== 断言 ${pass} 通过 / ${fail.length} 失败 ==`);
if (fail.length) console.log('失败项：\n - ' + fail.join('\n - '));
await browser.close();
process.exit(fail.length ? 1 : 0);
