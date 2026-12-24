const icons = {
  activity:'<path d="M3 12h4l2.2-6 4 12 2.6-6H21"/>',
  server:'<rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/>',
  download:'<path d="M12 3v12M7 10l5 5 5-5M4 21h16"/>',
  upload:'<path d="M12 15V3M7 8l5-5 5 5M4 21h16"/>',
  pause:'<path d="M9 5v14M15 5v14"/>',
  play:'<path d="m8 5 11 7-11 7V5Z"/>',
  sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  moon:'<path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5 8.5 8.5 0 1 0 20.5 14.5Z"/>',
  plus:'<path d="M12 5v14M5 12h14"/>',
  minus:'<path d="M5 12h14"/>',
  fit:'<path d="M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5"/>'
};
const icon=name=>`<svg class="glyph" aria-hidden="true" viewBox="0 0 24 24">${icons[name]}</svg>`;

const root = document.querySelector('main');
const $ = id => document.getElementById(id);
const preview = location.pathname.startsWith('/status-preview/');
const slug = location.pathname.split('/').pop();
const endpoint = preview ? `/api/status-pages/${slug}/preview` : `/api/public/status/${slug}`;
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
let paused = reduced.matches;
let language, snapshot, period, sequence = 0, timer, request;
const t = (fa, en) => language === 'en' ? en : fa;
const text = s => s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
const level = {light:1, normal:2, busy:3};
const labels = () => ({
  up:t('در دسترس','Available'), down:t('اختلال','Disrupted'), stopped:t('متوقف','Paused'),
  unknown:t('بدون داده','No data'), idle:t('بدون ترافیک','Idle'), light:t('خلوت','Light'),
  normal:t('معمولی','Normal'), busy:t('شلوغ','Busy'), mixed:t('اختلال مقطعی','Intermittent')
});

function control(button, name, label) {
  button.innerHTML = icon(name);
  button.title = label;
  button.setAttribute('aria-label', label);
}
function theme() {
  const dark = document.documentElement.classList.contains('dark');
  control($('theme'), dark ? 'sun' : 'moon', dark ? t('حالت روشن','Light mode') : t('حالت تیره','Dark mode'));
}
document.documentElement.classList.toggle('dark', matchMedia('(prefers-color-scheme: dark)').matches);
$('theme').onclick = () => { document.documentElement.classList.toggle('dark'); theme(); };
theme();

function motion() {
  const paths = $('paths');
  if (!paths) return;
  if (paused || document.hidden) paths.pauseAnimations();
  else paths.unpauseAnimations();
  control($('motion'), paused ? 'play' : 'pause', paused ? t('ادامهٔ حرکت','Resume motion') : t('توقف حرکت','Pause motion'));
}
reduced.onchange = () => { paused = reduced.matches; motion(); };

let mapState = {x:0,y:0,s:1};
let mapObserver;
const MIN_ZOOM = 1, MAX_ZOOM = 2.8;
function stopMap() {
  mapObserver?.disconnect();
  mapObserver = null;
}

function draw() {
  const paths = $('paths');
  const canvas = root.querySelector('[data-map-canvas]');
  if (!paths || !canvas) return;
  const scale = mapState.s || 1;
  const box = canvas.getBoundingClientRect();
  const measure = el => {
    const r = el.getBoundingClientRect();
    return {left:(r.left-box.left)/scale, right:(r.right-box.left)/scale, top:(r.top-box.top)/scale, height:r.height/scale};
  };
  const rtl = document.dir === 'rtl';
  let svg = '';
  function connect(from, to) {
    const a = measure(from), b = measure(to);
    const x = rtl ? a.left : a.right, y = a.top + a.height/2;
    const X = rtl ? b.right : b.left, Y = b.top + b.height/2;
    const mid = (x+X)/2;
    const d = `M${x} ${y} C${mid} ${y} ${mid} ${Y} ${X} ${Y}`;
    const speed = level[to.dataset.traffic] || 0;
    svg += `<path d="${d}" fill="none" stroke="var(--wire)" stroke-width="${speed===3?2.3:1.6}"/>`;
    if (!speed) return;
    const count = Math.max(1, Math.round(Math.abs(x-X)/[0,105,54,30][speed]));
    const dur = Math.max(.5,Math.hypot(x-X,y-Y)/[0,32,55,80][speed]);
    for (let i=0;i<count;i++) {
      svg += `<circle r="${speed===3?3.2:2.6}" fill="var(--blue)"><animateMotion path="${d}" calcMode="paced" dur="${dur}s" begin="-${dur*(i+.35)/count}s" repeatCount="indefinite"/></circle>`;
    }
  }
  for (const row of root.querySelectorAll('.route')) {
    const [first, last] = row.querySelectorAll('.agent');
    for (const service of row.querySelectorAll('[data-service]')) connect(service,first);
    if (last) connect(first,last);
  }
  paths.innerHTML = svg;
  motion();
}

function initMap() {
  const map = root.querySelector('[data-map]');
  if (!map) return;
  const stage = map.querySelector('[data-map-stage]');
  const canvas = map.querySelector('[data-map-canvas]');
  const status = map.querySelector('[data-map-status]');
  mapState = {x:0,y:0,s:1};
  const pointers = new Map();
  let drag = null, pinch = null, lastZoomText = '';
  const clamp = () => {
    const vw = stage.clientWidth, vh = stage.clientHeight;
    const sw = canvas.offsetWidth * mapState.s, sh = canvas.offsetHeight * mapState.s;
    mapState.x = sw <= vw ? (vw - sw) / 2 : Math.min(0, Math.max(vw - sw, mapState.x));
    mapState.y = sh <= vh ? (vh - sh) / 2 : Math.min(0, Math.max(vh - sh, mapState.y));
  };
  const apply = animate => {
    clamp();
    canvas.classList.toggle('is-animating', !!animate && !reduced.matches);
    canvas.style.transform = `translate3d(${mapState.x}px,${mapState.y}px,0) scale(${mapState.s})`;
    map.classList.toggle('is-zoomed', mapState.s > 1.001);
    const zoomText = `${Math.round(mapState.s * 100)}%`;
    if (status && zoomText !== lastZoomText) {
      lastZoomText = zoomText;
      status.textContent = zoomText;
    }
  };
  const zoomAt = (next, cx, cy, animate) => {
    const s = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next));
    if (Math.abs(s - mapState.s) < 0.0005) return;
    const rect = stage.getBoundingClientRect();
    const px = cx == null ? rect.width / 2 : cx - rect.left;
    const py = cy == null ? rect.height / 2 : cy - rect.top;
    const ratio = s / mapState.s;
    mapState = {s, x: px - (px - mapState.x) * ratio, y: py - (py - mapState.y) * ratio};
    apply(animate);
  };
  const reset = animate => {
    mapState = {x:0,y:0,s:1};
    apply(animate);
  };
  const localPoint = (clientX, clientY) => {
    const rect = stage.getBoundingClientRect();
    return {x: clientX - rect.left, y: clientY - rect.top};
  };

  map.addEventListener('click', e => {
    const btn = e.target.closest('[data-map-action]');
    if (!btn) return;
    const action = btn.dataset.mapAction;
    if (action === 'in') zoomAt(mapState.s * 1.3, null, null, true);
    else if (action === 'out') zoomAt(mapState.s / 1.3, null, null, true);
    else reset(true);
  });
  map.addEventListener('keydown', e => {
    if (e.target.closest('button') || e.altKey || e.ctrlKey || e.metaKey) return;
    const pan = 48;
    let handled = true;
    switch (e.key) {
      case 'ArrowLeft': mapState.x += pan; apply(true); break;
      case 'ArrowRight': mapState.x -= pan; apply(true); break;
      case 'ArrowUp': mapState.y += pan; apply(true); break;
      case 'ArrowDown': mapState.y -= pan; apply(true); break;
      case '+': case '=': zoomAt(mapState.s * 1.3, null, null, true); break;
      case '-': case '_': zoomAt(mapState.s / 1.3, null, null, true); break;
      case '0': case 'Home': reset(true); break;
      default: handled = false;
    }
    if (handled) e.preventDefault();
  });
  stage.addEventListener('wheel', e => {
    if (!e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
    const unit = e.deltaMode === 1 ? 0.045 : e.deltaMode === 2 ? 0.5 : 0.0017;
    const next = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, mapState.s * Math.exp(-e.deltaY * unit)));
    if (Math.abs(next - mapState.s) < 0.0005) return;
    e.preventDefault();
    zoomAt(next, e.clientX, e.clientY, false);
  }, {passive:false});
  stage.addEventListener('pointerdown', e => {
    if (e.pointerType === 'mouse' && e.button !== 0) return;
    e.preventDefault();
    stage.setPointerCapture(e.pointerId);
    pointers.set(e.pointerId, {x:e.clientX, y:e.clientY});
    map.classList.add('is-dragging');
    map.focus({preventScroll:true});
    canvas.classList.remove('is-animating');
    if (pointers.size === 1) {
      drag = {x:e.clientX, y:e.clientY, ox:mapState.x, oy:mapState.y};
      pinch = null;
    } else if (pointers.size === 2) {
      drag = null;
      const [a,b] = [...pointers.values()];
      const p = localPoint((a.x+b.x)/2, (a.y+b.y)/2);
      pinch = {d:Math.max(1, Math.hypot(a.x-b.x, a.y-b.y)), s:mapState.s, x:mapState.x, y:mapState.y, mx:p.x, my:p.y};
    }
  });
  stage.addEventListener('pointermove', e => {
    if (!pointers.has(e.pointerId)) return;
    pointers.set(e.pointerId, {x:e.clientX, y:e.clientY});
    if (pointers.size === 2 && pinch) {
      const [a,b] = [...pointers.values()];
      const dist = Math.max(1, Math.hypot(a.x-b.x, a.y-b.y));
      const s = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, pinch.s * dist / pinch.d));
      const ratio = s / pinch.s;
      const p = localPoint((a.x+b.x)/2, (a.y+b.y)/2);
      mapState = {s, x:p.x - (pinch.mx - pinch.x) * ratio, y:p.y - (pinch.my - pinch.y) * ratio};
      apply(false);
      return;
    }
    if (drag) {
      mapState = {...mapState, x:drag.ox + e.clientX - drag.x, y:drag.oy + e.clientY - drag.y};
      apply(false);
    }
  });
  const endPointer = e => {
    if (!pointers.has(e.pointerId)) return;
    pointers.delete(e.pointerId);
    if (pointers.size < 2) pinch = null;
    if (pointers.size === 1) {
      const p = [...pointers.values()][0];
      drag = {x:p.x, y:p.y, ox:mapState.x, oy:mapState.y};
    } else if (!pointers.size) {
      drag = null;
      map.classList.remove('is-dragging');
    }
  };
  stage.addEventListener('pointerup', endPointer);
  stage.addEventListener('pointercancel', endPointer);
  stage.addEventListener('lostpointercapture', endPointer);

  mapObserver?.disconnect();
  mapObserver = new ResizeObserver(() => { apply(false); draw(); });
  mapObserver.observe(stage);
  apply(false);
  draw();
}

function node(n, kind, color, destinationIndex) {
  if (!n) return `<span class="direct">${t('مستقیم','Direct')}</span>`;
  const states = labels();
  const state = ['light','normal','busy','unknown'].includes(n.traffic) ? n.traffic : '';
  const traffic = state ? states[state] : '';
  const meter = [1,2,3].map(i=>`<i class="${(level[state] || 0)>=i?'on':''}"></i>`).join('');
  const showRates = destinationIndex != null;
  const label = text(n.label);
  const showLevel = traffic && !n.hide_label;
  return `<div class="node agent ${kind || ''} ${state}${showRates?' has-rates':''}"${categoryBorder(color)} data-traffic="${state}"><div><strong title="${label}">${label}</strong>
    ${showLevel?`<small class="level"><span class="meter" aria-hidden="true">${meter}</span><span title="${traffic}">${traffic}</span></small>`:''}
    ${showRates?`<div class="destination-traffic rate-pair" data-destination-index="${destinationIndex}">${ratePair(true)}</div>`:''}
    </div>${icon('server')}</div>`;
}

function ratePair(compact) {
  return [['rx','download',t('دریافت','Download')],['tx','upload',t('ارسال','Upload')]].map(([direction,glyph,label])=>`
    <div class="rate ${direction}">${icon(glyph)}<div>
      <span class="${compact?'sr':'rate-caption'}">${label}</span><bdi data-rate="${direction}"></bdi>
    </div></div>`).join('');
}

function updateBandwidth(data) {
  const number = new Intl.NumberFormat(t('fa','en'), {maximumFractionDigits:1});
  const format = bytes => {
    if (bytes == null) return '—';
    const units = ['b/s','kb/s','Mb/s','Gb/s','Tb/s','Pb/s','Eb/s','Zb/s'];
    let bits = bytes*8;
    let unit = 0;
    while (bits>=1000 && unit<units.length-1) {
      bits/=1000;
      unit++;
    }
    return `${number.format(bits)} ${units[unit]}`;
  };
  const write = (container,rates) => {
    for (const direction of ['rx','tx']) {
      const value = container.querySelector(`[data-rate="${direction}"]`);
      const formatted = format(rates?.[`${direction}_bps`]);
      value.textContent = formatted;
      value.title = formatted;
    }
  };
  const total = root.querySelector('.traffic-total');
  if (total) {
    write(total,data.bandwidth.rates);
    total.querySelector('.traffic-note').textContent = data.bandwidth.rates
      ? data.bandwidth.partial ? t('جمع گزارش‌های در دسترس','Total from available reports') : ''
      : t('فعلاً داده‌ای در دسترس نیست','No recent data');
  }
  for (const el of root.querySelectorAll('[data-destination-index]')) {
    write(el,data.items[el.dataset.destinationIndex].destination_rates);
  }
}
function service(item) {
  const state = labels()[item.state] || labels().unknown;
  const label = text(item.label);
  const latency = item.latency_ms == null ? '—' : `${item.latency_ms} ms`;
  const tags = tagsMarkup(item.tags);
  const meta = tags || item.state !== 'up';
  return `<div data-service class="node service-card ${item.state==='down'?'failure':item.state}"${categoryBorder(item.color)}>
    <div class="service-head"><i class="dot" title="${state}"></i><strong title="${label}">${label}</strong>
    ${item.show_latency ? `<bdi class="service-latency" title="${t('تأخیر آخرین تست','Latest check latency')}: ${latency}">${latency}</bdi>` : ''}</div>
    ${meta ? `<div class="service-meta">${tags}<small class="${item.state==='up'?'sr':''}">${state}</small></div>` : `<small class="sr">${state}</small>`}
    </div>`;
}
function categoryBorder(color) {
  return /^#[0-9a-f]{6}$/i.test(color) ? ` style="--category:${color}"` : '';
}
function tagsMarkup(tags) {
  return tags?.length ? `<div class="category">${tags.map(tag=>`<span>${text(tag)}</span>`).join('')}</div>` : '';
}
function grouped(items, render) {
  const groups = new Map([['',[]]]);
  for (const item of items) {
    const name = item.group || '';
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(item);
  }
  return Array.from(groups, ([name, rows]) => {
    return `${name ? `<h3 class="category-heading">${text(name)}</h3>` : ''}${render(rows)}`;
  }).join('');
}
function mapRows(items, destinationIndex) {
  const rows = [];
  for (const item of items) {
    const key = JSON.stringify([item.via,item.destination]);
    if (rows.at(-1)?.key !== key) rows.push({key,item,services:[]});
    rows.at(-1).services.push(service(item));
  }
  return rows.map(({item,services}) => `
    <div class="row route"><div class="sources">${services.join('')}</div>${node(item.via,'via',item.color)}${node(item.destination,'destination',item.color,destinationIndex(item))}</div>`).join('');
}
function historyRow(row, timeRange) {
  const names = labels();
  const percent = row.percent == null ? '—' : `${Number(row.percent.toFixed(2))}%`;
  const bars = row.bars.map((b,i)=>`<i class="${b==='unknown'?'missing':b==='mixed'?'issue':b}"
    title="${text(timeRange(i))} · ${names[b]}"></i>`).join('');
  const isNode = row.kind === 'node';
  return `<div class="record"${categoryBorder(row.color)}>
    <div class="history-identity">
      <span class="history-icon">${icon(isNode?'server':'activity')}</span>
      <div><strong>${text(row.label)}</strong><small>${isNode?t('نود','Node'):t('سرویس','Service')}</small>${tagsMarkup(row.tags)}</div>
    </div>
    <div class="ticks" aria-hidden="true">${bars}</div><div class="value"><bdi>${percent}</bdi></div></div>`;
}
function duration(h) {
  return h>24 && h%24===0 ? `${h/24} ${t('روز','days')}` : `${h} ${t('ساعت',h===1?'hour':'hours')}`;
}
function renderStatus(root, data) {
  const {title,items,summary,hours,history} = data;
  const date = new Intl.DateTimeFormat(t('fa','en'), {month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'});
  const step = data.period*3600000/(history[0]?.bars.length || 1);
  const start = (data.history_end-data.period*3600)*1000;
  const timeRange = i => Number.isFinite(start) ? date.formatRange(start+i*step,start+(i+1)*step) : '';
  document.title = `${title} · Pulse`;
  document.documentElement.lang = language;
  document.dir = t('rtl','ltr');
  $('language').textContent = t('English','فارسی');
  $('preview').textContent = preview ? t('پیش‌نمایش','Preview') : '';
  theme();
  const routes = items.filter(item=>item.destination);
  const plain = items.filter(item=>!item.destination);
  const status = ['up','down','stopped','unknown'].filter(k=>summary[k]).map(k=>`${summary[k]} ${labels()[k]}`);
  if (summary.unavailable_nodes) status.push(`${summary.unavailable_nodes} ${t('نود بدون گزارش','nodes without reports')}`);
  const focused = document.activeElement;
  stopMap();
  root.innerHTML = `<div class="flex summary"><h1>${text(title)}</h1>
    ${status.length?`<p class="state ${summary.up!==items.length || summary.unavailable_nodes?'warn':''}"><i></i>${status.join(' · ')}</p>`:''}</div>
    ${data.bandwidth ? `<section class="panel traffic-total">
      <div class="traffic-heading"><h2>${t('ترافیک کل','Total traffic')}</h2><span class="traffic-live">${t('لحظه‌ای','Live')}</span>
        <p class="traffic-note"></p></div>
      <div class="rate-pair">${ratePair(false)}</div>
    </section>`:''}
    ${routes.length ? `<section class="panel">
      <div class="flex bar"><h2>${icon('activity')}${t('ترافیک شبکه','Network traffic')}</h2><button id="motion" class="square"></button></div>
      <div class="map" data-map tabindex="0" role="group" aria-label="${t('نقشهٔ ترافیک. برای جابه‌جایی بکشید یا از کلیدهای جهت‌دار و برای بزرگ‌نمایی از + و − استفاده کنید.','Traffic map. Drag or use arrow keys to pan, and plus or minus to zoom.')}">
        <div class="map-stage" data-map-stage>
          <div class="map-canvas" data-map-canvas>
            <svg id="paths" aria-hidden="true"></svg>
            <div class="row labels"><span>${t('سیستم کاربر','User device')}</span><span>${t('مسیر','Route')}</span><span>${t('مقصد','Destination')}</span></div>
            ${grouped(routes,rows=>mapRows(rows,item=>data.show_destination_rates?items.indexOf(item):null))}
          </div>
        </div>
        <div class="map-controls" role="group" aria-label="${t('کنترل‌های نقشه','Map controls')}">
          <button type="button" data-map-action="in" aria-label="${t('بزرگ‌نمایی نقشه','Zoom map in')}" title="${t('بزرگ‌نمایی','Zoom in')}">${icon('plus')}</button>
          <button type="button" data-map-action="out" aria-label="${t('کوچک‌نمایی نقشه','Zoom map out')}" title="${t('کوچک‌نمایی','Zoom out')}">${icon('minus')}</button>
          <button type="button" data-map-action="reset" aria-label="${t('بازنشانی نمای نقشه','Reset map view')}" title="${t('بازنشانی نما','Reset view')}">${icon('fit')}</button>
        </div>
        <span class="sr" data-map-status role="status" aria-live="polite"></span>
      </div>
      <p class="note">${t('نقطه‌های بیشتر و سریع‌تر یعنی ترافیک بیشتر روی نود.','More dots moving faster indicate higher traffic on that node.')}</p>
    </section>`:''}
    ${plain.length ? `<section class="panel"><div class="bar"><h2>${t('سرویس‌ها','Services')}</h2></div>
      <div class="plain">${grouped(plain,rows=>rows.map(service).join(''))}</div></section>`:''}
    ${items.some(s=>s.latency_ms!=null)?`<p class="note">${t('زمان کنار هر سرویس، تأخیری است که پالس در آخرین تست اندازه گرفته است.','Latency is measured by Pulse during its latest check.')}</p>`:''}
    ${history.length ? `<section class="panel"><div class="bar flex"><h2>${t('سابقهٔ دسترسی','Availability history')}</h2>
      <div class="segment">${hours.map(h=>`<button data-period="${h}" aria-pressed="${h===data.period}">${duration(h)}</button>`).join('')}</div></div>
      <div class="history">${grouped(history,rows=>rows.map(row=>historyRow(row,timeRange)).join(''))}</div>
      <div class="note legend"><span><i class="key"></i>${labels().up}</span><span><i class="key error"></i>${labels().mixed}</span><span><i class="key down"></i>${labels().down}</span><span><i class="key gap"></i>${labels().unknown}</span></div>
    </section>`:''}
    ${!items.length && !history.length && !data.bandwidth?`<p>${t('موردی انتخاب نشده است.','No items selected.')}</p>`:''}`;
  updateBandwidth(data);
  if (routes.length) {
    $('motion').onclick = () => { paused = !paused; motion(); };
    initMap();
  }
  for (const button of root.querySelectorAll('[data-period]')) {
    button.onclick = () => { period = Number(button.dataset.period); refresh(); };
    if (focused.dataset.period===button.dataset.period) button.focus({preventScroll:true});
  }
  if (focused.id==='motion') $('motion')?.focus({preventScroll:true});
}

function clearStatus(message) {
  stopMap();
  snapshot = null;
  document.title = 'Pulse';
  root.replaceChildren(document.createElement('p'));
  root.firstChild.textContent = message;
}
async function refresh() {
  clearTimeout(timer);
  const current = ++sequence;
  request?.abort();
  if (document.hidden) return;
  request = new AbortController();
  const pending = request;
  const timeout = setTimeout(()=>pending.abort(),10000);
  try {
    const response = await fetch(endpoint+(period?`?hours=${period}`:''), {
      cache:'no-store', credentials:preview?'same-origin':'omit', signal:request.signal
    });
    if (current!==sequence) return;
    if (response.status===404 || response.status===401) {
      clearStatus(t('صفحه در دسترس نیست.','Page unavailable.'));
      return;
    }
    if (response.status===400) period = null;
    if (!response.ok) throw new Error();
    const {data} = await response.json();
    if (current!==sequence) return;
    language ??= data.language;
    // Numeric updates should not rebuild the animated routes or reset focus.
    const structure = (key,value) => ['rates','destination_rates','partial'].includes(key) ? undefined : value;
    if (JSON.stringify(snapshot,structure)!==JSON.stringify(data,structure)) renderStatus(root,data);
    else updateBandwidth(data);
    snapshot = data;
  } catch {
    if (current!==sequence) return;
    clearStatus(t('دریافت وضعیت ناموفق بود. تلاش دوباره…','Unable to load status. Retrying…'));
  } finally {
    clearTimeout(timeout);
  }
  timer = setTimeout(refresh,5000);
}
$('language').onclick = () => {
  language = t('en','fa');
  if (snapshot) renderStatus(root,snapshot);
};
document.addEventListener('visibilitychange',()=>{motion();refresh();});
window.addEventListener('pagehide',()=>{++sequence;request?.abort();clearTimeout(timer);clearStatus('…');});
window.addEventListener('pageshow',e=>{if(e.persisted) refresh();});
refresh();
