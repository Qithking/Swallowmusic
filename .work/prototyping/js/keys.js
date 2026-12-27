/* SwallowMusic 原型 · 键盘快捷键（R16 / DESIGN §3.4 快捷键行、§4 进度条键盘）
   - 默认键全局生效（播放暂停 Space、上一/下一 Alt+←→、音量 ±、seek ±5s、静音 M、显示主界面）
   - 自定义录入态：录制中「按下组合键，Esc 取消」；冲突 → 行底 warn + 保留原值 + §5 文案
   - 与 lyric.js 的 stopPropagation 配合：焦点在歌词窗内时仍走全局 seek/播放（R16 ①）
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const K = (SW.keys = {});
  const store = SW.store;

  /* 系统常用键（演示冲突源） */
  const SYSTEM_TAKEN = ['Ctrl+Shift+M', '⌘⇧M', 'Alt+Tab', 'Ctrl+Alt+Del', '⌘Space', 'Ctrl+Space'];

  K.isRecording = false;
  K.recordTarget = null;

  K.combo = function (e) {
    const parts = [];
    if (e.ctrlKey) parts.push('Ctrl');
    if (e.metaKey) parts.push('⌘');
    if (e.altKey) parts.push('Alt');
    if (e.shiftKey) parts.push('Shift');
    let k = e.key;
    if (k === ' ') k = 'Space';
    else if (k === 'ArrowLeft') k = '←';
    else if (k === 'ArrowRight') k = '→';
    else if (k === 'ArrowUp') k = '↑';
    else if (k === 'ArrowDown') k = '↓';
    else if (k === 'Escape') k = 'Esc';
    else if (k.length === 1) k = k.toUpperCase();
    parts.push(k);
    return parts.join('+');
  };

  /* 把浏览器事件映射到动作 */
  function actionFor(combo) {
    const s = store.get();
    const map = {};
    SW.HOTKEYS.forEach((h) => {
      const custom = s.settings.hotkeys[h.id];
      map[custom || h.key] = h.id;
      /* macOS 副键（⌥←/⌘⇧M 等）同样可触发，但不覆盖已有主键映射 */
      if (!map[h.mac]) map[h.mac] = h.id;
      (h.alias || []).forEach((a) => { if (!map[a]) map[a] = h.id; });   /* ± 音量别名（§3.3） */
    });
    return map[combo];
  }

  K.run = function (id, combo) {
    switch (id) {
      case 'h1': SW.player.toggle(); break;
      case 'h2': SW.player.prev(); break;
      case 'h3': SW.player.next(); break;
      case 'h4': SW.player.setVolume(store.get().play.volume + 5); break;
      case 'h5': SW.player.setVolume(store.get().play.volume - 5); break;
      case 'h6': SW.player.seekBy(5); break;
      case 'h7': SW.player.seekBy(-5); break;
      case 'h8': SW.player.toggleMute(); break;
      case 'h9': { const cur = store.get().play.mode; const i = SW.MODES.findIndex((m) => m.id === cur); SW.player.setMode(SW.MODES[(i + 1) % SW.MODES.length].id); SW.ui.swapModeAnim(); break; }
      case 'h10': SW.ui.swapListLyric(); break;                 /* R10 标题行 ⇄ */
      case 'h11': SW.ui.toggleSpectrum(); break;                /* F1 频谱（§3.3） */
      case 'h12': SW.ui.togglePanel(); break;                   /* F2 列表面板显隐 */
      case 'h13': { const el = document.getElementById('quickInput'); if (el) { el.focus(); el.select(); } SW.ui.renderKeysPanel(); return true; }
      case 'h14': SW.system.showMain(); break;
      default: return false;
    }
    K.flash(combo, labelOf(id));
    return true;
  };
  function labelOf(id) {
    const h = SW.HOTKEYS.find((x) => x.id === id);
    return h ? h.action : id;
  }

  K.flash = function (combo, label) {
    K.last = { combo: combo, label: label, at: Date.now() };
    SW.ui.renderKeysPanel();
  };

  document.addEventListener('keydown', (e) => {
    /* 录制态优先 */
    if (K.isRecording) {
      e.preventDefault(); e.stopPropagation();
      if (e.key === 'Escape' || e.key === 'Esc') { K.stopRecord(); SW.toast('已取消录入', 'info'); return; }
      if (['Control', 'Alt', 'Shift', 'Meta'].includes(e.key)) return;
      const combo = K.combo(e);
      K.tryAssign(combo);
      return;
    }
    const tag = (e.target.tagName || '').toLowerCase();
    const typing = tag === 'input' || tag === 'textarea' || tag === 'select';
    /* 搜索框内不劫持按键 */
    if (typing && e.target.id === 'searchInput') return;
    const combo = K.combo(e);
    const id = actionFor(combo);
    if (!id) return;
    if (tag === 'input') return;
    /* Space 在按钮上会触发 click，避免双触发 */
    if (combo === 'Space' && tag === 'button') return;
    if (e.target.classList && e.target.classList.contains('track') && (combo === '←' || combo === '→')) {
      /* 进度条焦点：←→ 5s（§4） */
    }
    e.preventDefault();
    K.run(id, combo);
  });

  /* 冲突处理（R16 ③ + §5 文案） */
  K.tryAssign = function (combo) {
    const s = store.get();
    const target = K.recordTarget;
    const h = SW.HOTKEYS.find((x) => x.id === target);
    const clashSys = SYSTEM_TAKEN.includes(combo) || (h && h.sys && combo === h.key);
    const clashOther = SW.HOTKEYS.some((x) => x.id !== target && (s.settings.hotkeys[x.id] || x.key) === combo);
    K.stopRecord();
    if (clashSys || clashOther) {
      K.conflict = { id: target, combo: combo, sys: clashSys };
      SW.toast('「' + combo + '」已被' + (clashSys ? '系统或其他应用' : '其他快捷键') + '占用，保留原设置', 'warn', 6000);
      SW.ui.renderSettings();
      return;
    }
    SW.store.update('settings.hotkeys', (hk) => Object.assign({}, hk, { [target]: combo }));
    SW.toast('已设置「' + (h ? h.action : '') + '」= ' + combo + '（即时生效并持久化 R16 ②）', 'info');
    SW.ui.renderSettings();
  };
  K.startRecord = function (id) {
    K.isRecording = true;
    K.recordTarget = id;
    SW.ui.renderSettings();
  };
  K.stopRecord = function () {
    K.isRecording = false;
    K.recordTarget = null;
  };
  K.resetOne = function (id) {
    K.conflict = null;
    SW.store.update('settings.hotkeys', (hk) => { const n = Object.assign({}, hk); delete n[id]; return n; });
    SW.toast('已恢复默认', 'info');
    SW.ui.renderSettings();
  };
  K.resetAll = function () {
    K.conflict = null;
    SW.store.update('settings', (st) => Object.assign({}, st, { hotkeys: {} }));
    SW.toast('全部快捷键已恢复默认', 'info');
    SW.ui.renderSettings();
  };

  /* 媒体键按钮（演示 R15：系统媒体键路径） */
  K.media = function (k) { SW.system.mediaKey(k); };
})();
