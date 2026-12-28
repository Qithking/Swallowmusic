/* SwallowMusic 原型 · 系统级行为（R11 关闭行为 / R12 托盘 / R15 系统播控 / R17 单实例 / R18 打开方式 / R07 设备） */
(function () {
  const SW = (window.SW = window.SW || {});
  const Y = (SW.system = {});
  const store = SW.store;

  /* ---------------- 平台外壳 ---------------- */
  /* 系统顶栏按平台重建（macOS 菜单栏 / Linux GNOME 顶栏）；事件在 main.js 中委托到 #sysbar */
  const SYSBAR_MAC =
    '<span class="sb-app" id="sbApple"></span>' +
    '<span class="sb-item">SwallowMusic</span>' +
    '<span class="sb-item">文件</span><span class="sb-item">控制</span><span class="sb-item">窗口</span>' +
    '<span class="sb-spacer"></span>' +
    '<span class="sb-tray">' +
      '<span class="sb-item" id="sbNowPlaying"></span>' +
      '<span class="sb-item">⌥</span><span class="sb-item">🔋 100%</span>' +
      '<button type="button" class="sb-icon" id="btnMenuBar" aria-haspopup="menu" aria-expanded="false" title="SwallowMusic 菜单栏图标"></button>' +
      '<span class="sb-item">12:45</span>' +
    '</span>';
  const SYSBAR_LINUX =
    '<div class="sb-left"><span class="sb-item">活动</span><span class="sb-app" id="sbApple"></span><span class="sb-item" style="opacity:1;font-weight:500">SwallowMusic</span></div>' +
    '<span class="sb-center">12月27日 12:45</span>' +
    '<div class="sb-right">' +
      '<span class="sb-item" id="sbNowPlaying"></span>' +
      '<span class="sb-item">🔋 100%</span>' +
      '<button type="button" class="sb-icon" id="btnMenuBar" aria-haspopup="menu" aria-expanded="false" title="SwallowMusic 状态栏图标"></button>' +
    '</div>';
  function renderSysbar(os) {
    const bar = document.getElementById('sysbar');
    if (!bar) return;
    const linux = os === 'linux';
    bar.hidden = os === 'windows';
    bar.className = 'sysbar' + (linux ? ' gnome' : '');
    bar.innerHTML = linux ? SYSBAR_LINUX : SYSBAR_MAC;
  }
  Y.menuBarEl = function () { return document.querySelector('#sysbar #btnMenuBar'); };

  Y.setOs = function (os) {
    store.set({ ui: Object.assign({}, store.get().ui, { os: os, miniOpen: false, trayOpen: false }) });
    document.documentElement.dataset.os = os;
    const stage = document.getElementById('stage');
    stage.dataset.os = os;
    const win = document.getElementById('win');
    document.querySelectorAll('.frame').forEach((f) => { f.dataset.os = os; });
    if (win) win.dataset.os = os;
    renderSysbar(os);
    document.getElementById('taskbar').hidden = os !== 'windows';
    /* 窗口壳差异（DESIGN §3.1 表）：mac 12px 连续圆角 + 透明标题栏；Win 8px + 46×32 按钮；Linux GTK symbolic 40px 圆底 */
    document.getElementById('tbTraffic').style.display = os === 'macos' ? 'flex' : 'none';
    document.getElementById('btnWinMin').style.display = os === 'macos' ? 'none' : 'inline-flex';
    document.getElementById('btnWinZoom').style.display = os === 'macos' ? 'none' : 'inline-flex';
    document.getElementById('btnWinClose').style.display = os === 'macos' ? 'none' : 'inline-flex';
    SW.menu.close();
    Y.sync();
    SW.ui.renderAll();
  };

  /* ---------------- 窗口显示 / 隐藏（R11；v6＝磁吸层内全部 frame） ---------------- */
  Y.setVisible = function (v) {
    store.set({ ui: { windowVisible: v } });
    if (SW.dock) SW.dock.setWindowsVisible(v); else document.getElementById('win').hidden = !v;
    document.getElementById('stageNote').classList.toggle('on', !v);
    document.getElementById('quitNote').classList.remove('on');
    /* R11 ②：隐藏主窗后停止主界面渲染（此处停 250ms tick 的界面刷新，播放内核继续） */
    if (!v) { SW.ui.stopPaintLoop(); SW.spec.stop(); SW.led.stop(); SW.marquee.stop(); SW.toast('主窗口已隐藏，播放继续（频谱/LED 已停帧，渲染资源已释放 R11 ②）', 'info'); }
    else SW.ui.startPaintLoop();
    SW.ui.renderChrome();
  };

  Y.onCloseRequest = function () {
    const b = store.get().settings.closeBehavior;
    if (b === 'hide') { Y.setVisible(false); Y.notifyClose('隐藏窗口继续播放'); }
    else if (b === 'tray') { Y.setVisible(false); Y.openMini(); Y.notifyClose('最小化到托盘'); }
    else Y.quit(true);
  };
  Y.notifyClose = function (what) {
    SW.toast('关闭按钮 → ' + what + '（可在 设置·播放 修改）', 'info');
  };

  Y.showMain = function () {
    document.getElementById('quitNote').classList.remove('on');
    store.set({ quit: false });
    const wasHidden = !store.get().ui.windowVisible;
    Y.setVisible(true);
    if (wasHidden) {
      SW.field.reset();
      SW.player.recolor();
    }
    Y.closeMini();
    SW.store.set({ ui: { focused: true } });
    Y.sync();
    SW.ui.renderAll();
  };

  Y.quit = async function (fromButton) {
    const s = store.get();
    if (!fromButton) {
      const ok = await SW.confirm({
        title: '退出 SwallowMusic',
        body: '退出 SwallowMusic（正在播放的曲目会停止）',
        ok: '退出', danger: true
      });
      if (!ok) return;
    } else {
      SW.player.pause();
    }
    store.persist();
    Y.closeMini();
    SW.ui.stopPaintLoop();
    SW.spec.stop(); SW.led.stop(); SW.marquee.stop();
    store.set({ quit: true });
    SW.menu.close();
    if (SW.dock) SW.dock.setWindowsVisible(false); else document.getElementById('win').hidden = true;
    document.getElementById('stageNote').classList.remove('on');
    document.getElementById('quitNote').classList.add('on');
    document.getElementById('quitIcon').innerHTML = SW.icon('power', { size: 30 });
    SW.toast('进程已结束（原型演示；真实实现见 R12 ④）', 'danger');
    store.set({ ui: { miniOpen: false, trayOpen: false, windowVisible: false, focused: true } });
  };

  /* ---------------- mini 面板 / 托盘 ---------------- */
  Y.openMini = function () {
    const os = store.get().ui.os;
    Y.miniOpenedAt = Date.now();      /* 同一次点击不应立刻触发「失焦即关」（R11 tray 行为） */
    store.set({ ui: { miniOpen: true } });
    SW.ui.renderMini();
    SW.ui.placeMini();
    /* Windows：首次隐藏到托盘时提示常显（06 建议4 / DESIGN §3.5） */
    if (os === 'windows' && !localStorage.getItem('sw.trayTip')) {
      try { localStorage.setItem('sw.trayTip', '1'); } catch (e) {}
      setTimeout(() => SW.toast('若看不到图标，请在系统设置中设为常显', 'warn', 6000), 400);
    }
    /* GNOME 无 StatusNotifier → 主窗顶部 56px 悬浮 mini 条（澄清 4） */
    SW.ui.renderMinibar();
  };
  Y.closeMini = function () {
    store.set({ ui: { miniOpen: false } });
    const el = document.getElementById('mini');
    if (el) el.classList.remove('on');
  };
  Y.trayClick = function (anchor, opts) {
    /* 左键＝mini 面板；右键＝菜单 */
    if (opts && opts.button === 2) { SW.menu.tray(anchor, opts); return; }
    if (store.get().ui.miniOpen) Y.closeMini();
    else Y.openMini();
  };

  /* ---------------- R17 单实例 ---------------- */
  Y.simulateSecondLaunch = function () {
    SW.toast('检测到已在运行，唤起主界面（单实例，不产生第二个进程）', 'info');   /* R17 */
    Y.showMain();
    SW.store.set({ ui: { page: 'player' } });
    SW.ui.renderAll();
  };

  /* ---------------- R18 从文件管理器「打开方式」 ---------------- */
  Y.simulateOpenWith = function () {
    const pick = ['t04', 't06'];
    SW.player.addIds(pick);
    SW.player.playTrack(pick[0]);
    SW.store.set({ ui: { page: 'library', libView: 'queue' } });
    SW.ui.renderAll();
    SW.toast('来自「打开方式」：已入队并播放（当前项高亮）', 'info');   /* R18 */
  };

  /* ---------------- R19 续播演示（模拟重启后从上次位置继续） ---------------- */
  Y.simulateResume = function () {
    const s = store.get();
    const id = s.persist.trackId || (s.queue[0] || null);
    if (!id || !SW.track(id)) { SW.toast('没有可续播的曲目（队列为空）', 'warn'); return; }
    const pos = Math.max(3, Math.min(s.persist.pos || 30, (SW.track(id).dur || 60) - 5));
    SW.player.setTrack(id, { pos: pos, playing: true, resumeNote: '从上次的位置继续（' + SW.fmtDur(pos) + '）' });
    SW.ui.renderAll();
    SW.toast('R19：启动自动续播 → ' + (SW.track(id).title || SW.track(id).file) + ' @ ' + SW.fmtDur(pos), 'info', 4200);
  };

  /* ---------------- R20 睡眠定时到点演示 ---------------- */
  Y.simulateSleepFire = function () {
    SW.sleep.set(15);
    setTimeout(() => SW.sleep.fire(), 600);
    SW.toast('R20：已设 15 分钟定时并演示到点触发（到点行为见 设置·播放）', 'info', 4200);
  };

  /* ---------------- R07 设备拔出 ---------------- */
  Y.simulateDeviceUnplug = function () {
    const s = store.get();
    if (s.settings.device === 'sys') { SW.toast('当前已是系统默认设备', 'warn'); return; }
    store.set({ settings: { device: 'sys' } });
    SW.toast('当前输出设备已断开，已切回系统默认设备', 'warn');           /* §5 微文案 */
    SW.ui.renderSettings();
    SW.ui.renderAudioStatus();
    /* R07 ③：切换后从原进度续播 */
    SW.ui.toastResume();
  };

  /* 设备切换：当前曲目从原进度续播（R07 ③） */
  Y.changeDevice = function (id) {
    store.set({ settings: { device: id } });
    const dev = SW.DEVICES.find((d) => d.id === id) || SW.DEVICES[0];
    SW.toast('输出设备已切换：' + dev.name.split('（')[0] + '（R07 ① 需重开输出）', 'info', 3600);
    SW.ui.renderSettings();
    SW.ui.renderAudioStatus();
    SW.ui.toastResume();
  };

  /* ---------------- R15 系统播控信息同步（同一状态源） ---------------- */
  Y.sync = function () {
    const s = store.get();
    const t = SW.player.current();
    const np = document.getElementById('sbNowPlaying');
    if (np) np.innerHTML = t
      ? SW.icon(s.play.playing ? 'audio-lines' : 'pause', { size: 13 }) + '<span style="max-width:180px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">' + (t.title || t.file) + '</span>'
      : '<span style="opacity:.5">未在播放</span>';
    const app = document.getElementById('sbApple');
    if (app) app.innerHTML = SW.icon('disc', { size: 14 });
    const tb = document.getElementById('btnMenuBar');
    if (tb) tb.innerHTML = SW.icon('audio-waveform', { size: 15 });
    const tl = document.getElementById('btnTrayLeft');
    if (tl) tl.innerHTML = SW.icon('audio-waveform', { size: 16 });
    const tr = document.getElementById('btnTrayRight');
    if (tr) tr.innerHTML = SW.icon('chevron-up', { size: 14 });
    const ta = document.getElementById('tbApp');
    if (ta) ta.innerHTML = SW.icon('disc', { size: 17 });
    const st = document.getElementById('tbStart');
    if (st) st.innerHTML = SW.icon('monitor', { size: 16 });
    const ss = document.getElementById('tbSearch');
    if (ss) ss.innerHTML = SW.icon('search', { size: 15 });
  };

  /* ---------------- 媒体键（R15 演示） ---------------- */
  Y.mediaKey = function (k) {
    const map = { play: () => SW.player.toggle(), prev: () => SW.player.prev(), next: () => SW.player.next() };
    if (!map[k]) return;
    map[k]();
    SW.toast('系统媒体键：' + (k === 'play' ? '播放/暂停' : k === 'prev' ? '上一曲' : '下一曲') + '（R15 单条接管路径，无双重响应）', 'info', 2600);
  };

  /* ---------------- 主题 ---------------- */
  Y.applyTheme = function () {
    const s = store.get();
    const theme = s.resolvedTheme;
    document.documentElement.dataset.theme = theme;
    document.documentElement.dataset.motion = s.settings.motion ? 'on' : 'off';
    SW.player.recolor();
  };
})();
