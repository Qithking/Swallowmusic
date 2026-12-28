/* v4 冒烟：加载 http://127.0.0.1:8931/index.html，收集 console/pageerror，并做一次基础断言。
   用法：node tools/smoke.mjs [url]        （快速排查用，正式断言见 tools/selfcheck.mjs） */
import puppeteer from 'puppeteer-core';

const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const BASE = process.argv[2] || 'http://127.0.0.1:8931/index.html';
const browser = await puppeteer.launch({ executablePath: CHROME, headless: 'shell', args: ['--no-sandbox', '--hide-scrollbars'] });
const page = await browser.newPage();
await page.setViewport({ width: 1500, height: 1000 });
const errs = [];
page.on('pageerror', (e) => errs.push('PAGEERR ' + e.message));
page.on('console', (m) => { if (['error', 'warning'].includes(m.type())) errs.push(m.type() + ': ' + m.text()); });
page.on('requestfailed', (r) => errs.push('REQFAIL ' + r.url() + ' ' + (r.failure() || {}).errorText));
await page.goto(BASE, { waitUntil: 'networkidle0' });
await new Promise((r) => setTimeout(r, 2200));
const info = await page.evaluate(() => ({
  hasSW: !!window.SW,
  modules: ['store', 'player', 'ui', 'spec', 'led', 'marquee', 'lyric', 'menu', 'keys', 'dnd', 'system', 'field', 'sleep', 'library'].filter((k) => !window.SW || !window.SW[k]),
  playing: window.SW && SW.store.get().play.playing,
  specRunning: window.SW && SW.spec.running(),
  ledRunning: window.SW && SW.led.running(),
  rows: document.querySelectorAll('#listBody .row').length,
  cur: document.querySelectorAll('#listBody .row.current').length,
  sum: (document.getElementById('lmSum') || {}).textContent,
  clock: (document.getElementById('ledCanvas') || {}).width,
  specFrames: window.SW && SW.spec.frames(),
  theme: document.documentElement.dataset.theme,
  winSize: (() => { const w = document.getElementById('win'); return w ? [w.offsetWidth, w.offsetHeight] : null; })(),
}));
console.log(JSON.stringify(info, null, 1));
console.log(errs.length ? 'ERRORS:\n' + errs.join('\n') : 'NO ERRORS');
await browser.close();
