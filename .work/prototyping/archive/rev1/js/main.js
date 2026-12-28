/* SwallowMusic 原型 · 装配与事件绑定（入口，rev.3 橙噪 AIMP-Field）
   状态机 / 取色 / 数据 / mini 面板 / 设置逻辑沿用，此处按 rev.3 双面板骨架接线：
   主面板 396×228（titlebar / 状态行 / LCD / 封面+频谱 / LED / 圆钮排 / VOLUME / 进度）
   ＋ 列表面板 396×322（标题行 / tab / 汇总+排序 / 双行条目 / 底部条 7 橙钮+快速搜索）。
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

    /* ---------- 页面（列表面板 ⇄ 设置视图，方案 A） ---------- */
    $('segPage').querySelectorAll('button').forEach((b) => b.addEventListener('click', () => SW.ui.goto(b.dataset.page)));
    on('btnMenuMain', 'click', (e) => { e.stopPropagation(); SW.menu.main($('btnMenuMain')); });
    on('btnMenu2', 'click', (e) => { e.stopPropagation(); SW.menu.main($('btnMenu2')); });
    on('btnMenuList', 'click', (e) => { e.stopPropagation(); SW.menu.main($('btnMenuList')); });
    on('lhTitle', 'click', () => SW.ui.swapListLyric());
    on('btnViewSwap', 'click', () => SW.ui.swapListLyric());
    on('btnPanelClose', 'click', () => SW.ui.togglePanel());
    on('btnExpand', 'click', () => {
      if (store.get().ui.panelOpen === false) { store.set({ ui: { panelOpen: true } }); SW.ui.renderChrome(); SW.toast('列表面板已恢复（»）', 'info'); }
      else SW.ui.togglePanel();
    });
    on('btnTop', 'click', () => SW.ui.togglePanel());
    on('btnGoLibrary', 'click', () => {
      if (store.get().settings.noFolder) { SW.library.restoreFolder(); SW.toast('已重新添加文件夹（模拟）：' + SW.MUSIC_FOLDER, 'info'); return; }
      store.set({ ui: { libView: 'library' } }); SW.ui.renderList();
    });

    /* ---------- 窗口按钮（R02 ④ / R11 三种关闭行为 / R12 ④） ---------- */
    on('tlClose', 'click', () => SW.system.onCloseRequest());
    on('tlMin', 'click', () => { SW.system.setVisible(false); SW.toast('已最小化到托盘，播放继续（R11 ①）· 频谱/LED 已停帧', 'info'); });
    on('tlZoom', 'click', () => cycleScale());
    on('btnWinClose', 'click', () => SW.system.onCloseRequest());
    on('btnWinMin', 'click', () => { SW.system.setVisible(false); SW.toast('已最小化到托盘，播放继续（R11 ①）', 'info'); });
    on('btnWinZoom', 'click', () => cycleScale());
    on('btnPower', 'click', () => SW.system.onCloseRequest());     /* ⏻＝隐藏到托盘（R11） */
    on('btnShowMain', 'click', () => SW.system.showMain());
    on('btnShowMini', 'click', () => SW.system.openMini());
    on('btnRestart', 'click', () => {
      store.set({ ui: { miniOpen: false, trayOpen: false, windowVisible: true, focused: true } });
      store.set({ quit: false });
      $('quitNote').classList.remove('on');
      $('win').hidden = false;
      SW.field.reset();
      SW.player.boot();
      SW.ui.renderAll();
      SW.ui.startPaintLoop();
      SW.toast('已重新启动：恢复队列 / 播放位置 / 皮肤主题 / 尺寸（R14 ①），并显示「继续上次播放」提示（R19）', 'info');
    });
    /* 双击标题条＝隐藏窗口（§3.1，与关闭按钮行为无关） */
    on('titlebar', 'dblclick', (e) => {
      if (e.target.closest('button, input, .tb-actions, .tb-traffic, .tb-sq')) return;
      SW.system.setVisible(false);
    });
    on('win', 'mouseenter', () => store.set({ ui: { focused: true } }));
    window.addEventListener('blur', () => store.set({ ui: { focused: false } }));
    window.addEventListener('focus', () => store.set({ ui: { focused: true } }));

    /* 窗口档位缩放（§3.5：396 宽，按档 1×/1.25×/1.5×） */
    function cycleScale() {
      const steps = [1, 1.25, 1.5];
      const cur = store.get().ui.scale || 1;
      const nx = steps[(steps.indexOf(cur) + 1) % steps.length];
      setScale(nx);
    }
    function setScale(v) {
      store.set({ ui: { scale: v }, windowSize: { w: Math.round(396 * v), h: Math.round((store.get().ui.panelOpen === false ? 228 : 560) * v) } });
      SW.ui.renderChrome();
      SW.toast('窗口档位 ' + v + '×（396×' + (store.get().ui.panelOpen === false ? 228 : 560) + ' 基准，宽度按档）', 'info', 2600);
    }
    $('segScale').querySelectorAll('button').forEach((b) => b.addEventListener('click', () => {
      $('segScale').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)));
      setScale(parseFloat(b.dataset.scale));
    }));

    /* ---------- 主面板屏件 ---------- */
    on('ledClock', 'click', () => SW.led.cycle());                        // 已播→剩余→总时长→轮播
    on('mqBox', 'mouseenter', () => SW.marquee.hover(true));             // hover＝暂停便于阅读
    on('mqBox', 'mouseleave', () => SW.marquee.hover(false));
    on('statusline', 'mouseenter', () => SW.marquee.hover(true));
    on('statusline', 'mouseleave', () => SW.marquee.hover(false));

    /* 圆钮排（R03） */
    on('btnPlay', 'click', () => P().toggle());
    on('btnPrev', 'click', () => P().prev());
    on('btnNext', 'click', () => P().next());
    on('btnStop', 'click', () => P().stop());
    on('btnEject', 'click', () => SW.ui.eject());
    on('btnEject2', 'click', () => SW.ui.eject());
    on('btnEq', 'click', () => SW.toast('EQ · 后续版本（一期不做，🔴 C9）', 'info', 2600));

    /* 播放模式（R04）：SH／⟳ 钮；▶▶ 长按＝模式菜单 */
    on('btnShuffle', 'click', () => {
      const cur = store.get().play.mode;
      P().setMode(cur === 'shuffle' ? 'order' : 'shuffle');
      SW.ui.swapModeAnim();
    });
    on('btnRepeat', 'click', () => {
      const cur = store.get().play.mode;
      P().setMode(cur === 'repeat' ? 'one' : cur === 'one' ? 'order' : 'repeat');
      SW.ui.swapModeAnim();
    });
    let lpNext = 0;
    on('btnNext', 'pointerdown', () => { lpNext = setTimeout(() => SW.menu.mode($('btnNext')), 520); });
    ['pointerup', 'pointerleave', 'pointercancel'].forEach((ev) => on('btnNext', ev, () => clearTimeout(lpNext)));

    /* VOLUME（拖拽/滚轮 ±5 由 ui.bindMainTracks 处理；点标签＝静音） */
    on('volLabel', 'click', () => P().toggleMute());
    on('volCap', 'click', () => P().toggleMute());

    /* ---------- 列表面板：tab / 排序 / 底部条 ---------- */
    $('lTabs').querySelectorAll('.tab').forEach((b) => {
      b.addEventListener('click', (e) => {
        if (e.target.closest('.tab-x')) {                       /* 仅队列可清（§3.2） */
          e.stopPropagation();
          if (b.dataset.tab === 'queue') SW.ui.confirmClear();
          return;
        }
        store.set({ ui: { libView: b.dataset.tab } });
        SW.ui.renderList();
      });
    });
    document.querySelectorAll('.sortk').forEach((b) => b.addEventListener('click', () => SW.ui.setSort(b.dataset.sort)));

    on('btnAdd', 'click', () => {
      const s2 = store.get();
      const sel = s2.ui.selId;
      if (s2.ui.libView === 'library' && sel) {
        const r = SW.player.addIds([sel]);
        SW.toast(r.added ? '已加入队列尾（R05 ①）' : '该曲目不可入队（失效文件）', r.added ? 'info' : 'danger');
        SW.ui.renderList();
        return;
      }
      store.set({ ui: { libView: 'library' } });
      SW.ui.renderList();
      SW.toast('已切到「音乐库」tab：双击条目＝整库设为队列并从本曲播放（R05 ②）', 'info', 3600);
    });
    on('btnRemove', 'click', () => {
      const s2 = store.get();
      const id = s2.ui.selId || s2.play.trackId;
      const i = s2.queue.indexOf(id);
      if (i < 0) { SW.toast('队列为空或未选中条目', 'warn'); return; }
      SW.player.removeAt(i);
      SW.toast('已移出队列' + (id === s2.play.trackId ? '，自动播放下一首（R05 ④）' : ''), 'info');
    });
    on('btnMore', 'click', (e) => {
      const s2 = store.get();
      const id = s2.ui.selId || s2.play.trackId;
      const i = s2.queue.indexOf(id);
      SW.menu.context('queue', id, i, $('btnMore'));
      e.stopPropagation();
    });
    on('btnUp', 'click', () => moveSel(-1));
    on('btnDown', 'click', () => moveSel(1));
    function moveSel(d) {
      const s2 = store.get();
      const id = s2.ui.selId || s2.play.trackId;
      const i = s2.queue.indexOf(id);
      if (i < 0) { SW.toast('请先单击选中一条队列条目', 'warn'); return; }
      if (i + d < 0 || i + d >= s2.queue.length) { SW.toast(d < 0 ? '已在队列首位' : '已在队列末位', 'info'); return; }
      SW.player.move(i, i + d + (d > 0 ? 1 : 0));
      SW.toast('已' + (d < 0 ? '上移' : '下移') + '（R05 ② · 排序后即按新顺序播放）', 'info', 2400);
    }
    on('btnFPrev', 'click', () => P().prev());
    on('btnFStop', 'click', () => P().stop());
    on('btnFNext', 'click', () => P().next());

    /* 快速搜索（实时过滤 + 命中高亮 + 计数） */
    on('quickInput', 'input', (e) => { store.set({ ui: { search: e.target.value } }); SW.ui.renderRows(); SW.ui.renderFoot(); });
    on('quickInput', 'keydown', (e) => { if (e.key === 'Escape') { store.set({ ui: { search: '' } }); e.target.value = ''; e.target.blur(); SW.ui.renderRows(); SW.ui.renderFoot(); } });
    on('quickClear', 'click', () => { store.set({ ui: { search: '' } }); SW.ui.renderRows(); SW.ui.renderFoot(); $('quickInput').focus(); });
    on('quickBox', 'click', (e) => { if (e.target === $('quickBox') || e.target === $('quickLabel')) $('quickInput').focus(); });

    /* ---------- 列表键盘（§4：↑↓ 移动选中、⏎ 播放、Del 移出） ---------- */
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
      if (mini && mini.classList.contains('on') && !mini.contains(e.target) && !e.target.closest('#btnMenuBar,#btnTrayLeft,#btnTrayRight,#btnMini')) {
        if (store.get().ui.os === 'macos') SW.system.closeMini();     /* macOS：失焦即关（§3.4） */
      }
    });
    store.sub(() => { if (store.get().ui.miniOpen) SW.ui.placeMini(); });

    /* ---------- 演示控制台 ---------- */
    $('segOs').querySelectorAll('button').forEach((b) => {
      b.addEventListener('click', () => {
        $('segOs').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)));
        SW.system.setOs(b.dataset.os);
        SW.toast('切换外壳：' + b.textContent + '（皮肤窗三端仅壳差异：mac 12 连续圆角+红黄绿 / Win 4px+窗控 / Linux GTK 边）', 'info');
      });
    });
    $('segTheme').querySelectorAll('button').forEach((b) => {
      b.addEventListener('click', () => {
        $('segTheme').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)));
        store.set({ settings: { theme: b.dataset.theme } });
        SW.system.applyTheme();
        SW.ui.renderAll();
        SW.toast('皮肤材质：' + ({ system: '跟随系统', light: '浅铝·橙', dark: '暗金属·橙' })[b.dataset.theme] + '（🔴 C2 双主题＝双皮肤；屏区皆暗）', 'info', 3200);
      });
    });
    on('btnPanelToggle', 'click', () => SW.ui.togglePanel());
    on('btnLyricToggle', 'click', () => SW.ui.swapListLyric());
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
      SW.ui.goto('player');
      SW.ui.renderAll();
      SW.toast('已恢复演示队列（' + store.get().queue.length + ' 首）', 'info');
    });
    on('btnField', 'click', () => {
      $('dock').classList.add('on');
      const p = $('fieldPanel');
      p.classList.toggle('on');
      SW.ui.renderFieldInfo();
      if (p.classList.contains('on')) SW.toast('取色自检：MMCQ 中间值 + rev.3 新落点（频谱 ±18° / 封面内发光 / 铺底作废）', 'info');
    });
    on('btnReset', 'click', async () => {
      if (!await SW.confirm({ title: '重置演示数据？', body: '清空 localStorage 中的队列 / 设置 / 色板缓存并重新载入页面。', ok: '重置并重载', danger: true })) return;
      store.clearPersist();
      try { localStorage.removeItem('swallowmusic.fieldcache.v1'); localStorage.removeItem('sw.trayTip'); } catch (err) {}
      location.reload();
    });

    /* Esc：设置视图返回列表面板 / 清空快速搜索 */
    document.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape') return;
      if ($('modalMask').classList.contains('on')) return;
      if (store.get().ui.page === 'settings') { SW.ui.goto('player'); return; }
    });

    /* 拖放（整窗遮罩） */
    SW.dnd.bind();
    window.addEventListener('resize', () => { SW.ui.placeMini(); });

    /* ---------- 首屏渲染 + 启动（R19 续播 / R14 恢复） ---------- */
    SW.system.setOs(store.get().ui.os);
    SW.ui.bindMainTracks();
    SW.ui.startPaintLoop();
    SW.player.boot();
    SW.ui.renderAll();
    SW.ui.bindMainTracks();
    /* 首屏取色：落点＝频谱色阶偏移 + 封面内发光（§2.5） */
    SW.player.recolor({ instant: !store.get().settings.motion });
    SW.spec.setTrack(SW.player.current());
    SW.led.paint();
    $('segTheme').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.theme === store.get().settings.theme)));
    $('segOs').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.os === store.get().ui.os)));
    $('segScale').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(parseFloat(x.dataset.scale) === (store.get().ui.scale || 1))));
    $('dock').classList.add('on');
    $('keysPanel').classList.add('on');

    /* palette[1..4] → 列表行首 ● 按专辑分组着色（§2.5） */
    setTimeout(() => SW.field.buildPalettes(Array.from(new Set(SW.LIB.map((t) => t.art).filter(Boolean)))), 400);
    store.sub(() => { if (!store.get().paletteWatch) { store.set({ paletteWatch: true }); setTimeout(() => SW.field.buildPalettes(Array.from(new Set(SW.LIB.map((t) => t.art).filter(Boolean)))), 200); } });

    if (store.get().settings.resumeOnStart && store.get().play.trackId) setTimeout(() => P().play(), 260);
    console.log('[SwallowMusic prototype rev.3 AIMP-Field] ready · covers=' + Object.keys(window.SW_ART || {}).length + ' · lib=' + SW.LIB.length);
  });
})();
