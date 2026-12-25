// 干员扫描小程序的全部前端逻辑，没有用任何框架。
// 从上到下依次是：公共部分、相机、扫描和获取动画、语音、图鉴、详情、启动。

'use strict';

function $(id) { return document.getElementById(id); }

var tg = window.Telegram && window.Telegram.WebApp;

// ============================== 公共部分 ==============================

// 调后端接口。每个请求都带上 Telegram 给的 initData，后端靠它认人。
function api(path, options) {
  options = options || {};
  options.headers = { Authorization: 'tma ' + (tg ? tg.initData : '') };
  return fetch(path, options).then(function (response) {
    return response.json().then(function (body) {
      if (!response.ok) throw new Error(body.error || '请求失败');
      return body;
    });
  });
}

var toastTimer = null;

function toast(text) {
  $('toast').textContent = text;
  $('toast').hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(function () { $('toast').hidden = true; }, 2500);
}

// 三星及以下共用一种颜色
function starClass(star) {
  return 'star-' + Math.max(star, 3);
}

function setStarClass(element, star) {
  element.classList.remove('star-3', 'star-4', 'star-5', 'star-6');
  element.classList.add(starClass(star));
}

// ============================== 相机 ==============================

var camera = $('camera');
var cameraStream = null;

function startCamera() {
  if (cameraStream) return;
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    showCameraOff('这个环境不支持实时取景');
    return;
  }
  navigator.mediaDevices.getUserMedia({
    audio: false,
    // 优先后置摄像头；分辨率要高一点，放大之后裁出来的画面才不会太糊
    video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } }
  }).then(function (stream) {
    cameraStream = stream;
    camera.srcObject = stream;
    $('camera-off').hidden = true;
  }).catch(function () {
    showCameraOff('相机没有打开');
  });
}

function stopCamera() {
  if (!cameraStream) return;
  cameraStream.getTracks().forEach(function (track) { track.stop(); });
  cameraStream = null;
}

function showCameraOff(text) {
  $('camera-off-text').textContent = text;
  $('camera-off').hidden = false;
}

// ---- 变焦 ----
// 网页里控制不了手机的镜头，这里是数码变焦：把取景画面放大显示，拍的时候只截中间那一块。

var MIN_ZOOM = 1;
var MAX_ZOOM = 4;
var zoom = 1;

function setZoom(value) {
  zoom = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, value));
  camera.style.transform = 'scale(' + zoom + ')';
  $('zoom').textContent = zoom.toFixed(1) + '×';
}

// 点一下倍数，在 1、2、3 倍之间切换
function nextZoom() {
  setZoom(zoom >= 3 ? 1 : Math.floor(zoom) + 1);
}

// 两根手指捏合、张开
var pinchStartDistance = 0;
var pinchStartZoom = 1;

function fingerDistance(touches) {
  var dx = touches[0].clientX - touches[1].clientX;
  var dy = touches[0].clientY - touches[1].clientY;
  return Math.sqrt(dx * dx + dy * dy);
}

function onPinchStart(event) {
  if (event.touches.length !== 2 || phase !== 'idle') return;
  pinchStartDistance = fingerDistance(event.touches);
  pinchStartZoom = zoom;
}

function onPinchMove(event) {
  if (event.touches.length !== 2 || !pinchStartDistance) return;
  event.preventDefault();   // 不让页面自己跟着缩放
  setZoom(pinchStartZoom * fingerDistance(event.touches) / pinchStartDistance);
}

function onPinchEnd(event) {
  if (event.touches.length < 2) pinchStartDistance = 0;
}

// 上传前把照片缩到长边不超过这个像素数，识别物体够用了，传得也快
var MAX_PHOTO_SIDE = 768;

// 把视频当前画面或一张图片缩小成 JPEG。source 是 <video> 或 <img>。
// zoom 大于 1 时只截中间的 1/zoom，和取景时放大看到的范围对应。
function shrinkToJpeg(source, zoom) {
  var fullWidth = source.videoWidth || source.naturalWidth;
  var fullHeight = source.videoHeight || source.naturalHeight;
  var width = fullWidth / (zoom || 1);
  var height = fullHeight / (zoom || 1);
  var scale = Math.min(1, MAX_PHOTO_SIDE / Math.max(width, height));

  var canvas = document.createElement('canvas');
  canvas.width = Math.round(width * scale);
  canvas.height = Math.round(height * scale);
  canvas.getContext('2d').drawImage(source,
    (fullWidth - width) / 2, (fullHeight - height) / 2, width, height,
    0, 0, canvas.width, canvas.height);

  return new Promise(function (resolve) {
    canvas.toBlob(resolve, 'image/jpeg', 0.8);
  });
}

// ============================== 扫描和获取动画 ==============================

var scanView = $('scan-view');

// 当前进行到哪一步：
//   idle     取景中，可以按快门
//   waiting  照片已发出，等后端结果
//   intro    结果回来了，正在播"目标确认"和星级光效，点一下可以跳过
//   done     干员已经登场，或者没扫到；点一下回到取景
var phase = 'idle';

var WAITING_TEXTS = ['正在锁定目标', '正在比对干员档案', '正在检索罗德岛数据库', '信号较弱，请稍候'];
var waitingTimer = null;

function onShutter() {
  if (phase !== 'idle') return;
  if (!cameraStream || !camera.videoWidth) {
    toast('相机还没准备好');
    return;
  }
  unlockVoice();
  shrinkToJpeg(camera, zoom).then(scan);
}

// 实时取景用不了时的备用路线：调起系统相机拍一张
function onSystemPhoto(event) {
  var file = event.target.files[0];
  event.target.value = '';
  if (!file || phase !== 'idle') return;
  unlockVoice();

  var image = new Image();
  image.onload = function () {
    shrinkToJpeg(image).then(scan);
    URL.revokeObjectURL(image.src);
  };
  image.src = URL.createObjectURL(file);
}

function scan(photo) {
  phase = 'waiting';
  $('camera-off').hidden = true;
  $('frozen').src = URL.createObjectURL(photo);
  $('reveal').hidden = false;
  scanView.classList.add('scanning');

  // 等待的时间不固定，轮换几句话，免得看起来像卡住了
  var index = 0;
  setStatus('SCANNING', WAITING_TEXTS[0]);
  waitingTimer = setInterval(function () {
    index = Math.min(index + 1, WAITING_TEXTS.length - 1);
    setStatus('SCANNING', WAITING_TEXTS[index]);
  }, 2500);

  var form = new FormData();
  form.append('photo', photo, 'photo.jpg');

  api('api/scan', { method: 'POST', body: form }).then(function (result) {
    clearInterval(waitingTimer);
    showRemaining(result);
    if (result.hit) {
      playReveal(result);
    } else {
      showMiss();
    }
  }).catch(function (err) {
    clearInterval(waitingTimer);
    toast(err.message);
    resetScan();
  });
}

function setStatus(english, text) {
  $('status-en').textContent = english;
  $('status-text').textContent = text;
}

function showMiss() {
  scanView.classList.remove('scanning');
  scanView.classList.add('revealing', 'can-close');
  setStatus('NO SIGNAL', '这里没有干员的踪迹');
  phase = 'done';
}

// 可以被跳过的等待。intro 阶段点一下屏幕，后面的等待全部立刻结束。
var skipped = false;
var endCurrentWait = null;

function wait(ms) {
  if (skipped) return Promise.resolve();
  return new Promise(function (resolve) {
    var timer = setTimeout(resolve, ms);
    endCurrentWait = function () { clearTimeout(timer); resolve(); };
  });
}

// 预加载立绘，最多等 4 秒，加载不出来也继续（登场时就没有立绘）
function preloadPainting(url) {
  return new Promise(function (resolve) {
    var image = $('painting');
    var timer = setTimeout(resolve, 4000);
    image.onload = image.onerror = function () { clearTimeout(timer); resolve(); };
    image.src = url;
  });
}

// 获取动画：目标确认 -> 星级光效 -> 干员登场
function playReveal(result) {
  var op = result.operator;
  phase = 'intro';
  skipped = false;

  scanView.classList.remove('scanning');
  scanView.classList.add('revealing');
  setStarClass(scanView, op.star);

  // 先把登场要用的内容填好，这时还看不见
  $('op-name').textContent = op.name;
  $('op-en').textContent = op.en;
  $('op-meta').textContent = op.profession + ' · ' + (op.race || '种族不明');
  $('op-badge').textContent = result.is_new ? 'NEW' : '';
  $('stars').innerHTML = '<span>★</span>'.repeat(op.star);

  var paintingReady = preloadPainting(op.assets.painting);
  prepareVoice(op);

  setStatus('TARGET CONFIRMED', '目标确认：' + result.word);
  wait(900).then(function () {
    scanView.classList.add('stage-glow');
    // 六星多留一会儿悬念
    return wait(op.star >= 6 ? 2000 : 900);
  }).then(function () {
    return paintingReady;
  }).then(function () {
    scanView.classList.remove('stage-glow');
    scanView.classList.add('stage-show');
    playVoice();
    lightStars();
    if (tg && tg.HapticFeedback) tg.HapticFeedback.notificationOccurred('success');
    if (!result.is_new) toast('已经拥有 ' + op.name + ' 了');

    // 登场后稍等一下才允许关掉，免得跳过动画时连点直接点没了
    setTimeout(function () {
      phase = 'done';
      scanView.classList.add('can-close');
    }, 800);
  });
}

// 星星一颗一颗亮起来
function lightStars() {
  var stars = $('stars').children;
  for (var i = 0; i < stars.length; i++) {
    (function (star, delay) {
      setTimeout(function () { star.classList.add('lit'); }, delay);
    })(stars[i], 300 + i * 120);
  }
}

function onRevealTap() {
  if (phase === 'intro') {
    skipped = true;
    if (endCurrentWait) endCurrentWait();
  } else if (phase === 'done') {
    resetScan();
  }
}

// 回到取景状态
function resetScan() {
  phase = 'idle';
  stopVoice();
  scanView.classList.remove('scanning', 'revealing', 'stage-glow', 'stage-show', 'can-close');
  $('reveal').hidden = true;
  $('painting').removeAttribute('src');
  URL.revokeObjectURL($('frozen').src);
  if (!cameraStream) showCameraOff('点击开启相机');
}

// ============================== 语音 ==============================

var voice = new Audio();

// 默认语种，在图鉴页可以切换。干员没有这个语种时，用它自己列表里的第一个。
var VOICE_PREFS = [['JP', '日语'], ['CN_MANDARIN', '中文'], ['EN', '英语'], ['KR', '韩语']];
var voiceLang = localStorage.getItem('voiceLang');
if (!VOICE_PREFS.some(function (pref) { return pref[0] === voiceLang; })) {
  voiceLang = 'JP';
}

// 手机浏览器只允许在用户点击时开始播放声音。
// 语音是识别完才播的，离点击已经过了好几秒，所以按快门时先让这个播放器
// 放一小段无声的音频"解锁"，之后再换成真正的语音就能直接播了。
var SILENCE = 'data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAIA+AAACABAAZGF0YQAAAAA=';

function unlockVoice() {
  voice.onerror = null;
  voice.src = SILENCE;
  voice.play().catch(function () {});
}

// 选出这个干员该播哪个语种。op.voices 是后端给的、这个干员确实有的语种列表。
function pickVoice(op) {
  for (var i = 0; i < op.voices.length; i++) {
    if (op.voices[i].lang === voiceLang) return op.voices[i];
  }
  return op.voices[0];
}

// 把语音装进播放器，先不播。which 不传就按默认语种选。
function prepareVoice(op, which) {
  var chosen = which || pickVoice(op);
  if (!chosen) return;   // 这个干员没有语音
  voice.onerror = function () { toast(op.name + ' 的' + chosen.name + '语音加载失败'); };
  voice.src = chosen.url;
  voice.load();
}

function playVoice() {
  voice.currentTime = 0;
  voice.play().catch(function () {});
}

function stopVoice() {
  voice.onerror = null;
  voice.pause();
}

function nextVoiceLang() {
  var index = 0;
  VOICE_PREFS.forEach(function (pref, i) { if (pref[0] === voiceLang) index = i; });
  voiceLang = VOICE_PREFS[(index + 1) % VOICE_PREFS.length][0];
  localStorage.setItem('voiceLang', voiceLang);
  showVoiceLang();
}

function showVoiceLang() {
  VOICE_PREFS.forEach(function (pref) {
    if (pref[0] === voiceLang) $('voice-lang').textContent = '默认语音：' + pref[1];
  });
}

// ============================== 图鉴 ==============================

var operators = [];      // 后端返回的全部干员，带 owned 字段

// 筛选条件。每一组是一排按钮，options 里是 [按钮上的字, 对应的值]，
// valueOf 说明怎么从干员身上取出用来比较的值。要加新的筛选，在这里加一组就行。
var FILTERS = [
  {
    key: 'star', box: 'filter-star',
    options: [['6★', 6], ['5★', 5], ['4★', 4], ['3★以下', 3]],
    valueOf: function (op) { return Math.max(op.star, 3); }
  },
  {
    key: 'profession', box: 'filter-profession',
    options: ['先锋', '近卫', '重装', '狙击', '术师', '医疗', '辅助', '特种'].map(function (p) { return [p, p]; }),
    valueOf: function (op) { return op.profession; }
  },
  {
    key: 'gender', box: 'filter-gender',
    options: [['男', '男'], ['女', '女'], ['其他', '其他']],
    valueOf: function (op) { return op.gender; }
  }
];

// 排序方式。每一项是 [按钮上的字, 比较函数]，比较函数返回负数表示 a 排在 b 前面。
// 排序是稳定的：比较结果相同的干员保持后端给的顺序（星级从高到低）。
var SORTS = [
  ['已获得优先', function (a, b) { return ownedRank(a) - ownedRank(b); }],
  ['星级从高到低', function (a, b) { return b.star - a.star; }],
  ['星级从低到高', function (a, b) { return a.star - b.star; }],
  ['最近获得', function (a, b) {
    return ownedRank(a) - ownedRank(b) || obtainedAt(b) - obtainedAt(a);
  }],
  ['获得次数', function (a, b) { return obtainedCount(b) - obtainedCount(a); }]
];
var currentSort = SORTS[0][1];

// 下面三个函数给排序用，没获得的干员也能比较
function ownedRank(op) { return op.owned ? 0 : 1; }
function obtainedAt(op) { return op.owned ? new Date(op.owned.first_at).getTime() : 0; }
function obtainedCount(op) { return op.owned ? op.owned.count : 0; }

var selected = {};       // 每组当前选中的值，没选（"全部"）时没有这个键
var ownedOnly = false;
var searchText = '';

function buildFilters() {
  FILTERS.forEach(function (filter) {
    var box = $(filter.box);
    addFilterButton(box, filter, '全部', undefined);
    filter.options.forEach(function (option) {
      addFilterButton(box, filter, option[0], option[1]);
    });
    box.firstChild.classList.add('on');
  });

  var sortBox = $('sort');
  SORTS.forEach(function (sort) {
    var button = document.createElement('button');
    button.textContent = sort[0];
    button.addEventListener('click', function () {
      currentSort = sort[1];
      Array.prototype.forEach.call(sortBox.children, function (b) {
        b.classList.toggle('on', b === button);
      });
      renderGrid();
    });
    sortBox.appendChild(button);
  });
  sortBox.firstChild.classList.add('on');
}

function addFilterButton(box, filter, text, value) {
  var button = document.createElement('button');
  button.textContent = text;
  button.addEventListener('click', function () {
    if (value === undefined) {
      delete selected[filter.key];
    } else {
      selected[filter.key] = value;
    }
    Array.prototype.forEach.call(box.children, function (b) {
      b.classList.toggle('on', b === button);
    });
    renderGrid();
  });
  box.appendChild(button);
}

function matchesFilters(op) {
  if (ownedOnly && !op.owned) return false;
  if (searchText && op.name.indexOf(searchText) < 0) return false;
  return FILTERS.every(function (filter) {
    return !(filter.key in selected) || filter.valueOf(op) === selected[filter.key];
  });
}

// 今日剩余次数；有赠送的次数时在后面多显示一个 +N
function showRemaining(data) {
  $('remaining').textContent = data.remaining;
  $('bonus').textContent = data.bonus > 0 ? '+' + data.bonus : '';
}

function loadDex() {
  return api('api/dex').then(function (dex) {
    operators = dex.operators;
    showRemaining(dex);
    $('total-count').textContent = operators.length;
    $('owned-count').textContent = operators.filter(function (op) { return op.owned; }).length;
    renderGrid();
  }).catch(function (err) {
    toast(err.message);
  });
}

function renderGrid() {
  var grid = $('grid');
  grid.textContent = '';

  var shown = operators.filter(matchesFilters).sort(currentSort);
  var ownedCount = shown.filter(function (op) { return op.owned; }).length;
  $('shown-count').textContent = '符合条件 ' + shown.length + ' 个，已获得 ' + ownedCount + ' 个';

  shown.forEach(function (op) {
    grid.appendChild(op.owned ? ownedCard(op) : lockedCard(op));
  });
}

function ownedCard(op) {
  var card = document.createElement('div');
  card.className = 'card ' + starClass(op.star);

  var avatar = document.createElement('img');
  avatar.loading = 'lazy';
  avatar.src = op.assets.avatar;
  avatar.alt = '';
  card.appendChild(avatar);

  card.appendChild(cardLabel(op.name));
  card.addEventListener('click', function () { openDetail(op); });
  return card;
}

// 没获得的干员不显示头像，只显示名字；点一下提示星级、职业和种族
function lockedCard(op) {
  var card = document.createElement('div');
  card.className = 'card locked';
  card.appendChild(cardLabel(op.name));
  card.addEventListener('click', function () {
    toast(op.star + '★ ' + op.profession + ' · ' + (op.race || '种族不明'));
  });
  return card;
}

function cardLabel(text) {
  var label = document.createElement('div');
  label.className = 'label';
  label.textContent = text;
  return label;
}

function onOwnedOnly() {
  ownedOnly = !ownedOnly;
  $('owned-only').classList.toggle('on', ownedOnly);
  renderGrid();
}

function onSearch() {
  searchText = $('search').value.trim();
  renderGrid();
}

// ============================== 详情 ==============================

function openDetail(op) {
  var detail = $('detail');
  setStarClass(detail, op.star);

  $('detail-painting').src = op.assets.painting;
  $('detail-stars').textContent = '★'.repeat(op.star);
  $('detail-name').textContent = op.name;
  $('detail-en').textContent = op.en;
  $('detail-intro').textContent = op.intro;

  var facts = $('detail-facts');
  facts.textContent = '';
  addFact(facts, '职业', op.profession);
  addFact(facts, '性别', op.gender);
  addFact(facts, '种族', op.race || '不明');
  addFact(facts, '出身地', op.birthplace || '不明');

  showVoiceButtons(op);

  var when = new Date(op.owned.first_at).toLocaleString('zh-CN', { hour12: false });
  $('detail-photo').src = 'photos/' + op.owned.photo;
  $('detail-record').textContent =
    when + ' 扫到「' + op.owned.first_word + '」时获得，累计获得 ' + op.owned.count + ' 次';

  loadProfile(op);

  detail.scrollTop = 0;
  detail.hidden = false;
}

function addFact(list, name, value) {
  var dt = document.createElement('dt');
  dt.textContent = name;
  var dd = document.createElement('dd');
  dd.textContent = value;
  list.appendChild(dt);
  list.appendChild(dd);
}

// 这个干员有哪些语种，就列出哪些按钮，点哪个播哪个
function showVoiceButtons(op) {
  var box = $('detail-voices');
  box.textContent = '';
  if (op.voices.length === 0) {
    box.textContent = '这个干员没有语音';
    return;
  }
  op.voices.forEach(function (which) {
    var button = document.createElement('button');
    button.textContent = '▶ ' + which.name;
    button.addEventListener('click', function () {
      prepareVoice(op, which);
      playVoice();
    });
    box.appendChild(button);
  });
}

// 档案单独向后端要：内容多，而且哪几段能看取决于获得次数
function loadProfile(op) {
  var box = $('detail-profile');
  box.textContent = '';

  api('api/profile/' + op.id).then(function (profile) {
    profile.sections.forEach(function (section) {
      var title = document.createElement('div');
      title.className = 'panel-title';
      title.textContent = section.title;
      box.appendChild(title);

      var body = document.createElement('div');
      if (section.locked) {
        body.className = 'profile-locked';
        body.textContent = '累计获得 ' + section.need + ' 次后解锁（现在 ' + profile.count + ' 次）';
      } else {
        body.className = 'profile-text';
        body.textContent = section.text;
      }
      box.appendChild(body);
    });
  }).catch(function (err) {
    box.textContent = '档案加载失败：' + err.message;
  });
}

function closeDetail() {
  stopVoice();
  $('detail').hidden = true;
}

// ============================== 标签页和启动 ==============================

function switchView(event) {
  var button = event.target.closest('button');
  if (!button || phase === 'waiting' || phase === 'intro') return;

  var target = button.dataset.view;
  ['scan-view', 'dex-view'].forEach(function (id) { $(id).hidden = id !== target; });
  Array.prototype.forEach.call(document.querySelectorAll('.tabs button'), function (b) {
    b.classList.toggle('on', b === button);
  });

  if (target === 'dex-view') {
    if (phase === 'done') resetScan();
    loadDex();
  } else {
    // 回到扫描页：变焦回到 1 倍，相机画面要是停了就接着播
    setZoom(1);
    if (cameraStream) camera.play().catch(function () {});
  }
}

function start() {
  if (tg) {
    tg.ready();
    tg.expand();
    // 老版本的 Telegram 没有下面这些方法，没有就算了
    try {
      tg.setHeaderColor('#15171a');
      tg.setBackgroundColor('#15171a');
      tg.disableVerticalSwipes();   // 不然在图鉴里往下滑会把小程序关掉
    } catch (e) {}
  }

  $('shutter').addEventListener('click', onShutter);
  $('zoom').addEventListener('click', nextZoom);
  scanView.addEventListener('touchstart', onPinchStart, { passive: true });
  scanView.addEventListener('touchmove', onPinchMove, { passive: false });
  scanView.addEventListener('touchend', onPinchEnd);
  $('camera-start').addEventListener('click', startCamera);
  $('system-camera').addEventListener('change', onSystemPhoto);
  $('reveal').addEventListener('click', onRevealTap);
  $('owned-only').addEventListener('click', onOwnedOnly);
  $('voice-lang').addEventListener('click', nextVoiceLang);
  $('search').addEventListener('input', onSearch);
  $('detail-close').addEventListener('click', closeDetail);
  document.querySelector('.tabs').addEventListener('click', switchView);

  // 切到后台时关相机省电，回来时再打开
  document.addEventListener('visibilitychange', function () {
    if (document.hidden) {
      stopCamera();
    } else if (phase === 'idle' && !$('scan-view').hidden) {
      startCamera();
    }
  });

  buildFilters();
  showVoiceLang();
  startCamera();
  loadDex();
}

start();
