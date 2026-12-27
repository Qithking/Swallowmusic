import puppeteer from 'puppeteer-core';
import fs from 'node:fs';
const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const BASE = 'http://127.0.0.1:8931/index.html';
const OUT = '/Users/thking/code/codeBuddy/SwallowMusic/.work/prototyping/screenshot/';
fs.mkdirSync(OUT, { recursive: true });
const browser = await puppeteer.launch({ executablePath: CHROME, headless: 'shell', args: ['--no-sandbox', '--force-color-profile=srgb', '--hide-scrollbars'] });
const page = await browser.newPage();
await page.setViewport({ width: 1620, height: 1400, deviceScaleFactor: 2 });
page.on('pageerror', e => console.log('PAGE-ERR:', e.message));
page.on('console', m => { if (m.type() === 'error') console.log('CONSOLE-ERR:', m.text()); });
await page.goto(BASE, { waitUntil: 'networkidle0' });
await new Promise(r => setTimeout(r, 1500));
const shot = async n => { const b = await page.screenshot({ path: OUT + n }); console.log('✓', n); };
const click = s => page.$eval(s, e => e.click()).catch(() => {});
const os = async v => { await click(`#segOs button[data-os="${v}"]`); await new Promise(r => setTimeout(r, 450)); };
const pg = async v => { await click(`#segPage button[data-page="${v}"]`); await new Promise(r => setTimeout(r, 650)); };
const th = async v => { await click(`#segTheme button[data-theme="${v}"]`); await new Promise(r => setTimeout(r, 650)); };
const wait = ms => new Promise(r => setTimeout(r, ms));

for (const [o, label] of [['macos', 'macOS'], ['windows', 'Windows'], ['linux', 'Linux']]) { await os(o); await pg('player'); await wait(550); await shot(`R02-播放主界面-${label}.png`); }
await os('macos'); await th('light'); await wait(550); await shot('R13-播放主界面-浅色.png'); await th('dark'); await wait(450);
await click('[data-view="lyric"]'); await wait(900); await shot('R10-播放主界面-歌词.png');
await click('#btnEmpty'); await wait(650); await shot('R03-播放主界面-空态.png'); await click('#btnRestore'); await wait(800);
await click('#btnVol'); await wait(450); await shot('R03-音量弹层.png'); await click('#btnVol'); await wait(350);
await click('#btnMode'); await click('#btnMode'); await wait(450); await shot('R04-播放模式-单曲循环.png'); await click('#btnMode'); await wait(350);
await click('#btnScan'); await wait(450); await shot('R01-列表页-扫描中.png'); await wait(3500);
await pg('library'); await wait(550); await click('[data-view="queue"]'); await wait(550); await shot('R05-播放列表-队列.png');
await click('[data-view="library"]'); await wait(650); await shot('R01-音乐库-库视图.png');
const r = await page.evaluate(() => { const row = document.querySelector('[data-view="library"] .row, [data-view="library"] li, [data-view="library"] tr'); if (!row) return null; const b = row.getBoundingClientRect(); return [b.x + 80, b.y + b.height / 2]; });
if (r) { await page.mouse.click(r[0], r[1], { button: 'right' }); await wait(550); await shot('R05-右键菜单.png'); await page.mouse.click(r[0], 1380); await wait(300); }
await click('#btnDrag'); await wait(550); await shot('R05-拖拽入窗遮罩.png'); await wait(1300);
await pg('settings'); await wait(550);
const names = ['外观', '音频', '音乐库', '播放', '快捷键'];
const sel = '#setNav button, #setNav .item, #setNav a, #setNav [role=tab]';
const n = await page.$$eval(sel, els => els.length).catch(() => 0);
for (let i = 0; i < Math.min(5, n); i++) { await page.$$eval(sel, (els, j) => els[j].click(), i); await wait(500); await shot(`R13-设置-${names[i]}.png`); }
const kr = await page.evaluate(() => { const el = document.querySelector('.key-cap, .cap, [data-keysrow]'); if (el) { el.click(); return 1; } return 0; });
if (kr) { await wait(450); await shot('R16-快捷键-录制态.png'); await page.keyboard.press('Escape'); }
await os('macos'); await pg('player'); await wait(450);
await click('#btnMenuBar'); await wait(650); await shot('R12-mini面板-macOS.png'); await click('#btnMenuBar'); await wait(400);
await click('#btnTrayMenu'); await wait(550); await shot('R12-托盘菜单-macOS.png'); await wait(250); await page.keyboard.press('Escape');
await os('windows'); await wait(450); await click('#btnTrayLeft'); await wait(650); await shot('R12-mini面板-Windows.png'); await click('#btnTrayLeft'); await wait(400);
await click('#btnTrayRight'); await wait(550); await shot('R12-托盘菜单-Windows.png'); await page.keyboard.press('Escape'); await wait(300);
await os('linux'); await wait(450); await click('#btnTrayLeft'); await wait(650); await shot('R12-mini面板-Linux.png');
await click('#btnInstance'); await wait(450); await shot('R17-单实例提示.png');
await click('#btnOpenWith'); await wait(550); await shot('R18-打开方式入队.png');
await click('#btnTrayMenu'); await wait(550);
const hv = await page.evaluate(() => { const items = [...document.querySelectorAll('#trayMenu *')]; const t = items.find(x => x.textContent.trim().startsWith('睡眠定时') && x.children.length === 0); if (t) { const b = t.getBoundingClientRect(); return [b.x + 20, b.y + b.height / 2]; } return null; });
if (hv) { await page.mouse.move(hv[0], hv[1]); await wait(650); await shot('R20-睡眠定时子菜单.png'); }
await page.keyboard.press('Escape'); await wait(300);
await os('macos'); await click('#btnNarrow'); await pg('player'); await wait(850); await shot('R02-播放主界面-窄窗880.png');
await browser.close();
console.log('DONE');
