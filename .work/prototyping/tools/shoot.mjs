/* 定稿后一次性截图（v6.5 定稿 + 删除自定义分钟）：node tools/shoot.mjs（需本地 8931 静态服务） */
import puppeteer from 'puppeteer-core';
import fs from 'node:fs';
import path from 'node:path';

const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const BASE = 'http://127.0.0.1:8931/index.html';
const OUT = '/Users/thking/code/codeBuddy/SwallowMusic/.work/prototyping/screenshot/';
fs.mkdirSync(OUT, { recursive: true });
for (const f of fs.readdirSync(OUT)) if (f.endsWith('.png')) fs.unlinkSync(path.join(OUT, f));

const browser = await puppeteer.launch({
  executablePath: CHROME, headless: 'shell',
  args: ['--no-sandbox', '--force-color-profile=srgb', '--hide-scrollbars']
});
const page = await browser.newPage();
await page.setViewport({ width: 1620, height: 1400, deviceScaleFactor: 2 });
const errors = [];
page.on('pageerror', (e) => { errors.push('PAGE-ERR: ' + e.message); console.log('PAGE-ERR:', e.message); });
page.on('console', (m) => { if (m.type() === 'error') { errors.push('CONSOLE-ERR: ' + m.text()); console.log('CONSOLE-ERR:', m.text()); } });

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const ev = (fn, ...args) => page.evaluate(fn, ...args);
const click = (sel) => page.$eval(sel, (e) => e.click()).catch(() => {});
const clearToasts = () => ev(() => { const t = document.getElementById('toasts'); if (t) t.innerHTML = ''; });
const shot = async (name) => {
  await wait(120);
  const file = OUT + name;
  await page.screenshot({ path: file });
  const size = fs.statSync(file).size;
  console.log('✓', name, size);
  if (!size) errors.push('EMPTY: ' + name);
};
const setTheme = async (v) => { await click(`#segTheme button[data-theme="${v}"]`); await wait(700); await clearToasts(); };
const setOs = async (v) => { await click(`#segOs button[data-os="${v}"]`); await wait(500); await clearToasts(); };
const setDock = async (v) => { await click(`#segDock button[data-dock="${v}"]`); await wait(800); await clearToasts(); };
const play = () => ev(() => { SW.player.setTrack('t01', { playing: true, pos: 74 }); SW.ui.renderAll(); });

await page.goto(BASE, { waitUntil: 'networkidle0' });
await ev(() => localStorage.clear());
await page.reload({ waitUntil: 'networkidle0' });
await wait(1300);
await ev(() => { document.getElementById('dock').classList.remove('on'); });
await play();
await wait(1800);
await clearToasts();

/* ---------- R02 播放主界面：三端 × 主题 × 四区域形态 × 宽窗 ---------- */
await shot('R02-播放主界面-macOS浅色.png');
await setTheme('dark'); await wait(500);
await shot('R02-播放主界面-macOS深色.png');
await setTheme('light');
await setOs('windows'); await wait(300);
await shot('R02-播放主界面-Windows.png');
await setOs('linux'); await wait(300);
await shot('R02-播放主界面-Linux.png');
await setOs('macos');
await setDock('all'); await wait(300);
await shot('R02-四区域-三区磁吸.png');
await setDock('sep'); await wait(300);
await shot('R02-四区域-全部独立.png');
await setDock('nl');
await ev(() => { SW.store.set({ windowSize: { w: 560, h: 720 } }); SW.dock.apply(); SW.ui.renderAll(); });
await wait(700); await clearToasts();
await shot('R02-播放主界面-宽窗.png');
await ev(() => { SW.store.set({ windowSize: { w: 420, h: 660 } }); SW.dock.apply(); SW.ui.renderAll(); });
await wait(600);

/* ---------- R04 播放模式 ---------- */
await ev(() => { SW.player.setMode('one'); SW.ui.renderAll(); });
await wait(700); await clearToasts();
await shot('R04-播放模式-单曲循环.png');
await ev(() => { SW.player.setMode('order'); SW.ui.renderAll(); });
await wait(500);

/* ---------- R01 音乐库（库视图 / 扫描中） ---------- */
await click('#tabLibrary'); await wait(800); await clearToasts();
await shot('R01-音乐库-库视图.png');
await click('#btnScan'); await wait(900); await clearToasts();
await shot('R01-音乐库-扫描中.png');
await page.waitForFunction(() => SW.store.get().ui.scanning === false, { timeout: 12000 });
await wait(600); await clearToasts();

/* ---------- R09 元数据弹窗（库视图右键入口） ---------- */
const rowBox = await ev(() => {
  const row = document.querySelector('#listBody .row');
  if (!row) return null;
  const b = row.getBoundingClientRect();
  return { x: b.x + 80, y: b.y + b.height / 2 };
});
if (rowBox) {
  await page.mouse.click(rowBox.x, rowBox.y, { button: 'right' });
  await wait(700);
  await shot('R05-右键菜单.png');
  await ev(() => SW.menu.close());
  await wait(300);
} else errors.push('NO-ROW for context menu');
await ev(() => SW.ui.showMeta(SW.track('t01')));
await wait(500);
await shot('R09-元数据弹窗.png');
await click('#modal [data-close]'); await wait(400);

/* ---------- R05 播放队列 / 清空确认 / 拖入 ---------- */
await click('#tabQueue'); await wait(800); await clearToasts();
await shot('R05-播放队列.png');
await click('#btnClearQueue'); await wait(500);
await shot('R05-清空队列确认.png');
await click('#modal [data-x="0"]'); await wait(400);
await click('#btnDrag'); await wait(520);
await shot('R05-拖入遮罩.png');
await wait(1400);
await ev(() => {
  SW.store.set({ queue: SW.store.defaults.queue.slice(), play: { trackId: 't01', playing: true, pos: 74, mode: 'order' } });
  SW.ui.renderAll();
});
await wait(600); await clearToasts();

/* ---------- R08 拖入非法类型 ---------- */
await click('#btnBadDrag'); await wait(560);
await shot('R08-拖入非法类型.png');
await wait(2400); await clearToasts();

/* ---------- R03 空态 ---------- */
await click('#btnEmpty'); await wait(700); await clearToasts();
await shot('R03-播放控制-空态.png');
await click('#btnRestore'); await wait(900); await clearToasts();
await wait(900);

/* ---------- R13 设置五组（R06 / R14 / R20 相关行） ---------- */
const groups = [['appearance', '外观'], ['audio', '音频'], ['library', '音乐库'], ['playback', '播放'], ['hotkeys', '快捷键']];
for (const [g, label] of groups) {
  await ev((grp) => SW.ui.openSettings(grp), g);
  await wait(700); await clearToasts();
  await shot(`R13-设置-${label}.png`);
}
/* ---------- R16 快捷键录制态 ---------- */
await ev(() => { const k = document.querySelector('#setBody .kbd[data-rec]'); if (k) k.click(); });
await wait(500);
await shot('R16-快捷键-录制态.png');
await page.keyboard.press('Escape'); await wait(300);
/* ---------- R15 媒体键 / 系统播控（设置·快捷键底部按钮） ---------- */
await ev(() => SW.ui.openSettings('hotkeys'));
await wait(500);
await click('#setBody [data-media="play"]'); await wait(450);
await shot('R15-媒体键-系统播控.png');
await ev(() => { SW.player.play(); SW.ui.closeSettings(); });
await wait(500); await clearToasts();

/* ---------- R10 歌词区域（侧列磁吸） ---------- */
await setDock('all'); await wait(900); await clearToasts();
await shot('R10-歌词区域.png');
await setDock('nl'); await wait(500);

/* ---------- R11 主窗隐藏 ---------- */
await click('#tlMin'); await wait(600); await clearToasts();
await shot('R11-主窗隐藏.png');
await ev(() => SW.system.showMain()); await wait(600); await clearToasts();

/* ---------- R12 mini 面板三端 + 托盘菜单 ---------- */
await setOs('macos');
await ev(() => SW.system.openMini()); await wait(700); await clearToasts();
await shot('R12-mini面板-macOS.png');
await ev(() => SW.system.closeMini()); await wait(350);

await setOs('windows'); await wait(400);
await ev(() => SW.system.openMini()); await wait(800); await clearToasts();
await shot('R12-mini面板-Windows.png');
await ev(() => SW.system.closeMini()); await wait(350);

await setOs('linux'); await wait(400);
await ev(() => SW.system.openMini()); await wait(700); await clearToasts();
await shot('R12-mini面板-Linux.png');
await ev(() => SW.system.closeMini()); await wait(350);

/* ---------- R12 Linux 无 StatusNotifier → 主窗顶 56px mini 条 ---------- */
await ev(() => { SW.store.set({ settings: { linuxStatusNotifier: false } }); SW.ui.renderAll(); });
await wait(700); await clearToasts();
await shot('R12-Linux无托盘-mini条.png');
await ev(() => { SW.store.set({ settings: { linuxStatusNotifier: true } }); SW.ui.renderAll(); });
await wait(500);

await setOs('macos'); await wait(500);
await click('#btnTrayMenu'); await wait(600); await clearToasts();
if (!(await ev(() => document.getElementById('trayMenu').classList.contains('on')))) errors.push('TRAY MENU NOT OPEN');
await shot('R12-托盘菜单-macOS.png');

/* ---------- R20 睡眠定时子菜单 / 开启态 / 托盘置灰 ---------- */
const sleepBox = await ev(() => {
  const el = [...document.querySelectorAll('#trayMenu .mi')].find((b) => b.textContent.includes('睡眠定时'));
  if (!el) return null;
  const b = el.getBoundingClientRect();
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
});
if (sleepBox) {
  await page.mouse.move(sleepBox.x, sleepBox.y);
  await wait(700);
  if (!(await ev(() => !!document.querySelector('#stage .menu.nested'))) && !(await ev(() => !!document.querySelector('.menu.nested')))) errors.push('SLEEP SUBMENU NOT OPEN');
  await shot('R20-睡眠定时子菜单.png');
} else errors.push('NO sleep menu item');
await ev(() => SW.menu.close()); await wait(300);

await ev(() => SW.sleep.set(30));
await ev(() => SW.ui.openSettings('playback')); await wait(700); await clearToasts();
await shot('R20-睡眠定时-开启态.png');
await ev(() => SW.ui.closeSettings()); await wait(350);

await click('#btnTrayMenu'); await wait(600); await clearToasts();
if (!(await ev(() => document.getElementById('trayMenu').classList.contains('on')))) errors.push('TRAY MENU NOT OPEN (sleep on)');
await shot('R20-睡眠定时-托盘置灰.png');
await ev(() => SW.menu.close()); await wait(250);
await ev(() => SW.sleep.set(0)); await wait(400);

/* ---------- R17 / R18 / R19 / R07 提示类 ---------- */
await click('#btnInstance'); await wait(550);
await shot('R17-单实例提示.png');
await wait(200); await clearToasts();
await click('#tabQueue'); await wait(500); await clearToasts();
await click('#btnOpenWith'); await wait(900);
await shot('R18-打开方式入队.png');
await ev(() => {
  SW.store.set({ queue: SW.store.defaults.queue.slice(), play: { trackId: 't01', playing: true, pos: 74, mode: 'order' } });
  SW.ui.renderAll();
});
await wait(700); await clearToasts();
await click('#btnResume'); await wait(900);
await shot('R19-续播提示.png');
await wait(300); await clearToasts();
await click('#btnDevice'); await wait(900);
await shot('R07-设备拔出提示.png');
await wait(300);

await browser.close();
const files = fs.readdirSync(OUT).filter((f) => f.endsWith('.png')).sort();
console.log('\n==== 截图汇总 ====');
console.log('文件数:', files.length, '| 错误数:', errors.length);
if (errors.length) console.log(errors.join('\n'));
console.log('DONE');
