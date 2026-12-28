/* SwallowMusic 原型 · 模拟数据（R01/R08/R09/R10 输入）
   18 首中文曲目：艺术家/专辑/年份/时长/格式/采样率/位深/封面键/歌词键。
   格式覆盖 FLAC / ALAC / MP3 / OGG / WAV / AAC / AIFF / Opus（R08 八种）；
   含 1 首无内嵌封面（占位）、1 首近灰封面（取色兜底）、1 首黑边封面（过滤）、2 首带 .lrc、1 首已失效。
*/
(function () {
  const SW = (window.SW = window.SW || {});

  /* 时长均为秒（模拟播放内核按此推进） */
  SW.LIB = [
    { id: 't01', title: '夜航', artist: '陈屿', album: '潮间带', year: 2023, track: 1, dur: 251, fmt: 'FLAC', sr: 96000, bits: 24, art: 'c01_teal', file: '夜航.flac', lyric: 'l01' },
    { id: 't02', title: '晚风信箱', artist: '林声', album: '城南旧事', year: 2021, track: 2, dur: 228, fmt: 'ALAC', sr: 44100, bits: 16, art: 'c02_amber', file: '晚风信箱.m4a' },
    { id: 't03', title: '雪线以上', artist: '周迟', album: '高海拔录音', year: 2024, track: 3, dur: 314, fmt: 'FLAC', sr: 192000, bits: 24, art: 'c03_deepblue', file: '雪线以上.flac' },
    { id: 't04', title: '玫瑰渡口', artist: '苏未眠', album: '旧码头上', year: 2020, track: 4, dur: 242, fmt: 'MP3', sr: 44100, bits: 16, art: 'c04_magenta', file: '玫瑰渡口.mp3' },
    { id: 't05', title: '松林无线电', artist: '屿光', album: '北纬四十度', year: 2022, track: 5, dur: 275, fmt: 'OGG', sr: 48000, bits: 16, art: 'c05_forest', file: '松林无线电.ogg' },
    { id: 't06', title: '锈与光', artist: '何漾', album: '工业黄昏', year: 2023, track: 6, dur: 196, fmt: 'WAV', sr: 44100, bits: 24, art: 'c06_rust', file: '锈与光.wav' },
    { id: 't07', title: '深紫的房间', artist: '白鹭', album: '室内乐计划', year: 2019, track: 7, dur: 358, fmt: 'AAC', sr: 48000, bits: 16, art: 'c07_indigo', file: '深紫的房间.m4a' },
    { id: 't08', title: '海底电话亭', artist: '陈屿', album: '潮间带', year: 2023, track: 8, dur: 262, fmt: 'Opus', sr: 48000, bits: 16, art: 'c08_cyan', file: '海底电话亭.opus' },
    { id: 't09', title: '红蜡烛', artist: '苏未眠', album: '旧码头上', year: 2020, track: 9, dur: 207, fmt: 'FLAC', sr: 88200, bits: 24, art: 'c09_wine', file: '红蜡烛.flac' },
    { id: 't10', title: '沙丘电台', artist: '屿光', album: '北纬四十度', year: 2022, track: 10, dur: 289, fmt: 'AIFF', sr: 44100, bits: 16, art: 'c10_sand', file: '沙丘电台.aif' },
    { id: 't11', title: '灰色练习曲', artist: '白鹭', album: '室内乐计划', year: 2019, track: 11, dur: 233, fmt: 'FLAC', sr: 96000, bits: 24, art: 'c11_gray', file: '灰色练习曲.flac' },
    { id: 't12', title: '镜厅', artist: '何漾', album: '工业黄昏', year: 2023, track: 12, dur: 244, fmt: 'MP3', sr: 44100, bits: 16, art: 'c12_letterbox', file: '镜厅.mp3' },
    { id: 't13', title: '无声电影', artist: '林声', album: '城南旧事', year: 2021, track: 13, dur: 187, fmt: 'ALAC', sr: 44100, bits: 16, art: null, file: '无声电影.m4a' },   /* R09 无内嵌封面 → 占位 */
    { id: 't14', title: '潮汐表', artist: '周迟', album: '高海拔录音', year: 2024, track: 14, dur: 301, fmt: 'FLAC', sr: 192000, bits: 24, art: 'c03_deepblue', file: '潮汐表.flac' },
    { id: 't15', title: '旧火车', artist: '苏未眠', album: '旧码头上', year: 2020, track: 15, dur: 219, fmt: 'OGG', sr: 44100, bits: 16, art: 'c04_magenta', file: '旧火车.ogg' },
      { id: 't16', title: '雾中灯塔', artist: '陈屿', album: '潮间带', year: 2023, track: 16, dur: 268, fmt: 'FLAC', sr: 96000, bits: 24, art: 'c01_teal', file: '雾中灯塔.flac', lyric: 'l02' },
    { id: 't17', title: '', artist: '', album: '', year: 0, track: 0, dur: 154, fmt: 'MP3', sr: 44100, bits: 16, art: null, file: 'track_017.mp3', noTag: true },  /* R08 ③ 元数据丢失仍显示文件名 */
    { id: 't18', title: '去年的照片', artist: '林声', album: '城南旧事', year: 2021, track: 18, dur: 236, fmt: 'MP3', sr: 44100, bits: 16, art: 'c02_amber', file: '去年的照片.mp3', stale: true }  /* R01 ③ 文件消失标记失效 */
  ];

  /* R08 副行口径：`{格式} ∷ {kHz}, {kbps}, {MB}` —— 按格式/采样率/位深推导码率与体积（模拟） */
  const BR = { FLAC: null, ALAC: null, WAV: null, AIFF: null, MP3: 192, AAC: 256, OGG: 141, Opus: 128 };
  SW.LIB.forEach(function (t) {
    if (BR[t.fmt] != null) { t.kbps = BR[t.fmt] + (t.id.charCodeAt(2) % 5) * 3; }
    else { t.kbps = Math.round(t.sr / 1000 * t.bits * 2 * 0.56); }   // 无损近似码率
    t.size = +(t.kbps * t.dur / 8 / 1000).toFixed(2);                // MB
  });

  /* 模拟 .lrc（R10）：mm:ss.xx */
  SW.LRC = {
    l01: [
      [0, '夜航'],
      [8, '词/曲：陈屿'],
      [17, '海风把灯塔折成一只纸船'],
      [26, '放进我口袋里 带着盐的味道'],
      [36, '潮水退到凌晨三点钟'],
      [46, '把白天的名字都还给了沙滩'],
      [57, '我沿着没有路灯的航线走'],
      [68, '沿着没有回音的航线走'],
      [80, '渔火一盏一盏 灭了又亮'],
      [92, '像谁在很远的地方 反复练习告别'],
      [105, '夜航 夜航'],
      [116, '把影子留在岸上 只带歌声出海'],
      [129, '夜航 夜航'],
      [140, '直到天边渗出第一封白色的信'],
      [154, '我在甲板上数完所有的浪'],
      [168, '才发现最远的一浪 是自己'],
      [183, '如果黎明不肯靠岸'],
      [197, '就把船翻过来 当作天空'],
      [214, '（间奏）'],
      [236, '夜航的人 不需要舵']
    ],
    l02: [
      [0, '雾中灯塔'],
      [10, '雾把整座海湾收进一只白瓷碗'],
      [22, '灯在碗底 一下一下地敲'],
      [35, '有人说那是心跳'],
      [47, '有人说那是暗号'],
      [60, '我把收音机拧到没有台的频率'],
      [74, '听一整夜的 海在翻身'],
      [88, '灯塔啊 灯塔'],
      [100, '你照不到的地方 我们怎么回家'],
      [114, '灯塔不回答'],
      [126, '它只是转'],
      [140, '天快亮的时候雾散了'],
      [155, '碗还在 海已经不在了'],
      [172, '（尾奏）'],
      [210, '（静场）']
    ]
  };

  /* 模拟输出设备（R07）：最大原生采样率/位深，用于「实际协商」显示与重采样告警 */
  SW.DEVICES = [
    { id: 'sys', name: '系统默认（Realtek 高保真音频）', maxSr: 48000, maxBits: 24, exclusive: false, note: '走系统混音' },
    { id: 'dac', name: 'USB DAC · Topping D30 II', maxSr: 192000, maxBits: 32, exclusive: true, note: '可独占（WASAPI/CoreAudio）' },
    { id: 'monitor', name: 'DisplayPort 显示器扬声器', maxSr: 44100, maxBits: 16, exclusive: false, note: '仅立体声' }
  ];

  SW.MUSIC_FOLDER = '~/Music';

  /* 封面键 → 资源路径（规格与 tools/gen-covers.py 同源） */
  SW.artUrl = function (key) {
    const a = (window.SW_ART || {})[key];
    return a ? 'assets/covers/' + a.file : null;
  };

  /* 快捷键默认（R16 / DESIGN §3.4 快捷键行） */
  SW.HOTKEYS = [
    { id: 'h1', action: '播放 / 暂停', key: 'Space', mac: 'Space', sys: false },
    { id: 'h2', action: '上一曲', key: 'Alt+←', mac: '⌥←', sys: false },
    { id: 'h3', action: '下一曲', key: 'Alt+→', mac: '⌥→', sys: false },
    { id: 'h4', action: '音量 +5', key: 'Ctrl+↑', mac: '⌘⇧↑', sys: false, alias: ['+', '='] },
    { id: 'h5', action: '音量 −5', key: 'Ctrl+↓', mac: '⌘⇧↓', sys: false, alias: ['-', '_'] },
    { id: 'h6', action: '快进 5 秒', key: '→', mac: '→', sys: true, sysNote: '系统媒体键同效' },
    { id: 'h7', action: '快退 5 秒', key: '←', mac: '←', sys: true, sysNote: '系统媒体键同效' },
    { id: 'h8', action: '静音 / 恢复', key: 'M', mac: 'M', sys: false },
    { id: 'h9', action: '播放模式循环', key: 'Ctrl+Shift+M', mac: '⌘⇧M', sys: true, sysNote: '已被系统占用（演示冲突 R16 ③）' },
    { id: 'h10', action: 'PLAYLIST ⇄ LYRICS', key: 'L', mac: 'L', sys: false },
    { id: 'h11', action: '频谱 开/仅播放/关', key: 'F1', mac: 'F1', sys: false },
    { id: 'h12', action: '列表面板显隐（CLOSE/»）', key: 'F2', mac: 'F2', sys: false },
    { id: 'h13', action: '聚焦快速搜索', key: 'Ctrl+F', mac: '⌘F', sys: false },
    { id: 'h14', action: '显示主界面 / 唤起实例', key: 'Ctrl+Alt+M', mac: '⌃⌥M', sys: false }
  ];

  /* 睡眠定时档位（R20） */
  SW.SLEEP_MIN = [15, 30, 45, 60, 90];

  /* 播放模式（R04） */
  SW.MODES = [
    { id: 'order', label: '顺序播放', icon: 'list-ordered' },
    { id: 'repeat', label: '列表循环', icon: 'repeat' },
    { id: 'one', label: '单曲循环', icon: 'repeat-1' },
    { id: 'shuffle', label: '随机播放', icon: 'shuffle' }
  ];

  SW.fmtDur = function (s) {
    s = Math.max(0, Math.floor(s));
    const m = Math.floor(s / 60), r = s % 60;
    return m + ':' + String(r).padStart(2, '0');
  };
  SW.fmtClock = function (s) {
    s = Math.max(0, Math.floor(s));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
    return (h ? h + ':' + String(m).padStart(2, '0') : String(m)) + ':' + String(r).padStart(2, '0');
  };
  /* 采样率文案：44.1/48/88.2/96/192 kHz + 位深（R06 ①） */
  SW.rateLabel = function (t) {
    if (!t) return '—';
    const khz = (t.sr / 1000).toString().replace(/\.0$/, '');
    return khz + 'kHz/' + t.bits + 'bit';
  };
})();
