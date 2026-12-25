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
  fit:'<path d="M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5"/>',
  chevron:'<path d="m6 9 6 6 6-6"/>'
};
const icon=name=>`<svg class="glyph" aria-hidden="true" viewBox="0 0 24 24">${icons[name]}</svg>`;

const root = document.querySelector('main');
const $ = id => document.getElementById(id);
const preview = location.pathname.startsWith('/status-preview/');
const slug = location.pathname.split('/').pop();
const endpoint = preview ? `/api/status-pages/${slug}/preview` : `/api/public/status/${slug}`;
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
let paused = reduced.matches;
let language, snapshot, period, sequence = 0, timer, request, lastShell;
const t = (fa, en) => language === 'en' ? en : fa;
const text = s => String(s ?? '').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
const level = {light:1, normal:2, busy:3};
const labels = () => ({
  up:t('در دسترس','Available'), down:t('اختلال','Disrupted'), stopped:t('متوقف','Paused'),
  unknown:t('بدون داده','No data'), idle:t('بدون ترافیک','Idle'), light:t('خلوت','Light'),
  normal:t('معمولی','Normal'), busy:t('شلوغ','Busy'), mixed:t('اختلال مقطعی','Intermittent')
});

function control(button, name, label) {
  if (!button) return;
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

const MIN_ZOOM = 1, MAX_ZOOM = 2.8;
let mapState = {x:0,y:0,s:1};
let mapRuntime = null;
const collapsed = new Set();

function motion() {
  const button = $('motion');
  if (button && button.dataset.paused !== String(paused)) {
    button.dataset.paused = String(paused);
    control(button, paused ? 'play' : 'pause', paused ? t('ادامهٔ حرکت','Resume motion') : t('توقف حرکت','Pause motion'));
  }
  const rt = mapRuntime;
  if (!rt) return;
  if (paused || document.hidden || collapsed.has('map')) stopLoop(rt);
  else startLoop(rt);
}
reduced.onchange = () => { paused = reduced.matches; motion(); };

function stopLoop(rt) {
  if (rt.raf) cancelAnimationFrame(rt.raf);
  rt.raf = 0;
  rt.lastTs = 0;
}
function startLoop(rt) {
  if (!rt || rt.raf || paused || document.hidden) return;
  rt.lastTs = 0;
  const frame = ts => {
    if (mapRuntime !== rt || paused || document.hidden) { rt.raf = 0; return; }
    if (!rt.lastTs) rt.lastTs = ts;
    const dt = Math.min(.05, Math.max(0, (ts - rt.lastTs) / 1000));
    rt.lastTs = ts;
    stepDots(rt, dt);
    rt.raf = requestAnimationFrame(frame);
  };
  rt.raf = requestAnimationFrame(frame);
}
function stopMap() {
  const rt = mapRuntime;
  mapRuntime = null;
  if (!rt) return;
  stopLoop(rt);
  rt.observer?.disconnect();
  if (rt.wheelTimer) clearTimeout(rt.wheelTimer);
  if (rt.dwellTimer) clearTimeout(rt.dwellTimer);
  if (rt.touchPress) clearTimeout(rt.touchPress.timer);
}

function categoryBorder(color) {
  return /^#[0-9a-f]{6}$/i.test(color) ? ` style="--category:${color}"` : '';
}
function tagsMarkup(tags) {
  return tags?.length ? `<div class="category">${tags.map(tag=>`<span>${text(tag)}</span>`).join('')}</div>` : '';
}
function service(item, nodeKey, showRoute=false) {
  const state = labels()[item.state] || labels().unknown;
  const label = text(item.label);
  const latency = item.latency_ms == null ? '—' : `${item.latency_ms} ms`;
  const tags = tagsMarkup(item.tags);
  const arrow = language === 'en' ? ' → ' : ' ← ';
  const route = showRoute && item.destination
    ? `<span class="service-route">${item.via ? `${text(item.via.label)}${arrow}` : ''}${text(item.destination.label)}</span>`
    : '';
  const meta = tags || route || (!nodeKey && item.state !== 'up');
  const attrs = nodeKey ? ` data-node="${text(nodeKey)}" data-kind="source" tabindex="0"` : '';
  return `<div${attrs} data-service class="node service-card ${item.state==='down'?'failure':item.state}"${categoryBorder(item.color)}>
    <div class="service-head"><i class="dot" title="${state}"></i><strong title="${label}">${label}</strong>
    ${item.show_latency ? `<bdi class="service-latency" title="${t('تأخیر آخرین تست','Latest check latency')}: ${latency}">${latency}</bdi>` : ''}</div>
    ${meta ? `<div class="service-meta">${tags}${route}<small class="${nodeKey || item.state==='up'?'sr':''}">${state}</small></div>` : `<small class="sr">${state}</small>`}
    </div>`;
}
function ratePair(compact) {
  return [['rx','download',t('دریافت','Download')],['tx','upload',t('ارسال','Upload')]].map(([direction,glyph,label])=>`
    <div class="rate ${direction}">${icon(glyph)}<div>
      <span class="${compact?'sr':'rate-caption'}">${label}</span><bdi data-rate="${direction}"></bdi>
    </div></div>`).join('');
}
function node(n, kind, color, destinationIndex, nodeKey) {
  if (!n) return `<span class="direct">${t('مستقیم','Direct')}</span>`;
  const states = labels();
  const state = ['light','normal','busy','unknown','idle'].includes(n.traffic) ? n.traffic : 'unknown';
  const traffic = state ? states[state] : '';
  const meter = [1,2,3].map(i=>`<i class="${(level[state] || 0)>=i?'on':''}"></i>`).join('');
  const showRates = destinationIndex != null;
  const label = text(n.label);
  const showLevel = traffic && !n.hide_label;
  return `<div class="node agent ${kind || ''} ${state}${showRates?' has-rates':''}"${categoryBorder(color)} data-node="${text(nodeKey || '')}" data-kind="${kind || ''}" data-traffic="${state}"${nodeKey?' tabindex="0"':''}><div><strong title="${label}">${label}</strong>
    <small class="level${showLevel?'':' level-hidden'}"><span class="meter" aria-hidden="true">${meter}</span><span title="${showLevel?traffic:''}">${showLevel?traffic:''}</span></small>
    ${showRates?`<div class="destination-traffic rate-pair" data-destination-index="${destinationIndex}">${ratePair(true)}</div>`:''}
    </div>${icon('server')}</div>`;
}
function updateBandwidth(data) {
  if (!data.bandwidth && !data.show_destination_rates) return;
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
      if (!value) continue;
      const formatted = format(rates?.[`${direction}_bps`]);
      if (value.textContent !== formatted) value.textContent = formatted;
      if (value.title !== formatted) value.title = formatted;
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
    const item = data.items[Number(el.dataset.destinationIndex)];
    write(el, item?.destination_rates);
  }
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

// ---- Connection graph ----
const svgNS = 'http://www.w3.org/2000/svg';
const DOT_SPACING = [0,108,60,36];
const DOT_SPEED = [0,155,245,360];
const DOT_MIN_TRAVEL = [0,.65,.46,.32];
const DOT_TRAVEL = [0,2.4,1.55,1];
const DOT_MAX = 16;

function graphModel(data) {
  const sources = new Map(), vias = new Map(), dests = new Map(), edges = new Map(), paths = new Map();
  (data.items || []).forEach((item, index) => {
    const sk = `s|${index}|${item.key ?? item.label}`;
    const off = item.state === 'down' && !!item.incident;
    const path = {via:null, dest:null, edges:[]};
    sources.set(sk, {nodeKey:sk, item, off});
    paths.set(sk, path);
    if (!item.destination) return;
    let vk = null;
    if (item.via) {
      vk = item.via.key != null ? `v|${item.via.key}` : `v|${item.via.label}`;
      if (!vias.has(vk)) vias.set(vk, {nodeKey:vk, node:item.via, color:item.via.color});
    }
    const dk = item.destination.key != null ? `d|${item.destination.key}` : `d|${item.destination.label}`;
    if (!dests.has(dk)) dests.set(dk, {nodeKey:dk, node:item.destination, color:item.destination.color, ratesIndex:data.show_destination_rates ? index : null});
    path.via = vk;
    path.dest = dk;
    const add = (from, to, traffic) => {
      const key = `${from}>${to}`;
      const prev = edges.get(key);
      if (prev) {
        prev.traffic = traffic || prev.traffic;
        prev.off = prev.off && off;
        prev.paths.push(sk);
      } else {
        edges.set(key, {key, from, to, traffic: traffic || 'unknown', off, paths:[sk]});
      }
      path.edges.push(key);
    };
    if (vk) {
      add(sk, vk, item.via.traffic);
      add(vk, dk, item.tunnel_traffic || item.destination.traffic);
    } else {
      add(sk, dk, item.direct_traffic || item.destination.traffic);
    }
  });
  const incident = new Map();
  for (const edge of edges.values()) {
    for (const key of [edge.from, edge.to]) {
      if (!incident.has(key)) incident.set(key, []);
      incident.get(key).push(edge);
    }
  }
  for (const group of [vias, dests]) {
    for (const [key, entry] of group) {
      const list = incident.get(key) || [];
      entry.off = list.length > 0 && list.every(edge => edge.off);
    }
  }
  return {sources, vias, dests, edges, paths};
}
function graphHTML(model) {
  const groups = new Map([['',[]]]);
  for (const source of model.sources.values()) {
    const name = source.item.group || '';
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(source);
  }
  const sourceHTML = Array.from(groups, ([name, rows]) =>
    `${name ? `<h3 class="category-heading">${text(name)}</h3>` : ''}${rows.map(source => service(source.item, source.nodeKey)).join('')}`).join('');
  const viaHTML = Array.from(model.vias.values(), v => node(v.node, 'via', v.color, null, v.nodeKey)).join('');
  const destHTML = Array.from(model.dests.values(), d => node(d.node, 'destination', d.color, d.ratesIndex, d.nodeKey)).join('');
  return `<div class="graph-col sources" data-col="sources">${sourceHTML}</div>
    <div class="graph-col vias" data-col="vias">${viaHTML}</div>
    <div class="graph-col destinations" data-col="destinations">${destHTML}</div>`;
}
function createEdge(rt, edge) {
  const g = document.createElementNS(svgNS, 'g');
  g.setAttribute('data-edge', edge.key);
  const path = document.createElementNS(svgNS, 'path');
  path.setAttribute('fill', 'none');
  path.setAttribute('stroke', 'var(--wire)');
  path.setAttribute('stroke-width', '1.6');
  g.appendChild(path);
  rt.paths.appendChild(g);
  return {key:edge.key, from:edge.from, to:edge.to, g, path, geom:null, traffic:'unknown', off:false, speed:0, targetSpeed:0, visualSpeed:0, dots:[], isNew:true};
}
function pointAt(g, phase) {
  const pos = phase * (g.points.length - 1);
  const i = Math.floor(pos), a = g.points[i], b = g.points[i+1] || a;
  return {x:a.x+(b.x-a.x)*(pos-i), y:a.y+(b.y-a.y)*(pos-i)};
}
function desiredDots(e) {
  if (!e.speed || !e.geom) return 0;
  return Math.max(1, Math.min(DOT_MAX, Math.round(e.geom.len / DOT_SPACING[e.speed])));
}
function addDot(e, wait, phase = 0, visible = false) {
  const circle = document.createElementNS(svgNS, 'circle');
  circle.setAttribute('class', 'particle');
  circle.setAttribute('r', e.speed === 3 ? '3.2' : '2.6');
  circle.setAttribute('fill', 'var(--blue)');
  const start = pointAt(e.geom, phase);
  circle.setAttribute('cx', start.x.toFixed(2));
  circle.setAttribute('cy', start.y.toFixed(2));
  const still = paused || reduced.matches || document.hidden;
  circle.style.opacity = (visible || still) && wait <= 0 ? '1' : '0';
  e.g.appendChild(circle);
  if (!still && !visible && wait <= 0) requestAnimationFrame(() => { if (circle.isConnected) circle.style.opacity = '1'; });
  return {el:circle, phase, wait, visible, retire:false, retireTtl:0};
}
function syncEdgeDots(e) {
  const want = desiredDots(e);
  const active = e.dots.filter(d => !d.retire);
  if (e.isNew) {
    e.isNew = false;
    if (!e.geom) return;
    for (let i = active.length; i < want; i++) {
      e.dots.push(addDot(e, 0, (i + .35) / want, true));
    }
  } else if (active.length < want && e.geom) {
    const add = want - active.length;
    const total = active.length + add;
    for (let i = 0; i < add; i++) {
      const still = paused || reduced.matches || document.hidden;
      const phase = still ? (active.length + i + .35) / total : 0;
      const wait = still || add === 1 ? 0 : (i / add) * .28;
      e.dots.push(addDot(e, wait, phase));
    }
  } else if (active.length > want) {
    let count = active.length;
    for (let i = e.dots.length - 1; i >= 0 && count > want; i--) {
      const d = e.dots[i];
      if (d.retire) continue;
      if (d.wait > 0 || paused || document.hidden) {
        d.el.remove();
        e.dots.splice(i, 1);
      } else {
        d.retire = true;
        d.retireTtl = .22;
        d.el.style.opacity = '0';
      }
      count--;
    }
  }
  const r = e.speed === 3 ? '3.2' : '2.6';
  for (const d of e.dots) {
    if (d.el.getAttribute('r') !== r) d.el.setAttribute('r', r);
    if (!d.retire && d.visible && d.wait <= 0 && d.el.style.opacity !== '1') d.el.style.opacity = '1';
  }
}
function applyGraphFocus(rt) {
  const model = rt.model;
  if (!model) return;
  const key = rt.focusKey || null;
  const focusNodes = new Set(), focusEdges = new Set();
  if (key) {
    const source = model.sources.get(key), via = model.vias.get(key), dest = model.dests.get(key);
    const ownOff = source ? source.off : (via ? via.off : dest?.off);
    if (!ownOff) {
      for (const [sk, path] of model.paths) {
        const src = model.sources.get(sk);
        if (!src || src.off) continue;
        const match = source ? sk === key : via ? path.via === key : path.dest === key;
        if (!match) continue;
        focusNodes.add(sk);
        if (path.via) focusNodes.add(path.via);
        if (path.dest) focusNodes.add(path.dest);
        for (const ek of path.edges) if (!model.edges.get(ek)?.off) focusEdges.add(ek);
      }
      if (source && !focusNodes.size) focusNodes.add(key);
    }
  }
  const active = !!key && focusNodes.size > 0;
  rt.graph.classList.toggle('has-focus', active);
  rt.paths.classList.toggle('has-focus', active);
  for (const [nodeKey, el] of rt.nodeEls) {
    const source = model.sources.get(nodeKey), via = model.vias.get(nodeKey), dest = model.dests.get(nodeKey);
    const off = source ? source.off : (via ? via.off : !!dest?.off);
    el.classList.toggle('is-off', off);
    el.classList.toggle('is-focus', active && focusNodes.has(nodeKey));
  }
  for (const [edgeKey, edge] of rt.edges) {
    edge.g.classList.toggle('is-focus', active && focusEdges.has(edgeKey));
  }
}
function layoutEdges(rt) {
  if (!rt?.model) return;
  const rtl = document.documentElement.dir === 'rtl';
  const box = rt.canvas.getBoundingClientRect();
  const scale = new DOMMatrix(getComputedStyle(rt.canvas).transform).a;
  const measure = el => {
    const r = el.getBoundingClientRect();
    return {left:(r.left-box.left)/scale, right:(r.right-box.left)/scale, top:(r.top-box.top)/scale, height:r.height/scale};
  };
  const seen = new Set();
  for (const edge of rt.model.edges.values()) {
    const fromEl = rt.nodeEls.get(edge.from), toEl = rt.nodeEls.get(edge.to);
    if (!fromEl || !toEl) continue;
    seen.add(edge.key);
    let e = rt.edges.get(edge.key);
    if (!e) {
      e = createEdge(rt, edge);
      rt.edges.set(edge.key, e);
    }
    const a = measure(fromEl), b = measure(toEl);
    const x = rtl ? a.left : a.right, y = a.top + a.height/2;
    const X = rtl ? b.right : b.left, Y = b.top + b.height/2;
    const mid = (x+X)/2;
    const d = `M${x} ${y} C${mid} ${y} ${mid} ${Y} ${X} ${Y}`;
    if (e.geom?.d !== d) {
      e.path.setAttribute('d', d);
      // Sample only on layout changes; phase represents distance, not Bézier time.
      const len = Math.max(1, e.path.getTotalLength());
      const steps = Math.max(16, Math.ceil(len/6));
      e.geom = {d, len, points:Array.from({length:steps+1}, (_,i)=>e.path.getPointAtLength(len*i/steps))};
    }
    updateFlow(e, edge.traffic, edge.off);
    if (paused) for (const dot of e.dots) {
      const p = pointAt(e.geom, dot.phase);
      dot.el.setAttribute('cx', p.x);
      dot.el.setAttribute('cy', p.y);
    }
  }
  for (const [key, e] of rt.edges) {
    if (!seen.has(key)) {
      e.g.remove();
      rt.edges.delete(key);
    }
  }
  applyGraphFocus(rt);
}
function updateFlow(e, traffic, off = false) {
  e.traffic = traffic;
  e.off = !!off;
  e.g.classList.toggle('is-off', e.off);
  e.speed = e.off ? 0 : (level[traffic] || 0);
  const len = e.geom?.len || 0;
  e.targetSpeed = e.speed && len ? Math.min(len/DOT_MIN_TRAVEL[e.speed], Math.max(DOT_SPEED[e.speed], len / DOT_TRAVEL[e.speed])) : 0;
  if (e.isNew) e.visualSpeed = e.targetSpeed;
  e.path.setAttribute('stroke-width', e.speed === 3 ? '2.3' : '1.6');
  syncEdgeDots(e);
}
function stepDots(rt, dt) {
  for (const e of rt.edges.values()) {
    if (!e.geom) continue;
    const ease = 1 - Math.exp(-dt * 6);
    e.visualSpeed += ((e.targetSpeed || 0) - e.visualSpeed) * ease;
    if (Math.abs((e.targetSpeed || 0) - e.visualSpeed) < .05) e.visualSpeed = e.targetSpeed || 0;
    for (let i = e.dots.length - 1; i >= 0; i--) {
      const d = e.dots[i];
      if (d.wait > 0) {
        d.wait -= dt;
        if (d.wait > 0) continue;
        d.wait = 0;
        d.el.style.opacity = '1';
      }
      if (d.retire) {
        d.retireTtl -= dt;
        if (d.retireTtl <= 0) {
          d.el.remove();
          e.dots.splice(i, 1);
          continue;
        }
      }
      const speed = e.visualSpeed;
      if (!speed) continue;
      d.phase += dt * speed / e.geom.len;
      if (d.phase >= 1) {
        if (d.retire) {
          d.el.remove();
          e.dots.splice(i, 1);
          continue;
        }
        d.phase -= Math.floor(d.phase);
      }
      const p = pointAt(e.geom, d.phase);
      d.el.setAttribute('cx', p.x.toFixed(2));
      d.el.setAttribute('cy', p.y.toFixed(2));
    }
  }
}
function syncMap(data) {
  const rt = mapRuntime;
  if (!rt) return;
  const model = graphModel(data);
  // shellSignature rebuilds the map only when its structure changes.
  if (!rt.model) {
    rt.model = model;
    rt.graph.innerHTML = graphHTML(model);
    for (const el of rt.graph.querySelectorAll('[data-node]')) rt.nodeEls.set(el.dataset.node, el);
    if (rt.stage.clientWidth && rt.stage.clientHeight) layoutEdges(rt);
    applyGraphFocus(rt);
  } else {
    const names = labels();
    for (const [key,{item}] of model.sources) {
      const el = rt.nodeEls.get(key);
      const old = rt.model.sources.get(key).item;
      if (old.state !== item.state) {
        el.className = `node service-card ${item.state==='down'?'failure':item.state}`;
        el.querySelector('.dot').title = el.querySelector('.sr').textContent = names[item.state] || names.unknown;
      }
      if (item.show_latency && old.latency_ms !== item.latency_ms) {
        const latency = el.querySelector('.service-latency');
        latency.textContent = item.latency_ms == null ? '—' : `${item.latency_ms} ms`;
        latency.title = `${t('تأخیر آخرین تست','Latest check latency')}: ${latency.textContent}`;
      }
    }
    for (const group of ['vias','dests']) for (const [key,{node:n}] of model[group]) {
      const old = rt.model[group].get(key).node;
      if (old.traffic === n.traffic && old.hide_label === n.hide_label) continue;
      const el = rt.nodeEls.get(key);
      el.classList.remove(el.dataset.traffic || 'unknown');
      el.classList.add(n.traffic);
      el.dataset.traffic = n.traffic;
      const label = el.querySelector('.level>span:last-child');
      label.title = label.textContent = n.hide_label ? '' : names[n.traffic] || '';
      label.parentElement.classList.toggle('level-hidden', !label.textContent);
      el.querySelectorAll('.meter i').forEach((bar,i)=>bar.classList.toggle('on',i<level[n.traffic]));
    }
    for (const [key,e] of rt.edges) {
      const next = model.edges.get(key);
      if (next && (e.traffic !== next.traffic || e.off !== next.off)) updateFlow(e, next.traffic, next.off);
    }
    rt.model = model;
    applyGraphFocus(rt);
  }
  motion();
}
function applyMap(rt, animate) {
  const stage = rt.stage, canvas = rt.canvas;
  const vw = stage.clientWidth, vh = stage.clientHeight;
  if (!vw || !vh) return;
  const sw = canvas.offsetWidth * mapState.s, sh = canvas.offsetHeight * mapState.s;
  mapState.x = sw <= vw ? (vw - sw) / 2 : Math.min(0, Math.max(vw - sw, mapState.x));
  mapState.y = sh <= vh ? (vh - sh) / 2 : Math.min(0, Math.max(vh - sh, mapState.y));
  canvas.classList.toggle('is-animating', !!animate && !reduced.matches);
  canvas.style.transform = `translate3d(${mapState.x}px,${mapState.y}px,0) scale(${mapState.s})`;
  rt.map.classList.toggle('is-zoomed', mapState.s > 1.001);
  const zoomText = `${Math.round(mapState.s * 100)}%`;
  if (rt.status && rt.zoomEnabled && zoomText !== rt.zoomText) {
    rt.zoomText = zoomText;
    rt.status.textContent = zoomText;
  }
}
function initMap(data) {
  const map = root.querySelector('[data-map]');
  if (!map) return;
  const stage = map.querySelector('[data-map-stage]');
  const canvas = map.querySelector('[data-map-canvas]');
  const graph = canvas.querySelector('[data-graph]');
  const paths = canvas.querySelector('#paths');
  const status = map.querySelector('[data-map-status]');
  const zoomEnabled = !data.disable_zoom;
  const rt = {map, stage, canvas, graph, paths, status, edges:new Map(), nodeEls:new Map(), raf:0, lastTs:0, observer:null, wheelTimer:0, zoomText:'', zoomEnabled, focusKey:null, dwellKey:'', dwellTimer:0, touchPress:null};
  mapRuntime = rt;
  if (!zoomEnabled) mapState = {x:0,y:0,s:1};
  const pointers = new Map();
  let drag = null, pinch = null;
  const localPoint = (clientX, clientY) => {
    const r = stage.getBoundingClientRect();
    return {x: clientX - r.left, y: clientY - r.top};
  };
  const zoomAt = (next, cx, cy, animate) => {
    if (!zoomEnabled) return;
    const s = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next));
    if (Math.abs(s - mapState.s) < .0005) return;
    const r = stage.getBoundingClientRect();
    const px = cx == null ? r.width / 2 : cx - r.left;
    const py = cy == null ? r.height / 2 : cy - r.top;
    const ratio = s / mapState.s;
    mapState = {s, x: px - (px - mapState.x) * ratio, y: py - (py - mapState.y) * ratio};
    applyMap(rt, animate);
  };
  const reset = animate => {
    if (!zoomEnabled) return;
    mapState = {x:0,y:0,s:1};
    applyMap(rt, animate);
  };
  map.addEventListener('click', e => {
    if (!zoomEnabled) return;
    const btn = e.target.closest('[data-map-action]');
    if (!btn) return;
    const action = btn.dataset.mapAction;
    if (action === 'in') zoomAt(mapState.s * 1.3, null, null, true);
    else if (action === 'out') zoomAt(mapState.s / 1.3, null, null, true);
    else reset(true);
  });
  map.addEventListener('keydown', e => {
    if (!zoomEnabled || e.target.closest('button') || e.altKey || e.ctrlKey || e.metaKey) return;
    const pan = 48;
    let handled = true;
    switch (e.key) {
      case 'ArrowLeft': mapState.x += pan; applyMap(rt, true); break;
      case 'ArrowRight': mapState.x -= pan; applyMap(rt, true); break;
      case 'ArrowUp': mapState.y += pan; applyMap(rt, true); break;
      case 'ArrowDown': mapState.y -= pan; applyMap(rt, true); break;
      case '+': case '=': zoomAt(mapState.s * 1.3, null, null, true); break;
      case '-': case '_': zoomAt(mapState.s / 1.3, null, null, true); break;
      case '0': case 'Home': reset(true); break;
      default: handled = false;
    }
    if (handled) e.preventDefault();
  });
  stage.addEventListener('wheel', e => {
    if (!zoomEnabled || !e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
    const unit = e.deltaMode === 1 ? .045 : e.deltaMode === 2 ? .5 : .0017;
    const next = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, mapState.s * Math.exp(-e.deltaY * unit)));
    if (Math.abs(next - mapState.s) < .0005) return;
    e.preventDefault();
    zoomAt(next, e.clientX, e.clientY, false);
    canvas.classList.add('is-wheeling');
    clearTimeout(rt.wheelTimer);
    rt.wheelTimer = setTimeout(() => {
      if (mapRuntime !== rt) return;
      canvas.classList.remove('is-wheeling');
      // Re-rasterize the transformed layer at the settled scale for crisp text.
      const transform = canvas.style.transform;
      canvas.style.transform = 'translateZ(0)';
      void canvas.offsetWidth;
      canvas.style.transform = transform;
    }, 120);
  }, {passive:false});
  const DWELL_MS = 3000;
  const nodeFrom = target => target?.closest?.('[data-node]');
  const cancelDwell = () => {
    if (rt.dwellTimer) clearTimeout(rt.dwellTimer);
    rt.dwellTimer = 0;
    rt.dwellKey = '';
  };
  const clearFocus = key => {
    if (!rt.focusKey || key && rt.focusKey !== key) return;
    rt.focusKey = null;
    applyGraphFocus(rt);
  };
  const startDwell = key => {
    if (!key || rt.dwellKey === key) return;
    cancelDwell();
    rt.dwellKey = key;
    rt.dwellTimer = setTimeout(() => {
      rt.dwellTimer = 0;
      if (mapRuntime !== rt || rt.dwellKey !== key || !rt.nodeEls.has(key)) return;
      rt.focusKey = key;
      applyGraphFocus(rt);
    }, DWELL_MS);
  };
  const cancelTouch = () => {
    const press = rt.touchPress;
    if (!press) return;
    clearTimeout(press.timer);
    rt.touchPress = null;
    clearFocus(press.key);
  };
  rt.graph.addEventListener('pointerover', e => {
    if (e.pointerType && e.pointerType !== 'mouse') return;
    const node = nodeFrom(e.target);
    if (node && node !== nodeFrom(e.relatedTarget)) startDwell(node.dataset.node);
  });
  rt.graph.addEventListener('pointerout', e => {
    if (e.pointerType && e.pointerType !== 'mouse') return;
    const node = nodeFrom(e.target);
    if (node && node !== nodeFrom(e.relatedTarget)) {
      if (rt.dwellKey === node.dataset.node) cancelDwell();
      clearFocus(node.dataset.node);
    }
  });
  rt.graph.addEventListener('focusin', e => {
    const node = nodeFrom(e.target);
    if (node) startDwell(node.dataset.node);
  });
  rt.graph.addEventListener('focusout', e => {
    const node = nodeFrom(e.target);
    if (node && node !== nodeFrom(e.relatedTarget)) {
      if (rt.dwellKey === node.dataset.node) cancelDwell();
      clearFocus(node.dataset.node);
    }
  });
  rt.graph.addEventListener('pointerdown', e => {
    if (e.pointerType === 'mouse') return;
    const node = nodeFrom(e.target);
    if (!node) return;
    cancelTouch();
    const press = {key:node.dataset.node, x:e.clientX, y:e.clientY, timer:0};
    press.timer = setTimeout(() => {
      if (rt.touchPress !== press || mapRuntime !== rt || !rt.nodeEls.has(press.key)) return;
      rt.focusKey = press.key;
      applyGraphFocus(rt);
    }, DWELL_MS);
    rt.touchPress = press;
  });
  stage.addEventListener('pointerdown', e => {
    if (!zoomEnabled) return;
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
    if (rt.touchPress && Math.hypot(e.clientX - rt.touchPress.x, e.clientY - rt.touchPress.y) > 8) cancelTouch();
    if (!pointers.has(e.pointerId)) return;
    pointers.set(e.pointerId, {x:e.clientX, y:e.clientY});
    if (pointers.size === 2 && pinch) {
      const [a,b] = [...pointers.values()];
      const dist = Math.max(1, Math.hypot(a.x-b.x, a.y-b.y));
      const s = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, pinch.s * dist / pinch.d));
      const ratio = s / pinch.s;
      const p = localPoint((a.x+b.x)/2, (a.y+b.y)/2);
      mapState = {s, x:p.x - (pinch.mx - pinch.x) * ratio, y:p.y - (pinch.my - pinch.y) * ratio};
      applyMap(rt, false);
      return;
    }
    if (drag) {
      mapState = {...mapState, x:drag.ox + e.clientX - drag.x, y:drag.oy + e.clientY - drag.y};
      applyMap(rt, false);
    }
  });
  const endPointer = e => {
    cancelTouch();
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
  rt.observer = new ResizeObserver(() => {
    if (mapRuntime !== rt || !rt.stage.clientWidth || !rt.stage.clientHeight) return;
    applyMap(rt, false);
    layoutEdges(rt);
  });
  rt.observer.observe(stage);
  applyMap(rt, false);
  syncMap(data);
}

function historyRow(row, timeRange, hours) {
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
    <div class="ticks" aria-hidden="true">${bars}</div><div class="value"><bdi>${percent}</bdi><small>${duration(hours)}</small></div></div>`;
}
function duration(h) {
  return h>24 && h%24===0 ? `${h/24} ${t('روز','days')}` : `${h} ${t('ساعت',h===1?'hour':'hours')}`;
}
function historyMarkup(data) {
  const date = new Intl.DateTimeFormat(t('fa','en'), {month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'});
  const step = data.period*3600000/(data.history[0]?.bars.length || 1);
  const start = (data.history_end-data.period*3600)*1000;
  const timeRange = i => Number.isFinite(start) ? date.formatRange(start+i*step,start+(i+1)*step) : '';
  return grouped(data.history, rows=>rows.map(row=>historyRow(row,timeRange,data.period)).join(''));
}
function periodButtons(data) {
  return data.hours.map(h=>`<button type="button" data-period="${h}" aria-pressed="${h===data.period}">${duration(h)}</button>`).join('');
}
function summaryInner(data) {
  const {title,items,summary} = data;
  const status = ['up','down','stopped','unknown'].filter(k=>summary[k]).map(k=>`${summary[k]} ${labels()[k]}`);
  if (summary.unavailable_nodes) status.push(`${summary.unavailable_nodes} ${t('نود بدون گزارش','nodes without reports')}`);
  return `<h1>${text(title)}</h1>
    ${status.length?`<p class="state ${summary.up!==items.length || summary.unavailable_nodes?'warn':''}"><i></i>${status.join(' · ')}</p>`:''}`;
}
function collapseButton(key) {
  return `<button type="button" class="square collapse-btn" data-collapse="${key}" aria-expanded="true" aria-label="${t('جمع یا باز کردن بخش','Collapse or expand section')}" title="${t('جمع/باز کردن','Collapse / expand')}">${icon('chevron')}</button>`;
}
function applyCollapsed() {
  for (const body of root.querySelectorAll('[data-panel-body]')) {
    const key = body.dataset.panelBody;
    const isCollapsed = collapsed.has(key);
    body.hidden = isCollapsed;
    body.closest('[data-collapse-panel]')?.classList.toggle('is-collapsed', isCollapsed);
    for (const button of root.querySelectorAll(`[data-collapse="${key}"]`)) button.setAttribute('aria-expanded', String(!isCollapsed));
  }
  if (mapRuntime) {
    if (collapsed.has('map')) stopLoop(mapRuntime);
    else if (mapRuntime.stage.clientWidth && mapRuntime.stage.clientHeight) {
      layoutEdges(mapRuntime);
      applyMap(mapRuntime, false);
      motion();
    }
  }
}
function shellSignature(data) {
  const history = data.history || [];
  return JSON.stringify({
    lang: data.language, ui: language, title: data.title,
    bandwidth: !!data.bandwidth, showDestinationRates: !!data.show_destination_rates, disableZoom: !!data.disable_zoom,
    hours: data.hours || [],
    items: (data.items || []).map(i => [i.key, i.label, i.group, i.tags, i.color, i.show_latency,
      i.via && [i.via.key, i.via.label, i.via.color], i.destination && [i.destination.key, i.destination.label, i.destination.color]]),
    history: history.map(h => [h.label, h.group, h.tags, h.color, h.kind]),
  });
}
function renderStatus(root, data) {
  const {title,items,hours,history} = data;
  document.title = `${title} · Pulse`;
  document.documentElement.lang = language;
  document.dir = t('rtl','ltr');
  $('language').textContent = t('English','فارسی');
  $('preview').textContent = preview ? t('پیش‌نمایش','Preview') : '';
  theme();
  const routes = items.filter(item=>item.destination);
  const hasLatency = items.some(s=>s.show_latency);
  const mapLabel = data.disable_zoom
    ? t('نقشهٔ ترافیک','Traffic map')
    : t('نقشهٔ ترافیک. برای جابه‌جایی بکشید یا از کلیدهای جهت‌دار و برای بزرگ‌نمایی از + و − استفاده کنید.','Traffic map. Drag or use arrow keys to pan, and plus or minus to zoom.');
  const focused = document.activeElement;
  const focusPeriod = focused?.dataset?.period;
  const focusMotion = focused?.id === 'motion';
  stopMap();
  root.innerHTML = `<div class="flex summary" data-summary>${summaryInner(data)}</div>
    ${data.bandwidth ? `<section class="panel traffic-total">
      <div class="traffic-heading"><h2>${t('ترافیک کل','Total traffic')}</h2><span class="traffic-live">${t('لحظه‌ای','Live')}</span>
        <p class="traffic-note"></p></div>
      <div class="rate-pair">${ratePair(false)}</div>
    </section>`:''}
    ${routes.length ? `<section class="panel" data-map-panel data-collapse-panel="map">
      <div class="flex bar"><h2>${icon('activity')}${t('ترافیک شبکه','Network traffic')}</h2><div class="bar-actions"><button id="motion" type="button" class="square"></button>${collapseButton('map')}</div></div>
      <div class="panel-body" id="status-body-map" data-panel-body="map">
        <div class="map${data.disable_zoom?' is-static':''}" data-map tabindex="${data.disable_zoom?'-1':'0'}" role="group" aria-label="${mapLabel}">
          <div class="map-stage" data-map-stage>
            <div class="map-canvas" data-map-canvas>
              <svg id="paths" aria-hidden="true"></svg>
              <div class="row labels"><span>${t('سیستم کاربر','User device')}</span><span>${t('مسیر','Route')}</span><span>${t('مقصد','Destination')}</span></div>
              <div class="graph" data-graph></div>
            </div>
          </div>
          ${data.disable_zoom?'':`<div class="map-controls" role="group" aria-label="${t('کنترل‌های نقشه','Map controls')}">
            <button type="button" data-map-action="in" aria-label="${t('بزرگ‌نمایی نقشه','Zoom map in')}" title="${t('بزرگ‌نمایی','Zoom in')}">${icon('plus')}</button>
            <button type="button" data-map-action="out" aria-label="${t('کوچک‌نمایی نقشه','Zoom map out')}" title="${t('کوچک‌نمایی','Zoom out')}">${icon('minus')}</button>
            <button type="button" data-map-action="reset" aria-label="${t('بازنشانی نمای نقشه','Reset map view')}" title="${t('بازنشانی نما','Reset view')}">${icon('fit')}</button>
          </div>`}
          <span class="sr" data-map-status role="status" aria-live="polite"></span>
        </div>
      </div>
    </section>`:''}
    ${items.length ? `<section class="panel" data-plain-panel data-collapse-panel="services">
      <div class="bar flex"><h2>${t('سرویس‌ها','Services')}</h2>${collapseButton('services')}</div>
      <div class="panel-body" id="status-body-services" data-panel-body="services"><div class="plain" data-plain>${grouped(items,rows=>rows.map(item=>service(item,null,true)).join(''))}</div></div>
    </section>`:''}
    ${hasLatency?`<p class="note" data-latency-note>${t('زمان کنار هر سرویس، تأخیری است که پالس در آخرین تست اندازه گرفته است.','Latency is measured by Pulse during its latest check.')}</p>`:''}
    ${history.length ? `<section class="panel" data-history-panel data-collapse-panel="history">
      <div class="bar flex"><h2>${t('سابقهٔ دسترسی','Availability history')}</h2><div class="bar-actions"><div class="segment">${periodButtons(data)}</div>${collapseButton('history')}</div></div>
      <div class="panel-body" id="status-body-history" data-panel-body="history">
        <div class="history" data-history>${historyMarkup(data)}</div>
        <div class="note legend"><span><i class="key"></i>${labels().up}</span><span><i class="key error"></i>${labels().mixed}</span><span><i class="key down"></i>${labels().down}</span><span><i class="key gap"></i>${labels().unknown}</span></div>
      </div>
    </section>`:''}
    ${!items.length && !history.length && !data.bandwidth?`<p>${t('موردی انتخاب نشده است.','No items selected.')}</p>`:''}`;
  applyCollapsed();
  if (routes.length) initMap(data);
  updateBandwidth(data);
  lastShell = shellSignature(data);
  if (focusPeriod) root.querySelector(`[data-period="${CSS.escape(focusPeriod)}"]`)?.focus({preventScroll:true});
  else if (focusMotion) $('motion')?.focus({preventScroll:true});
}
function updateStatus(data) {
  const setHTML = (el, html) => { if (el && el.innerHTML !== html) el.innerHTML = html; };
  setHTML(root.querySelector('[data-summary]'), summaryInner(data));
  setHTML(root.querySelector('[data-plain]'), grouped(data.items, rows=>rows.map(item=>service(item,null,true)).join('')));
  const focusPeriod = document.activeElement?.dataset?.period;
  if (data.period !== snapshot.period || data.history_end !== snapshot.history_end) {
    setHTML(root.querySelector('[data-history-panel] .segment'), periodButtons(data));
    setHTML(root.querySelector('[data-history]'), historyMarkup(data));
  }
  if (focusPeriod) root.querySelector(`[data-period="${CSS.escape(focusPeriod)}"]`)?.focus({preventScroll:true});
  syncMap(data);
  updateBandwidth(data);
  lastShell = shellSignature(data);
}
function clearStatus(message) {
  stopMap();
  root.removeAttribute('data-stale');
  snapshot = null;
  lastShell = null;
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
    if ([401,403,404].includes(response.status)) {
      clearStatus(t('صفحه در دسترس نیست.','Page unavailable.'));
      return;
    }
    if (response.status===400) period = null;
    if (!response.ok) throw new Error();
    const {data} = await response.json();
    if (current!==sequence) return;
    period = data.period;
    language ??= data.language;
    if (!snapshot || !lastShell || root.querySelector('[data-summary]') === null || shellSignature(data) !== lastShell) renderStatus(root,data);
    else updateStatus(data);
    snapshot = data;
    root.removeAttribute('data-stale');
    root.querySelector('[data-history]')?.removeAttribute('aria-busy');
  } catch {
    if (current!==sequence) return;
    if (!snapshot) clearStatus(t('دریافت وضعیت ناموفق بود. تلاش دوباره…','Unable to load status. Retrying…'));
    else {
      root.dataset.stale = t('به‌روزرسانی ناموفق بود؛ آخرین وضعیت دریافتی','Update failed · Last received status');
      root.querySelector('[data-history]')?.removeAttribute('aria-busy');
    }
  } finally {
    clearTimeout(timeout);
  }
  timer = setTimeout(refresh,5000);
}
root.addEventListener('click', e => {
  const collapseBtn = e.target.closest('[data-collapse]');
  if (collapseBtn) {
    const key = collapseBtn.dataset.collapse;
    if (collapsed.has(key)) collapsed.delete(key);
    else collapsed.add(key);
    applyCollapsed();
    return;
  }
  const periodButton = e.target.closest('[data-period]');
  if (periodButton) {
    const next = Number(periodButton.dataset.period);
    if (next === period) return;
    period = next;
    root.querySelector('[data-history]')?.setAttribute('aria-busy','true');
    refresh();
    return;
  }
  if (e.target.closest('#motion')) {
    paused = !paused;
    motion();
  }
});
$('language').onclick = () => {
  language = t('en','fa');
  if (snapshot) renderStatus(root,snapshot);
};
document.addEventListener('visibilitychange',()=>{motion();refresh();});
window.addEventListener('pagehide',()=>{++sequence;request?.abort();clearTimeout(timer);clearStatus('…');});
window.addEventListener('pageshow',e=>{if(e.persisted) refresh();});
refresh();
