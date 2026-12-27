/* SwallowMusic 原型 · 睡眠定时（R20 / DESIGN §3.6 子菜单 + §5 微文案） */
(function () {
  const SW = (window.SW = window.SW || {});
  const S = (SW.sleep = {});
  let left = 0;         // 剩余秒
  let tickId = 0;

  S.set = function (min) {
    const st = SW.store.get();
    SW.store.set({ settings: { sleepMin: min } });
    if (!min) { S.stop(); SW.toast('睡眠定时已关闭', 'info'); }
    else {
      left = min * 60;
      S.start();
      SW.toast('睡眠定时：还剩 ' + min + ' 分钟 · 到点' + (st.settings.sleepAction === 'quit' ? '退出' : '暂停'), 'info');
    }
    SW.ui.renderSettings();
    SW.ui.renderMiniMode();
  };
  S.setAction = function (a) {
    SW.store.set({ settings: { sleepAction: a } });
    SW.toast('到点动作已设为「' + (a === 'quit' ? '退出' : '暂停') + '」', 'info');
    SW.ui.renderSettings();
  };
  S.custom = function () {
    const v = window.prompt('自定义分钟数（1–600）', '20');
    const n = parseInt(v, 10);
    if (!n || n < 1 || n > 600) { SW.toast('请输入 1–600 的分钟数', 'warn'); return; }
    S.set(n);
  };
  S.start = function () {
    clearInterval(tickId);
    tickId = setInterval(() => {
      if (left <= 0) return;
      left -= 1;
      if (left % 15 === 0) SW.ui.renderMiniMode();
      if (left <= 0) S.fire();
      else if (left === 60) SW.toast('睡眠定时：还剩 1 分钟', 'warn');
    }, 1000);
  };
  S.stop = function () { clearInterval(tickId); left = 0; SW.store.set({ settings: { sleepMin: 0 } }); };
  S.remaining = () => left;
  S.remainText = function () {
    const m = Math.floor(left / 60), s = left % 60;
    return String(m).padStart(2, '0') + ':' + String(s).padStart(2, '0');
  };
  S.fire = function () {
    const st = SW.store.get();
    clearInterval(tickId); left = 0;
    SW.store.set({ settings: { sleepMin: 0 } });
    if (st.settings.sleepAction === 'quit') {
      SW.toast('定时结束，正在退出应用', 'warn');
      SW.system.quit();
    } else {
      SW.player.pause();
      SW.toast('定时结束，已暂停播放', 'info');      /* §5 */
    }
    SW.ui.renderSettings();
    SW.ui.renderMiniMode();
  };
  S.tick = function () { /* 由播放 250ms tick 顺带刷新面板剩余（此处按秒计时，无需额外处理） */ };
})();
