/* SwallowMusic 原型 · 状态源（简单 JS store）
   单一状态源：主界面 / 列表页 / mini 面板 / 托盘菜单 / 设置 全部读写同一份（R12 ①② 双向同步）。
   持久化 = localStorage（模拟 R14 SQLite：队列 / 播放位置 / 设置 / 取色缓存 / 窗口尺寸）。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const KEY = 'swallowmusic.prototype.v4';

  const DEFAULTS = {
    settings: {
      theme: 'light',           /* v6.2（2026-12-28 13:52）：默认浅色白底（用户「背景默认就是白色」） */            // 跟随系统 / 浅铝·橙 / 暗金属·橙（R13 外观，🔴 C2 双皮肤）
      spectrum: 'on',           // 频谱：on / play（仅播放时）/ off（§3.3 外观）
      ledMode: 'elapsed',       // LED 主显：elapsed / remain / total / rotate（§4 LED）
      systemDark: true,         // 「跟随系统」时系统的主题（演示用可切）
      colorPick: true,          // 封面取色（强调色与微渐变）rev.2 改名 C4
      zebra: true,              // 交替行纹（rev.2 新增，C6）
      motion: true,             // 播放页动效（呼吸 + 歌词滚动）
      restoreSize: true,        // 恢复上次窗口尺寸
      device: 'dac',
      buffer: 512,
      gapless: true,
      bitPerfect: true,
      defaultMode: 'order',
      resumeOnStart: true,      // 启动后自动续播（R19）
      closeBehavior: 'hide',    // hide 隐藏继续播 / tray 最小化到托盘 / quit 退出（R11）
      sleepMin: 0,              // R20：0=关
      sleepAction: 'pause',     // 到点：pause | quit
      hotkeys: {},              // 自定义覆盖 { id: 'Alt+J' }
      linuxStatusNotifier: true // Linux 端 StatusNotifier 可用性演示开关
    },
    ui: {
      os: 'macos',
      page: 'player',           // player（三栏）| settings（就地覆盖工作区）
      setGroup: 'appearance',
      libView: 'queue',         // queue（Default tab）| library（音乐库 tab）| fav（我的收藏 tab，草稿 #10）
      /* v6 磁吸布局（R14 持久化）：groups＝组合划分（每组一个外框，首位区域的标题栏＝统一标题栏）
         framePos / frameSize＝各外框位置与尺寸（独立窗口形态可拖动，03 表二 #10） */
      dockGroups: [['now', 'list'], ['lyric']],
      framePos: {},
      frameSize: {},
      panelOpen: true,          // 列表面板显隐（CLOSE/»，§3.5 窄态）
      lyricOpen: true,          // 歌词秀独立副面板显隐（03 表二 #5 · 17:47 确认，R14 持久化）
      scale: 1,                 // 窗口档位 1 / 1.25 / 1.5（§3.5 宽度按档）
      alwaysOnTop: false,
      search: '',
      selId: null,              // 表格单击选中行
      windowVisible: true,
      focused: true,
      narrow: false,
      scanning: false,
      scanPct: 0,
      scanResult: null,
      trayOpen: false,
      miniOpen: false,
      volOpen: false,
      followLyric: true
    },
    queue: ['t01', 't03', 't05', 't02', 't14', 't08', 't11'],
    /* v6 草稿「我的收藏」tab ＝ 演示数据（心形点亮的歌，03 表二 #11 待确认口径） */
    favs: ['t01', 't03', 't08', 't11', 't05', 't14', 't02'],
    play: {
      trackId: 't01',
      playing: false,
      pos: 0,
      mode: 'order',
      volume: 62,
      muted: false,
      lastVol: 62,
      shuffleOrder: [],
      shuffleIdx: -1,
      resumeNote: null          // 续播提示（R19）
    },
    persist: {                 // 上次退出保存（R14 ①）
      trackId: 't01',
      pos: 221,
      mode: 'order',
      volume: 62
    },
    colorCache: {},            // 封面摘要 → 五令牌（§2.2 步 8）
    field: null,               // 当前生效令牌
    fieldPrev: null,           // 上一首令牌（防闪变 ② 沿用上一首色）
    windowSize: { w: 420, h: 660 }
  };

  function clone(v) { return JSON.parse(JSON.stringify(v)); }
  function merge(base, patch) {
    const out = clone(base);
    Object.keys(patch || {}).forEach((k) => {
      if (patch[k] && typeof patch[k] === 'object' && !Array.isArray(patch[k]) && typeof out[k] === 'object' && out[k] && !Array.isArray(out[k])) {
        out[k] = merge(out[k], patch[k]);
      } else out[k] = patch[k];
    });
    return out;
  }

  let saved = null;
  try { saved = JSON.parse(localStorage.getItem(KEY) || 'null'); } catch (e) { saved = null; }
  /* 设置损坏 → 用默认值且不崩溃（R13 ③） */
  if (saved && (typeof saved !== 'object' || Array.isArray(saved) || !saved.settings || !saved.play)) saved = null;
  /* 旧 rev → v4 迁移：布局换代（rev.3 双栏皮肤 → v4 上下双面板），
     旧窗口尺寸/页面态作废（保留设置项本身） */
  if (saved) {
    if (saved.rev !== 4) {
      delete saved.windowSize;
      if (saved.ui) { delete saved.ui.page; }
      saved.rev = 4;
    }
    if (saved.windowSize && (saved.windowSize.w < 400 || saved.windowSize.h < 520)) saved.windowSize = null;
  }

  const initial = merge(DEFAULTS.settings === undefined ? {} : { settings: DEFAULTS.settings, ui: DEFAULTS.ui, queue: DEFAULTS.queue, play: DEFAULTS.play, persist: DEFAULTS.persist, colorCache: {}, field: null, fieldPrev: null, windowSize: DEFAULTS.windowSize }, saved || {});

  const subs = [];
  let state = initial;
  let dirty = false;

  const store = SW.store = {
    get() { return state; },
    s(path) {
      return path.split('.').reduce((o, k) => (o == null ? o : o[k]), state);
    },
    set(patch, opts) {
      state = merge(state, patch);
      normalize();
      notify(opts && opts.reason);
    },
    /** 局部更新（返回新值的函数式） */
    update(path, fn) {
      const keys = path.split('.');
      const copy = clone(state);
      let cur = copy;
      for (let i = 0; i < keys.length - 1; i++) cur = cur[keys[i]];
      cur[keys[keys.length - 1]] = fn(cur[keys[keys.length - 1]]);
      state = copy;
      notify('update:' + path);
    },
    sub(fn) { subs.push(fn); return () => subs.splice(subs.indexOf(fn), 1); },
    resetSettings() {
      state = merge(state, { settings: clone(DEFAULTS.settings), colorCache: {} });
      persistNow();
      notify('reset-settings');
    },
    rebuildDb() {
      state = merge(state, { queue: [], play: { trackId: null, playing: false, pos: 0, mode: DEFAULTS.settings.defaultMode, volume: state.play.volume, muted: false, lastVol: state.play.lastVol, shuffleOrder: [], shuffleIdx: -1, resumeNote: null }, persist: { trackId: null, pos: 0, mode: DEFAULTS.settings.defaultMode, volume: state.play.volume }, colorCache: {} });
      persistNow();
      notify('rebuild-db');
    },
    persist: persistNow,
    clearPersist() { try { localStorage.removeItem(KEY); } catch (e) {} },
    defaults: DEFAULTS
  };

  function normalize() {
    /* 主题「跟随系统」→ 实际亮暗 */
    const st = state.settings;
    state.resolvedTheme = st.theme === 'system' ? (st.systemDark ? 'dark' : 'light') : st.theme;
    /* 音量 0–100 */
    if (typeof st.buffer !== 'number') st.buffer = 512;
  }
  normalize();

  function persistNow() {
    /* 同步内存快照（模拟 SQLite 写入：队列 / 播放位置 / 设置 / 色板缓存） */
    state.persist = { trackId: state.play.trackId, pos: state.play.pos, mode: state.play.mode, volume: state.play.volume };
    try {
      localStorage.setItem(KEY, JSON.stringify({
        rev: 4,
        settings: state.settings,
        queue: state.queue,
        play: { mode: state.play.mode, volume: state.play.volume, muted: state.play.muted, lastVol: state.play.lastVol },
        persist: { trackId: state.play.trackId, pos: state.play.pos, mode: state.play.mode, volume: state.play.volume },
        colorCache: state.colorCache,
        favs: state.favs,
        windowSize: state.windowSize,
        ui: {
          os: state.ui.os, page: state.ui.page, setGroup: state.ui.setGroup, libView: state.ui.libView,
          panelOpen: state.ui.panelOpen, lyricOpen: state.ui.lyricOpen, scale: state.ui.scale,
          dockGroups: state.ui.dockGroups, framePos: state.ui.framePos, frameSize: state.ui.frameSize
        }
      }));
    } catch (e) { /* file:// 下部分浏览器禁 storage，忽略即可 */ }
  }

  function notify(reason) {
    subs.forEach((f) => { try { f(state, reason); } catch (e) { console.error('[render]', e); } });
    if (!dirty) { dirty = true; setTimeout(() => { dirty = false; persistNow(); }, 600); }
  }

  /* ---------------- 队列 / 曲目便捷方法 ---------------- */
  SW.track = function (id) { return SW.LIB.find((t) => t.id === id) || null; };
  SW.queueTracks = function () { return state.queue.map(SW.track).filter(Boolean); };
})();
