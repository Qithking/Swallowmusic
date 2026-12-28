/* SwallowMusic 原型 · toast（DESIGN §4 其他：右上 r10、≤4 条堆叠、4s 自消） */
(function () {
  const SW = (window.SW = window.SW || {});
  const box = () => document.getElementById('toasts');
  const ICON = { info: 'check-circle', warn: 'alert', danger: 'alert' };

  SW.toast = function (text, kind, ms) {
    const el = document.createElement('div');
    el.className = 'toast ' + (kind || 'info');
    el.innerHTML = SW.icon(ICON[kind] || 'info', { size: 15 }) + '<span>' + text + '</span>';
    const b = box();
    if (!b) return;
    b.appendChild(el);
    while (b.children.length > 4) b.removeChild(b.firstChild);   /* ≤4 条堆叠 */
    setTimeout(() => {
      el.classList.add('out');
      setTimeout(() => el.remove(), 240);
    }, ms || 4000);                                              /* 4s 自消 */
  };

  /** 危险/确认对话框（模拟 NSGo 弹窗，r14 · 面板动效 motion.base） */
  SW.confirm = function (opts) {
    return new Promise((res) => {
      const mask = document.getElementById('modalMask');
      const m = document.getElementById('modal');
      m.innerHTML =
        '<div class="md-title">' + opts.title + '</div>' +
        '<div class="md-body">' + opts.body + '</div>' +
        '<div class="md-act">' +
        '<button type="button" class="btn" data-x="0">' + (opts.cancel || '取消') + '</button>' +
        '<button type="button" class="btn ' + (opts.danger ? 'btn-danger' : 'btn-primary') + '" data-x="1">' + (opts.ok || '确定') + '</button>' +
        '</div>';
      mask.classList.add('on');
      const done = (v) => { mask.classList.remove('on'); m.innerHTML = ''; res(v); };
      m.querySelectorAll('[data-x]').forEach((b) => b.addEventListener('click', () => done(b.dataset.x === '1')));
      mask.onclick = (e) => { if (e.target === mask) done(false); };
      setTimeout(() => { const f = m.querySelector('[data-x="1"]'); if (f) f.focus(); }, 60);
    });
  };
})();
