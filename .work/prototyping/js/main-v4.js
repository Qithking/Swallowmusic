/* SwallowMusic 原型 · 装配与事件绑定（入口 v4 高保真）
   布局骨架 = wireframe-v4：主窗上下双面板 ＋ 设置独立小窗 ＋ mini 三端。
   逻辑模块（store/player/color/field/spec/led/marquee/lyric/menu/keys/dnd/sleep/toast/system）
   沿用 rev.1 资产；渲染层为 js/ui-v4.js。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const store = SW.store;
  const $ = (id) => document.getElementById(id);
  const P = () => SW.player;

  function on(id, ev, fn, opt) {
    const el = $(id);
    if (!el) { console.warn('[bind] missing #' + id); return; }
    el.addEventListener(ev, fn, opt);
  }

  document.addEventListener('DOMContentLoaded', () => {
    const s = store.get();

    /* ---------- 外壳初始化 ---------- */
    document.documentElement.dataset.os = s.ui.os;
    $('tbTraffic').style.display = s.ui.os === 'macos' ? 'flex' : 'none';
    $('tbActions').style.display = s.ui.os === 'macos' ? 'none' : 'flex';
    SW.led.setMode(s.settings.ledMode || 'elapsed');

    /* ---------- 区域显隐（列表 F2 / 歌词 L）＋ tab（我的收藏 | 音乐库 | 播放队列，草稿 #10） ---------- */
    function U() { return SW.ui; }
    on('btnLyricPanel', 'click', () => SW.ui.toggleLyricPanel());
    on('btnLyricBar', 'click', (e) => { e.stopPropagation(); SW.ui.toggleLyricPanel(); });
    on('btnLyricClose', 'click', () => SW.ui.toggleLyricPanel(false));
    on('tabFav', 'click', () => SW.ui.setLibView('fav'));
    on('tabQueue', 'click', () => SW.ui.setLibView('queue'));
    on('tabLibrary', 'click', () => SW.ui.setLibView('library'));
    /* 心形收藏钮（草稿右上，演示数据 03 表二 #11） */
    on('btnFav', 'click', () => {
      const t = SW.player.current();
      if (!t) { SW.toast('未在播放：先选一首再收藏', 'warn'); return; }
      SW.ui.toggleFav(t.id);
    });
    on('btnTbAdd', 'click', () => SW.ui.tbAdd());
    on('btnTbRemove', 'click', () => SW.ui.tbRemove());
    on('btnTbUp', 'click', () => SW.ui.tbMove(-1));
    on('btnTbDown', 'click', () => SW.ui.tbMove(1));
    on('btnClearQueue', 'click', () => SW.ui.eject());
    on('btnPanelClose', 'click', () => SW.ui.togglePanel());
    on('btnPanelToggle', 'click', () => SW.ui.togglePanel());
    /* 磁吸（03 表二 #10）：三区标题栏磁吸钮 ＋ 演示控制台组合预设 */
    ['btnDockNow', 'btnDockList', 'btnDockLyric'].forEach((id) => on(id, 'click', (e) => {
      e.stopPropagation();
      const b = $(id);
      SW.dock.toggle(b.dataset.region || (id === 'btnDockList' ? 'list' : id === 'btnDockLyric' ? 'lyric' : 'now'));
    }));
    $('segDock').querySelectorAll('button').forEach((b) => {
      b.addEventListener('click', () => { SW.dock.preset(b.dataset.dock); });
    });
    on('btnGoLibrary', 'click', () => {
      if (store.get().settings.noFolder) { SW.library.restoreFolder(); SW.toast('已重新添加文件夹（模拟）：' + SW.MUSIC_FOLDER, 'info'); return; }
      store.set({ ui: { libView: 'library' } });
      SW.ui.renderList();
      SW.ui.renderTransport();
    });

    /* ---------- 窗口按钮（R02 ④ / R11 三种关闭行为 / R12 ④） ---------- */
    on('tlClose', 'click', () => SW.system.onCloseRequest());
    on('tlMin', 'click', () => { SW.system.setVisible(false); SW.toast('已最小化到托盘，播放继续（R11 ①）· 频谱/时钟已停帧', 'info'); });
    on('tlZoom', 'click', () => toggleZoom());
    on('btnWinClose', 'click', () => SW.system.onCloseRequest());
    on('btnWinMin', 'click', () => { SW.system.setVisible(false); SW.toast('已最小化到托盘，播放继续（R11 ①）', 'info'); });
    on('btnWinZoom', 'click', () => toggleZoom());
    on('btnShowMain', 'click', () => SW.system.showMain());
    on('btnShowMini', 'click', () => SW.system.openMini());
    on('btnRestart', 'click', () => {
      store.set({ ui: { miniOpen: false, trayOpen: false, windowVisible: true, focused: true } });
      store.set({ quit: false });
      $('quitNote').classList.remove('on');
      SW.dock ? SW.dock.setWindowsVisible(true) : ($('win').hidden = false);
      SW.field.reset();
      SW.player.boot();
      SW.ui.renderAll();
      SW.ui.startPaintLoop();
      SW.toast('已重新启动：恢复队列 / 播放位置 / 主题 / 窗口尺寸（R14 ①），并显示「继续上次播放」提示（R19）', 'info');
    });
    function toggleZoom() {
      const ws = store.get().windowSize || { w: 400, h: 620 };
      const zoomed = ws.w > 460;
      store.set({ windowSize: zoomed ? { w: 400, h: 620 } : { w: 560, h: 720 } });
      SW.ui.renderChrome();
      SW.ui.placeSettings();
      SW.toast(zoomed ? '窗口已还原 400×620' : '窗口已放大 560×720（可拖右下角自由缩放）', 'info', 2400);
    }

    /* 标题栏拖窗：v6 区域/组合外框的拖动 + 拖近吸附由 js/dock.js 统一接管（bindDrag）；
       设置小窗（第 4 区域，不参与磁吸）仍用本地拖窗逻辑 */
    SW.dock.bindDrag();
    makeDraggableWindow($('setTitlebar'), $('settingsWin'));
    function makeDraggableWindow(bar, box) {
      if (!bar || !box) return;
      bar.addEventListener('pointerdown', (e) => {
        if (e.target.closest('button, input, .tb-traffic, .tb-actions')) return;
        if (e.button !== 0) return;
        const br = box.getBoundingClientRect(), sr = $('stage').getBoundingClientRect();
        const dx = e.clientX - br.left, dy = e.clientY - br.top;
        box.dataset.pos = '1';
        const move = (ev) => {
          box.style.left = Math.max(4, ev.clientX - dx - sr.left) + 'px';
          box.style.top = Math.max(4, ev.clientY - dy - sr.top) + 'px';
          box.style.transform = 'none';
        };
        const up = () => {
          document.removeEventListener('pointermove', move);
          document.removeEventListener('pointerup', up);
        };
        document.addEventListener('pointermove', move);
        document.addEventListener('pointerup', up);
      });
      /* 双击标题＝收起/恢复列表面板 */
      bar.addEventListener('dblclick', (e) => {
        if (e.target.closest('button')) return;
        if (box === $('titlebar') || e.currentTarget === $('titlebar')) SW.ui.togglePanel();
      });
    }
    /* 右下角缩放手柄：由 js/dock.js 统一绑定（组合外框 → windowSize，独立小窗 → frameSize，均持久化 R14） */
    on('titlebar', 'dblclick', (e) => {
      if (e.target.closest('button')) return;
      SW.ui.togglePanel();                                    /* 双击统一标题栏＝收起/恢复列表区域 */
    });

    on('win', 'mouseenter', () => store.set({ ui: { focused: true } }));
    window.addEventListener('blur', () => store.set({ ui: { focused: false } }));
    window.addEventListener('focus', () => store.set({ ui: { focused: true } }));

    /* ---------- 上面板屏件 ---------- */
    on('mqBox', 'mouseenter', () => SW.marquee.hover(true));             /* hover＝暂停便于阅读 */
    on('mqBox', 'mouseleave', () => SW.marquee.hover(false));
    on('specBox', 'click', () => SW.ui.toggleSpectrum());

    /* 播控（R03） */
    on('btnPlay', 'click', () => P().toggle());
    on('btnPrev', 'click', () => P().prev());
    on('btnNext', 'click', () => P().next());
    const bstop = $('btnStop'); if (bstop) bstop.addEventListener('click', () => P().stop()); /* v6.2 严格图：无停止钮时跳过 */
    let lpNext = 0;
    on('btnNext', 'pointerdown', () => { lpNext = setTimeout(() => SW.menu.mode($('btnNext')), 520); });
    ['pointerup', 'pointerleave', 'pointercancel'].forEach((ev) => on('btnNext', ev, () => clearTimeout(lpNext)));

    /* 播放模式（R04）：主钮四模式循环，SH / ⟳ 直达 */
    on('btnMode', 'click', () => {
      const i = SW.MODES.findIndex((m) => m.id === store.get().play.mode);
      P().setMode(SW.MODES[(i + 1) % SW.MODES.length].id);
      SW.ui.swapModeAnim();
    });
    /* 宽窗附加钮（>460 时才存在）：SH 直达 / ⟳ 循环对 */
    const sh = $('btnShuffle'), rp = $('btnRepeat');
    if (sh) sh.addEventListener('click', () => { const cur = store.get().play.mode; P().setMode(cur === 'shuffle' ? 'order' : 'shuffle'); SW.ui.swapModeAnim(); });
    if (rp) rp.addEventListener('click', () => { const cur = store.get().play.mode; P().setMode(cur === 'repeat' ? 'one' : cur === 'one' ? 'order' : 'repeat'); SW.ui.swapModeAnim(); });

    /* 音量（轨道拖拽/滚轮在 ui.bindMainTracks；点图标＝静音） */
    on('btnVolIcon', 'click', () => P().toggleMute());
    const vnum = $('volNum'); if (vnum) vnum.addEventListener('click', () => P().toggleMute());
    on('btnMenuMain', 'click', (e) => { e.stopPropagation(); SW.menu.main($('btnMenuMain')); });

    /* ---------- 下面板：表头排序 / 快速搜索 ---------- */
    document.querySelectorAll('#listHead .th').forEach((b) => b.addEventListener('click', () => SW.ui.setSort(b.dataset.sort)));
    on('quickInput', 'input', (e) => { store.set({ ui: { search: e.target.value } }); SW.ui.renderRows(); SW.ui.renderFoot(); });
    on('quickInput', 'keydown', (e) => {
      if (e.key === 'Escape') { store.set({ ui: { search: '' } }); e.target.value = ''; e.target.blur(); SW.ui.renderRows(); SW.ui.renderFoot(); }
      if (e.key === 'Enter') {                                   /* ⏎ 播第一条命中 */
        const r = $('listBody').querySelector('.row');
        if (r) { store.get().ui.libView === 'queue' ? P().playTrack(r.dataset.id) : P().playFromLibrary(r.dataset.id); }
      }
    });
    on('quickClear', 'click', () => { store.set({ ui: { search: '' } }); SW.ui.renderRows(); SW.ui.renderFoot(); $('quickInput').focus(); });
    on('quickBox', 'click', (e) => { if (e.target === $('quickBox') || e.target.closest('.s-ico')) $('quickInput').focus(); });

    /* 列表键盘（↑↓ 选中 / ⏎ 播放 / Del 移出） */
    on('listBody', 'keydown', (e) => {
      const view = store.get().ui.libView;
      const body = $('listBody');
      const rows = Array.from(body.querySelectorAll('.row'));
      let i = rows.indexOf(body.querySelector('.row.sel') || body.querySelector('.row.current'));
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        i = Math.max(0, Math.min(rows.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)));
        const el = rows[i];
        if (el) {
          rows.forEach((x) => x.classList.remove('sel'));
          el.classList.add('sel');
          el.scrollIntoView({ block: 'nearest' });
          store.set({ ui: { selId: el.dataset.id } });
        }
        return;
      }
      if (e.key === 'Enter') { if (i >= 0 && rows[i]) (view === 'queue' ? P().playTrack(rows[i].dataset.id) : P().playFromLibrary(rows[i].dataset.id)); return; }
      if (e.key === 'Delete' || e.key === 'Backspace') {
        if (view !== 'queue' || i < 0) { SW.toast('仅队列可移出（Del）', 'info'); return; }
        const id = rows[i].dataset.id;
        P().removeAt(store.get().queue.indexOf(id));
        SW.toast('已移出队列' + (id === store.get().play.trackId ? '，自动播放下一首（R05 ④）' : ''), 'info');
      }
    });

    /* ---------- 设置独立小窗 ---------- */
    on('btnSettings', 'click', () => SW.ui.openSettings());
    on('btnSetClose', 'click', () => SW.ui.closeSettings());
    on('btnSetClose2', 'click', () => SW.ui.closeSettings());
    on('btnSetMin', 'click', () => { SW.ui.closeSettings(); SW.toast('设置小窗已最小化（原型=直接关闭；真实实现为任务栏/Dock）', 'info'); });
    on('btnSetNop', 'click', () => SW.toast('设置小窗固定 560×430 左右（R13 / v4 线框 ②）', 'info'));
    on('btnSetSave', 'click', async () => {
      store.persist();                                           /* 模拟写 SQLite（R13 ① / R14） */
      SW.ui.settingsDirty = false;
      if (SW.keys.isRecording) SW.keys.stopRecord();
      SW.ui.closeSettings();
      SW.toast('设置已保存并关闭（localStorage 模拟 SQLite · R14）', 'info');
    });
    on('btnSetReset', 'click', async () => {
      if (!await SW.confirm({ title: '重置全部设置？', body: '主题、音频、播放、快捷键恢复默认值（R13 ③）。', ok: '重置', danger: true })) return;
      store.resetSettings(); SW.system.applyTheme(); syncConsoleTheme(); SW.ui.renderAll(); SW.ui.openSettings(store.get().ui.setGroup); SW.toast('已重置全部设置', 'info');
    });
    on('setBody', 'keydown', (e) => { if (e.key === 'Enter' && e.target.id === 'sleepCustom') document.querySelector('[data-act="sleep-custom"]').click(); });

    /* ---------- 系统级：菜单栏 / 托盘 ---------- */
    $('sysbar').addEventListener('click', (e) => {
      if (!e.target.closest('#btnMenuBar')) return;
      e.stopPropagation();
      store.get().ui.miniOpen ? SW.system.closeMini() : SW.system.openMini();
    });
    $('sysbar').addEventListener('contextmenu', (e) => {
      if (!e.target.closest('#btnMenuBar')) return;
      e.preventDefault(); e.stopPropagation();
      SW.menu.tray(e.target.closest('#btnMenuBar'), { align: 'below-right' });
    });
    on('btnTrayLeft', 'click', (e) => { e.stopPropagation(); SW.system.trayClick($('btnTrayLeft')); });
    on('btnTrayLeft', 'contextmenu', (e) => { e.preventDefault(); e.stopPropagation(); SW.menu.tray($('btnTrayLeft'), { align: 'above-right' }); });
    on('btnTrayRight', 'click', (e) => { e.preventDefault(); e.stopPropagation(); SW.menu.tray($('btnTrayRight'), { align: 'above-right' }); });
    on('tbApp', 'click', () => { store.get().ui.windowVisible ? SW.system.setVisible(false) : SW.system.showMain(); });

    document.addEventListener('click', (e) => {
      const mini = $('mini');
      if (mini && mini.classList.contains('on') && !mini.contains(e.target) &&
          !e.target.closest('#btnMenuBar,#btnTrayLeft,#btnTrayRight,#btnMini,#tlClose,#btnWinClose,#tlMin,#btnWinMin,#btnLyricBar,#btnPanelToggle,#btnMenuMain')) {
        /* macOS：失焦即关（§3.4）；同一轮点击内刚弹出的面板不立即关闭（R11 tray） */
        if (store.get().ui.os === 'macos' && Date.now() - (SW.system.miniOpenedAt || 0) > 240) SW.system.closeMini();
      }
      const sw = $('settingsWin');
      if (sw && !sw.hidden && !sw.contains(e.target) && !e.target.closest('#btnSettings,#btnMenuMain,#ctxMenu')) {
        /* 点外部不自动关（独立窗语义），只保证菜单互斥关闭 */
      }
    });
    store.sub(() => { if (store.get().ui.miniOpen) SW.ui.placeMini(); });

    /* ---------- 演示控制台 ---------- */
    $('segOs').querySelectorAll('button').forEach((b) => {
      b.addEventListener('click', () => {
        $('segOs').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)));
        SW.system.setOs(b.dataset.os);
        SW.ui.openSettings && store.get().ui.page === 'settings' && SW.ui.renderSettings();
        SW.toast('切换外壳：' + b.textContent + '（三端仅壳差异：mac 红黄绿 / Win·Linux 窗控 / 菜单栏·托盘·状态栏）', 'info');
      });
    });
    $('segTheme').querySelectorAll('button').forEach((b) => {
      b.addEventListener('click', () => {
        $('segTheme').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)));
        store.set({ settings: { theme: b.dataset.theme } });
        SW.system.applyTheme();
        SW.ui.renderAll();
        SW.toast('主题：' + ({ system: '跟随系统', light: '浅色', dark: '深色' })[b.dataset.theme] + '（R13 ① / R14 持久化）', 'info', 2800);
      });
    });
    on('btnSettingsDemo', 'click', () => { SW.ui.settingsOpen() ? SW.ui.closeSettings() : SW.ui.openSettings(); });
    on('btnPanelDemo', 'click', () => SW.ui.togglePanel());
    on('btnLyricToggle', 'click', () => SW.ui.toggleLyricPanel());
    on('btnMini', 'click', () => { store.get().ui.miniOpen ? SW.system.closeMini() : SW.system.openMini(); });
    on('btnTrayMenu', 'click', () => {
      const os = store.get().ui.os;
      const a = os === 'windows' ? $('btnTrayLeft') : SW.system.menuBarEl();
      SW.menu.tray(a, { align: os === 'windows' ? 'above-right' : 'below-right' });
    });
    on('btnKeys', 'click', () => $('keysPanel').classList.toggle('on'));
    on('btnDrag', 'click', () => SW.dnd.simulate(false));
    on('btnBadDrag', 'click', () => SW.dnd.simulate(true));
    on('btnScan', 'click', () => SW.library.startScan());
    on('btnInstance', 'click', () => SW.system.simulateSecondLaunch());
    on('btnOpenWith', 'click', () => SW.system.simulateOpenWith());
    on('btnResume', 'click', () => SW.system.simulateResume());
    on('btnSleep', 'click', () => SW.system.simulateSleepFire());
    on('btnDevice', 'click', () => SW.system.simulateDeviceUnplug());
    on('btnEmpty', 'click', () => { P().clear(); SW.toast('队列已清空，播放停止 → 空态（R03 ④ / R05 ③）', 'info'); });
    on('btnRestore', 'click', () => {
      store.set({ queue: store.defaults.queue.slice(), settings: { noFolder: false } });
      P().playTrack('t01');
      SW.ui.renderAll();
      SW.toast('已恢复演示队列（' + store.get().queue.length + ' 首）', 'info');
    });
    on('btnField', 'click', () => {
      $('dock').classList.add('on');
      const p = $('fieldPanel');
      p.classList.toggle('on');
      SW.ui.renderFieldInfo();
      if (p.classList.contains('on')) SW.toast('取色自检：MMCQ 中间值 → v4 落点（accent 强调位 / 频谱色阶 ±18° / 封面内发光，不铺底）', 'info');
    });
    on('btnReset', 'click', async () => {
      if (!await SW.confirm({ title: '重置演示数据？', body: '清空 localStorage 中的队列 / 设置 / 色板缓存并重新载入页面。', ok: '重置并重载', danger: true })) return;
      store.clearPersist();
      try { localStorage.removeItem('swallowmusic.fieldcache.v1'); localStorage.removeItem('sw.trayTip'); } catch (err) {}
      location.reload();
    });
    function syncConsoleTheme() {
      $('segTheme').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.theme === store.get().settings.theme)));
    }

    /* Esc：关设置小窗 / 清空快速搜索 / 关弹窗 */
    document.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape') return;
      if ($('modalMask').classList.contains('on')) return;
      if (SW.ui.settingsOpen()) { SW.ui.closeSettings(); return; }
    });

    /* 拖放（整窗遮罩） */
    SW.dnd.bind();
    window.addEventListener('resize', () => { SW.ui.placeMini(); SW.ui.placeSettings(); });

    /* ---------- 首屏渲染 + 启动（R19 续播 / R14 恢复） ---------- */
    SW.system.setOs(store.get().ui.os);
    SW.ui.bindMainTracks();
    SW.ui.startPaintLoop();
    SW.player.boot();
    SW.ui.renderAll();
    SW.ui.bindMainTracks();
    /* 首屏取色：accent 只落强调位（当前行/进度/歌词/时钟/频谱色阶） */
    SW.player.recolor({ instant: !store.get().settings.motion });
    SW.spec.setTrack(SW.player.current());
    SW.led.paint();
    syncConsoleTheme();
    $('segOs').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.os === store.get().ui.os)));
    $('dock').classList.add('on');
    $('keysPanel').classList.add('on');
    SW.dock.syncConsole();                                   /* 组合预设钮反映持久化布局（R14） */

    /* palette → 格式徽标取色（§2.2 步 4） */
    setTimeout(() => SW.field.buildPalettes(Array.from(new Set(SW.LIB.map((t) => t.art).filter(Boolean)))), 400);
    store.sub(() => { if (!store.get().paletteWatch) { store.set({ paletteWatch: true }); setTimeout(() => SW.field.buildPalettes(Array.from(new Set(SW.LIB.map((t) => t.art).filter(Boolean)))), 200); } });

    if (store.get().settings.resumeOnStart && store.get().play.trackId) setTimeout(() => P().play(), 260);
    console.log('[SwallowMusic prototype v4 hi-fi] ready · covers=' + Object.keys(window.SW_ART || {}).length + ' · lib=' + SW.LIB.length);
  });
})();
