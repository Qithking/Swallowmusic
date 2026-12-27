import puppeteer from 'puppeteer-core';
const CHROME = `${process.env.HOME}/Library/Caches/ms-playwright/chromium-1208/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing`;
const OUT = '/Users/thking/code/codeBuddy/SwallowMusic/.work/prototyping/screenshot/';
const browser = await puppeteer.launch({ executablePath: CHROME, headless: 'shell', args: ['--no-sandbox'] });
const page = await browser.newPage();
await page.setViewport({ width: 1620, height: 1400, deviceScaleFactor: 2 });
await page.goto('http://127.0.0.1:8931/index.html', { waitUntil: 'networkidle0' });
const wait = ms => new Promise(r => setTimeout(r, ms));
await wait(1500);
await page.$eval('#segPage button[data-page="library"]', e => e.click()); await wait(600);
await page.$eval('[data-view="library"]', e => e.click()); await wait(700);
// 右键库行（.row 自带 data-view="library"）
const r = await page.evaluate(() => { const row = document.querySelector('.row[data-view="library"]'); const b = row.getBoundingClientRect(); return [b.x + 120, b.y + b.height / 2]; });
await page.mouse.click(r[0], r[1], { button: 'right' }); await wait(500);
await page.screenshot({ path: OUT + 'R05-右键菜单.png' }); console.log('✓ R05-右键菜单.png');
await page.mouse.click(r[0], 1350); await wait(400);
// 快捷键录制态
await page.$eval('#segPage button[data-page="settings"]', e => e.click()); await wait(500);
const nav = await page.$$('#setNav button'); if (nav[4]) await nav[4].click(); await wait(500);
const rec = await page.$('.kbd[data-rec]');
if (rec) { await rec.click(); await wait(400); await page.screenshot({ path: OUT + 'R16-快捷键-录制态.png' }); console.log('✓ R16-快捷键-录制态.png'); }
else console.log('MISS key rec');
await browser.close(); console.log('DONE');
