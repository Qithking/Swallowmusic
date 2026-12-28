/* SwallowMusic 原型 · 拖文件入窗（R05 ① / DESIGN §4 拖文件入窗遮罩）
   同时支持：
   1) 真实拖放（浏览器有权限时，dataTransfer.files → 按扩展名判定类型）
   2) 演示按钮注入的「假 dataTransfer」（file:// 下浏览器不接受脚本构造的文件，故用假对象走同一处理函数）
   遮罩规格：inset 12px / 2px accent 虚线 / r18 / 160ms 淡入；中央卡 220×88「松开以加入队列」+ caption「N 项」；
   含非法类型 → 转 warn「仅支持 MP3/AAC/ALAC/FLAC/WAV/AIFF/OGG/Opus」；拖出或 Esc → 120ms 淡出；文件夹递归。
*/
(function () {
  const SW = (window.SW = window.SW || {});
  const D = (SW.dnd = {});

  const OK_EXT = ['mp3', 'm4a', 'aac', 'alac', 'flac', 'wav', 'aif', 'aiff', 'ogg', 'opus'];
  const EXT_FMT = { mp3: 'MP3', m4a: 'AAC', aac: 'AAC', alac: 'ALAC', flac: 'FLAC', wav: 'WAV', aif: 'AIFF', aiff: 'AIFF', ogg: 'OGG', opus: 'Opus' };
  const SR = { flac: 96000, wav: 44100, aiff: 44100, aif: 44100, alac: 44100, m4a: 44100, aac: 44100, mp3: 44100, ogg: 48000, opus: 48000 };

  let state = null;   // {items:[{name,kind}]}

  const overlay = () => document.getElementById('drop');

  D.show = function (items) {
    const bad = items.filter((i) => i.kind === 'bad').length;
    const good = items.length - bad;
    state = { items: items, bad: bad, good: good };
    const el = overlay();
    if (!el) return;
    el.classList.add('on');
    el.classList.toggle('warn', bad > 0);
    el.innerHTML =
      '<div class="drop-frame"></div>' +
      '<div class="drop-card" id="dropCard">' +
      '<div class="dc-t">' + (bad ? '仅支持 MP3/AAC/ALAC/FLAC/WAV/AIFF/OGG/Opus' : '松开以加入队列') + '</div>' +
      '<div class="dc-s">' + (bad
        ? good + ' 项可加入 · ' + bad + ' 项类型不支持'
        : items.length + ' 项' + (items.some((i) => i.kind === 'folder') ? '（含文件夹，递归扫描）' : '')) + '</div>' +
      '</div>';
    /* field 提亮 8% + scrim α→.70 */
    document.getElementById('win').classList.add('dropping');
  };

  D.hide = function () {
    state = null;
    const el = overlay();
    if (!el) return;
    el.classList.add('out');
    document.getElementById('win').classList.remove('dropping');
    setTimeout(() => { el.classList.remove('on'); el.classList.remove('out'); el.innerHTML = ''; }, 120);
  };

  D.drop = function () {
    if (!state) return;
    const items = state.items;
    const ids = [];
    let unknown = 0, unsupported = 0;
    items.forEach((it) => {
      if (it.kind === 'bad') { unsupported++; return; }
      if (it.kind === 'folder') { unknown += D.expandFolder(it.name, ids); return; }
      const hit = SW.LIB.find((t) => t.file === it.name || t.title === stripExt(it.name));
      if (hit) { if (!hit.stale) ids.push(hit.id); else unsupported++; return; }
      ids.push(D.intake(it.name));
    });
    D.hide();
    if (!ids.length) { SW.toast('没有可加入队列的音频文件', 'warn'); return; }
    const before = SW.store.get().queue.length;
    SW.player.addIds(ids);
    const st = SW.store.get();
    SW.ui.renderAll();
    if (!before) SW.player.playTrack(ids[0]);                  /* 空队列直接开演（打开即播） */
    SW.toast('已加入队列 ' + (st.queue.length - before) + ' 项' + (unsupported ? ' · 跳过 ' + unsupported + ' 项不支持' : ''), unsupported ? 'warn' : 'info');
  };

  /** 拖入的库外音频：模拟「读取标签入库」（R01/R09），元数据缺失则显示文件名（R08 ③） */
  D.intake = function (name) {
    const ext = (name.split('.').pop() || '').toLowerCase();
    const id = 'x' + (SW.LIB.length + 1) + '_' + Math.random().toString(36).slice(2, 6);
    const title = stripExt(name);
    const noTag = /^(track|audio|untitled|未知|未命名)/i.test(title);
    const dur = 150 + Math.floor(Math.random() * 160);
    const fmt = EXT_FMT[ext] || 'MP3';
    const sr = SR[ext] || 44100;
    const bits = ext === 'flac' || ext === 'wav' ? 24 : 16;
    /* 与 data.js 同源推导：无损按采样率/位深近似，有损按格式基准（R09 元数据） */
    const LOSSY = { MP3: 192, AAC: 256, OGG: 141, Opus: 128 };
    const kbps = LOSSY[fmt] != null ? LOSSY[fmt] + (id.charCodeAt(1) % 5) * 3 : Math.round(sr / 1000 * bits * 2 * 0.56);
    SW.LIB.push({
      id: id,
      title: noTag ? '' : title,
      artist: '', album: '', year: 0, track: 0,
      dur: dur,
      fmt: fmt,
      sr: sr,
      bits: bits,
      kbps: kbps,
      size: +(kbps * dur / 8 / 1000).toFixed(2),   /* MB：徽标 tooltip / 元数据弹窗需要 */
      art: null,                                  /* 拖入的新曲目无内嵌封面 → 占位图（R09） */
      file: name,
      noTag: noTag
    });
    unknownNote();
    return id;
  };
  let noteShown = 0;
  function unknownNote() {
    if (noteShown++) return;
    setTimeout(() => SW.toast('已读取标签并写入音乐库索引（模拟 R01 增量）', 'info', 3200), 300);
  }
  function stripExt(n) { return n.replace(/\.[a-z0-9]+$/i, ''); }

  /** 文件夹递归入队（R05 ①） */
  D.expandFolder = function (name, out) {
    const n = 3;
    for (let i = 1; i <= n; i++) out.push(D.intake(name.replace(/\/$/, '') + '/新曲目 0' + i + '.flac'));
    return 0;
  };

  /* ---------------- 假 dataTransfer（演示按钮调用） ---------------- */
  D.fakeFiles = function (onlyBad) {
    const nodes = Array.from(document.querySelectorAll('#fakeFiles span'));
    const picks = nodes.filter((n) => (onlyBad ? n.dataset.kind === 'bad' : n.dataset.kind === 'audio')).slice(0, onlyBad ? 2 : 4);
    return picks.map((n) => ({ name: n.dataset.name, kind: n.dataset.kind }));
  };
  D.simulate = function (onlyBad) {
    D.show(D.fakeFiles(onlyBad));
    if (onlyBad) {
      setTimeout(() => { D.hide(); SW.toast('已取消拖入：类型不支持的文件不会进入队列（R08 ②）', 'warn', 5000); }, 2400);
      return;
    }
    setTimeout(() => { D.drop(); }, 1400);
  };

  /* ---------------- 真实拖放 ---------------- */
  function fromDataTransfer(dt) {
    const out = [];
    if (dt.items && dt.items.length) {
      for (const it of dt.items) {
        if (it.kind !== 'file') continue;
        const f = it.getAsFile();
        const nm = (f && f.name) || it.type || '文件';
        const ext = (nm.split('.').pop() || '').toLowerCase();
        out.push({ name: nm, kind: OK_EXT.includes(ext) ? 'audio' : (/^(folder|directory|text\/uri-list)/i.test(it.type) ? 'folder' : 'bad') });
      }
    }
    if (!out.length && dt.files && dt.files.length) {
      for (const f of dt.files) {
        const ext = (f.name.split('.').pop() || '').toLowerCase();
        out.push({ name: f.name, kind: OK_EXT.includes(ext) ? 'audio' : 'bad' });
      }
    }
    return out;
  }

  function bind() {
    /* v6：遮罩与拖放热区 = 磁吸层（dockLayer），覆盖全部组合外框（区域可独立成窗） */
    const win = document.getElementById('dockLayer') || document.getElementById('win');
    let depth = 0;
    win.addEventListener('dragenter', (e) => {
      if (!e.dataTransfer) return;
      e.preventDefault(); depth++;
      const items = fromDataTransfer(e.dataTransfer);
      if (items.length) D.show(items);
    });
    win.addEventListener('dragover', (e) => { if (state) { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; } });
    win.addEventListener('dragleave', () => { if (--depth <= 0) { depth = 0; D.hide(); } });
    win.addEventListener('drop', (e) => {
      if (!state) return;
      e.preventDefault(); depth = 0;
      D.drop();
    });
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && state) { D.hide(); SW.toast('已取消拖入', 'info', 2000); } });
  }
  D.bind = bind;
})();
