/* SwallowMusic 原型 · 菜单（DESIGN §3.3 右键菜单 / §3.6 托盘菜单，含 §3.6 睡眠定时子菜单 R20） */
(function () {
  const SW = (window.SW = window.SW || {});
  const M = (SW.menu = {});

  let active = null;      // {el, owner}
  let subEl = null;

  function mount(host, items, opts) {
    opts = opts || {};
    close();
    const el = document.getElementById(host);
    el.classList.add('menu');
    el.innerHTML = items.map(renderItem).join('');
    el.style.left = '0px'; el.style.top = '0px';
    /* v6：默认挂在磁吸层（dockLayer）坐标系 —— 区域可独立成窗，菜单跟手；
       主窗隐藏时（托盘/mini 演示态）同样有效 */
    const root = document.getElementById(opts.root || 'dockLayer') || document.getElementById('win');
    if (el.parentElement !== root) root.appendChild(el);
    el.classList.add('on');
    el.setAttribute('aria-expanded', 'true');
    active = { el: el, opts: opts };
    el.querySelectorAll('[data-mi]').forEach((b) => {
      const it = items[+b.dataset.mi];
      if (!it) return;
      b.addEventListener('click', (e) => {
        e.stopPropagation();
        if (it.disabled) return;
        if (it.sub) { openSub(el, b, it.sub); return; }
        close();
        it.run && it.run();
      });
      if (it.sub) b.addEventListener('mouseenter', () => openSub(el, b, it.sub));
    });
    place(el, opts.anchor, opts);
    return el;
  }

  function renderItem(it, i) {
    if (it.sep) return '<div class="sep"></div>';
    const icon = it.icon ? SW.icon(it.icon, { size: 15 }) : '<span style="width:15px"></span>';
    const right = it.right ? '<span class="mi-right">' + it.right + '</span>' : '';
    const caret = it.sub ? '<span class="caret mi-right">' + SW.icon('chevron-right', { size: 13 }) + '</span>' : '';
    const chk = it.checked ? '<span class="chk mi-right">' + SW.icon('check', { size: 13 }) + '</span>' : '';
    return '<button type="button" class="mi ' + (it.danger ? 'danger' : '') + '" data-mi="' + i + '"' +
      (it.disabled ? ' aria-disabled="true"' : '') + ' role="menuitem">' + icon + '<span>' + it.label + '</span>' + chk + right + caret + '</button>';
  }

  function openSub(host, btn, items) {
    closeSub();
    const el = document.createElement('div');
    el.className = 'menu on nested';
    el.style.position = 'absolute';
    el.innerHTML = items.map(renderItem).join('');
    const root = host.parentElement || document.getElementById('win');
    root.appendChild(el);
    el.querySelectorAll('[data-mi]').forEach((b) => {
      b.addEventListener('click', (e) => {
        e.stopPropagation();
        const it = items[+b.dataset.mi];
        if (!it || it.disabled) return;
        close();
        it.run && it.run();
      });
    });
    const hr = host.getBoundingClientRect(), wr = root.getBoundingClientRect();
    const br = btn.getBoundingClientRect();
    let left = hr.left - wr.left + hr.width + 6;
    const w = el.offsetWidth;
    if (left + w > wr.width) left = Math.max(0, hr.left - wr.left - w - 6);   /* 托盘菜单靠右时子菜单改向左展开，避免出界 */
    el.style.left = left + 'px';
    el.style.top = (br.top - wr.top - 6) + 'px';
    subEl = el;
  }
  function closeSub() { if (subEl) { subEl.remove(); subEl = null; } }

  function place(el, anchor, opts) {
    const root = (el.parentElement) || document.getElementById('dockLayer') || document.getElementById('win');
    const wr = root.getBoundingClientRect();
    if (opts.pos) { el.style.left = opts.pos.x + 'px'; el.style.top = opts.pos.y + 'px'; return; }
    if (!anchor) { el.style.left = '12px'; el.style.top = '52px'; return; }
    const r = anchor.getBoundingClientRect();
    if (opts.align === 'below-right') {
      el.style.left = Math.round(r.right - wr.left - el.offsetWidth) + 'px';
      el.style.top = Math.round(r.bottom - wr.top + 8) + 'px';
    } else if (opts.align === 'below-center') {
      el.style.left = Math.round(r.left - wr.left + r.width / 2 - el.offsetWidth / 2) + 'px';
      el.style.top = Math.round(r.bottom - wr.top + 8) + 'px';
    } else if (opts.align === 'above-right') {
      /* 托盘在屏幕底部 → 菜单在图标上方右对齐（§3.6） */
      el.style.left = Math.round(r.right - wr.left - el.offsetWidth) + 'px';
      el.style.top = Math.round(r.top - wr.top - el.offsetHeight - 8) + 'px';
    } else if (opts.align === 'page') {
      el.style.left = Math.round(r.left - wr.left) + 'px';
      el.style.top = Math.round(r.top - wr.top) + 'px';
    } else {
      el.style.left = Math.round(r.left - wr.left) + 'px';
      el.style.top = Math.round(r.bottom - wr.top + 6) + 'px';
    }
  }

  function close() {
    const el = active && active.el;
    if (el) { el.classList.remove('on'); el.setAttribute('aria-expanded', 'false'); }
    if (typeof active?.opts?.onClose === 'function') active.opts.onClose();
    active = null;
    closeSub();
  }
  M.close = close;
  M.isOpen = () => !!active;

  /* ---------------- 托盘 / 菜单栏右键菜单（§3.6 固定序） ----------------
     §3.6：已开启睡眠定时 → 显示「剩余 mm:ss」并置灰其余项。
     本原型把「其余项」落到播控三项（播放/暂停·上一曲·下一曲）：
     《05》R12 ④ 要求「退出经托盘菜单可完成且进程真正结束」，故「退出／显示主界面」不置灰。 */
  M.tray = function (anchor, opts) {
    opts = opts || {};
    const s = SW.store.get();
    const playing = s.play.playing;
    const sleepOn = s.settings.sleepMin > 0 && SW.sleep.remaining() > 0;
    const items = [
      { label: playing ? '暂停' : '播放', icon: playing ? 'pause' : 'play', disabled: sleepOn, run: () => SW.player.toggle() },
      { label: '上一曲', icon: 'skip-back', disabled: sleepOn, run: () => SW.player.prev() },
      { label: '下一曲', icon: 'skip-forward', disabled: sleepOn, run: () => SW.player.next() },
      { sep: true },
      { label: '睡眠定时', icon: 'timer', sub: M.sleepItems(), right: sleepOn ? '<span class="sleep-remain">剩余 ' + SW.sleep.remainText() + '</span>' : (s.settings.sleepMin ? '已关闭' : '') },
      { sep: true },
      { label: '显示主界面', icon: 'window-restore', run: () => SW.system.showMain() },
      { label: '退出', icon: 'power', danger: true, run: () => SW.system.quit() }
    ];
    mount('trayMenu', items, {
      anchor: anchor, align: opts.align || 'page', root: opts.root || 'stage',
      onClose: () => SW.store.set({ ui: { trayOpen: false } })
    });
    SW.store.set({ ui: { trayOpen: true } });
  };

  M.sleepItems = function () {
    const s = SW.store.get();
    const list = [{ label: '关闭', icon: 'ban', checked: !s.settings.sleepMin, run: () => SW.sleep.set(0) }];
    SW.SLEEP_MIN.forEach((m) => list.push({
      label: m + ' 分钟', checked: s.settings.sleepMin === m, run: () => SW.sleep.set(m)
    }));
    list.push({ sep: true });
    list.push({ label: '到点：暂停', checked: s.settings.sleepAction === 'pause', run: () => SW.sleep.setAction('pause') });
    list.push({ label: '到点：退出', checked: s.settings.sleepAction === 'quit', run: () => SW.sleep.setAction('quit') });
    return list;
  };

  /* ---------------- ☰ / ≡ / MENU 主菜单（§3.1 小方钮 + §3.2 标题行 MENU ▾） ---------------- */
  M.main = function (anchor) {
    const s = SW.store.get();
    const items = [
      { label: s.ui.libView === 'queue' ? '切到音乐库' : '切到队列（Default）', icon: 'list-music', run: () => { SW.store.set({ ui: { libView: s.ui.libView === 'queue' ? 'library' : 'queue' } }); SW.ui.renderList(); } },
      { label: '歌词秀面板', icon: 'align-left', checked: SW.store.get().ui.lyricOpen !== false, run: () => SW.ui.toggleLyricPanel() },
      { label: '设置…', icon: 'settings', run: () => SW.ui.openSettings() },
      { sep: true },
      { label: '添加文件夹…', icon: 'folder-plus', run: () => SW.library.startScan() },
      { label: '重新扫描', icon: 'refresh-cw', run: () => SW.library.startScan() },
      { label: '睡眠定时', icon: 'timer', sub: M.sleepItems() },
      { sep: true },
      { label: s.ui.panelOpen === false ? '恢复列表面板（F2）' : '收起列表面板（F2）', icon: s.ui.panelOpen === false ? 'chevrons-right' : 'panel-bottom', run: () => SW.ui.togglePanel() },
      { label: '打开 mini 面板', icon: 'audio-waveform', run: () => SW.system.openMini() },
      { sep: true },
      { label: '清空队列', icon: 'list-x', danger: true, disabled: !s.queue.length, run: () => SW.ui.confirmClear() }
    ];
    mount('ctxMenu', items, { anchor: anchor, align: 'page' });
  };

  /* ---------------- ▶▶ 长按＝模式菜单（§4 播放模式 R04） ---------------- */
  M.mode = function (anchor) {
    const cur = SW.store.get().play.mode;
    const items = SW.MODES.map((m) => ({
      label: m.label, icon: m.icon, checked: cur === m.id,
      run: () => { SW.player.setMode(m.id); SW.ui.swapModeAnim(); }
    }));
    mount('ctxMenu', items, { anchor: anchor, align: 'page' });
  };

  /* ---------------- 左栏文件夹行 ⋯ 菜单（§3.2：移除 / 重扫） ---------------- */
  M.folder = function (anchor) {
    const items = [
      { label: '重新扫描', icon: 'refresh-cw', run: () => SW.library.startScan() },
      { label: '在访达中打开', icon: 'folder-open', run: () => SW.toast('已打开文件夹（模拟）：' + SW.MUSIC_FOLDER, 'info') },
      { sep: true },
      { label: '从音乐库移除', icon: 'folder-x', danger: true, run: async () => {
        if (!await SW.confirm({ title: '从音乐库移除文件夹？', body: '移除后其曲目从库中清除（R01 ③）；磁盘文件不会被删除。', ok: '移除', danger: true })) return;
        SW.store.set({ settings: { noFolder: true } });
        SW.library.removeFolder();
      } }
    ];
    mount('ctxMenu', items, { anchor: anchor, align: 'above-right' });
  };

  /* ---------------- 列表右键菜单（§3.3） ---------------- */
  M.context = function (view, id, index, anchor) {
    const s = SW.store.get();
    const t = SW.track(id);
    let items;
    if (view === 'library') {
      items = [
        { label: '立即播放', icon: 'play', run: () => { SW.player.playFromLibrary(id); SW.store.set({ ui: { libView: 'queue' } }); SW.ui.renderLib(); } },
        { label: '下一曲播放', icon: 'arrow-down', run: () => SW.player.playNextOf(id) },
        { label: '加入队列', icon: 'plus', run: () => { const r = SW.player.addIds([id]); SW.toast(r.added ? '已加入队列末尾' : '该曲目不可入队', r.added ? 'info' : 'danger'); } },
        { label: '显示元数据', icon: 'info', run: () => SW.ui.showMeta(t) },
        { label: '从库隐藏', icon: 'eye-off', run: () => SW.ui.hideFromLibrary(id) },
        { sep: true },
        { label: '打开所在文件夹', icon: 'folder-open', run: () => SW.toast('已打开所在文件夹（模拟）：' + SW.MUSIC_FOLDER + '/' + (t ? t.album || '未分类' : ''), 'info') }
      ];
    } else {
      const isCur = s.play.trackId === id;
      items = [
        { label: '播放', icon: 'play', run: () => SW.player.playTrack(id) },
        { label: '上移', icon: 'arrow-up', disabled: index === 0, run: () => SW.player.move(index, index - 1) },
        { label: '下移', icon: 'arrow-down', disabled: index === s.queue.length - 1, run: () => SW.player.move(index, index + 2) },
        { sep: true },
        { label: '移出队列', icon: 'x', run: () => SW.player.removeAt(index) },
        { label: '删除并移除文件', icon: 'trash-2', danger: true, run: async () => {
          if (!await SW.confirm({ title: '删除并移除文件？', body: '将从音乐库索引与磁盘中移除「' + (t ? (t.title || t.file) : '') + '」。原型仅演示，真实删除在第三步实现。', ok: '删除', danger: true })) return;
          SW.ui.removeFile(id);
        } },
        { label: '清空队列', icon: 'list-x', danger: true, run: () => SW.ui.confirmClear() },
        { sep: true },
        { label: '打开所在文件夹', icon: 'folder-open', run: () => SW.toast('已打开所在文件夹（模拟）：' + SW.MUSIC_FOLDER + '/' + (t ? t.album || '未分类' : ''), 'info') }
      ];
      void isCur;
    }
    mount('ctxMenu', items, { anchor: anchor, align: 'page', onClose: () => {} });
  };

  document.addEventListener('click', (e) => {
    if (active && !active.el.contains(e.target)) close();
  });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });
  window.addEventListener('blur', () => close());
})();
