export function renderStatusAdmin(root, { pages, sources, api, confirmAction, copyText, toast, icon, esc, EN }) {
  const t = (fa, en) => EN ? en : fa;
  const path = '/api/status-pages';
  const ui = document.createElement('div');
  ui.className = 'status-admin';
  ui.dataset.noI18n = '';
  root.replaceChildren(ui);
  function dismiss(e) {
    for (const ms of ui.querySelectorAll('[data-multiselect].is-open')) {
      if (!ms.contains(e.target)) openMultiselect(ms, false);
    }
    for (const picker of ui.querySelectorAll('[data-picker].is-open')) {
      if (!picker.contains(e.target)) openPicker(picker, false);
    }
  }
  ui.addEventListener('focusin', dismiss);
  ui.addEventListener('focusout', e => {
    if (e.relatedTarget && !ui.contains(e.relatedTarget)) dismiss({target:e.relatedTarget});
  });
  const outside = new AbortController();
  document.addEventListener('pointerdown', dismiss, {capture:true, signal:outside.signal});
  const removal = new MutationObserver(() => {
    if (!ui.isConnected) {
      outside.abort();
      removal.disconnect();
    }
  });
  removal.observe(root, {childList:true});

  const options = new Map(), histories = new Map(), agents = Object.entries(sources.agents);
  for (const m of sources.monitors) {
    const key = `${m.id}:${m.revision}`;
    histories.set(key, m.name);
    if (m.type === 'proxy') {
      for (const c of m.configs) options.set(`${key}:${c.key}`, `${m.name} · ${c.name} · ${c.protocol} ${c.address}${c.sni ? ` · SNI: ${c.sni}` : ''}`);
    } else options.set(key, m.name);
  }
  for (const [id,name] of agents) histories.set(`a:${id}`, `${t('ایجنت','Agent')} · ${name}`);
  const sourceKey = row => row.agent_id ? `a:${row.agent_id}` : row.monitor_id
    ? `${row.monitor_id}:${row.source_revision}${row.config_key ? ':'+row.config_key : ''}` : '';
  const review = t('منبع تغییر کرده یا در دسترس نیست. دوباره انتخاب کنید.','Source changed or unavailable. Select it again.');
  const remove = t('حذف','Delete');
  const edit = t('ویرایش','Edit');
  const publish = t('انتشار','Publish');
  const unpublish = t('لغو انتشار','Unpublish');
  const preview = t('پیش‌نمایش','Preview');
  const button = (action, label, cls='', glyph='') =>
    `<button type="button" class="btn ${cls}" data-sp="${action}">${glyph?icon(glyph):''}${label}</button>`;
  const iconButton = (action, label, cls='', glyph='') =>
    `<button type="button" class="btn ${cls}" data-sp="${action}" title="${esc(label)}" aria-label="${esc(label)}">${glyph?icon(glyph):''}</button>`;
  let rowSeq = 0;
  const title = (heading, description) => `<div><h2><span class="dot-mark"></span>${heading}</h2><p>${description}</p></div>`;
  const publicURL = p => `${location.origin}/status/${p.slug}`;
  const unavailable = p => (p.layout.items||[]).some(row=>!options.has(sourceKey(row))) ||
    (p.layout.history||[]).some(row=>!histories.has(sourceKey(row))) ||
    (p.layout.traffic_agent_ids||[]).some(id=>!sources.agents[id]) ||
    Object.keys(p.layout.nodes||{}).some(id=>!sources.agents[id]);

  function list() {
    ui.innerHTML = `<div class="section-head">
      ${title(t('صفحه‌های وضعیت','Status pages'), t('هر کسی که لینک صفحهٔ منتشرشده را داشته باشد، می‌تواند آن را ببیند.','Anyone with a published link can view the page.'))}
      ${button('new',t('صفحهٔ جدید','New page'),'btn-primary','plus')}</div>
      ${pages.map(p=>`<div class="panel panel-pad sp-line" data-id="${p.id}">
        <div><strong class="sp-name">${esc(p.title)}</strong>
          <small class="${p.published?'sp-public':''}">${p.published?t('منتشرشده','Published'):t('پیش‌نویس','Draft')}</small>
          · <bdi dir="ltr">/status/${esc(p.slug)}</bdi>
          ${unavailable(p)?`<p class="sp-warning">${review}</p>`:''}</div>
        <div class="sp-actions">
          <a class="btn btn-sm" target="_blank" rel="noopener" href="/status-preview/${p.id}">${icon('eye')}${preview}</a>
          ${button('edit',edit,'btn-sm','edit')}
          ${p.published?button('copy',t('کپی لینک','Copy link'),'btn-sm','copy')+button('unpublish',unpublish,'btn-sm'):
            button('publish',publish,'btn-sm btn-soft')}
          ${button('delete',remove,'btn-sm btn-danger')}
        </div></div>`).join('') || `<div class="panel panel-pad">${t('هنوز صفحه‌ای نساخته‌اید. با یک پیش‌نویس شروع کنید.','No pages yet. Start with a draft.')}</div>`}`;
  }
  const field = (label,name,value='',attrs='required maxlength="120"') =>
    `<label class="field">${esc(label)}<input class="input" name="${name}" value="${esc(value)}" ${attrs}></label>`;
  function select(label,name,choices,value,empty='') {
    return `<div class="field"><label>${label}</label><select class="select" name="${name}" ${empty?'':'required'}>
      <option value="">${empty || t('انتخاب کنید','Select')}</option>
      ${Array.from(choices,([key,name])=>`<option value="${esc(key)}" ${String(value)===key?'selected':''}>${esc(name)}</option>`).join('')}</select></div>`;
  }
  const check = (name,label,checked,required=false) =>
    `<label class="check-row"><input type="checkbox" name="${name}" ${checked?'checked':''} ${required?'required':''}>${label}</label>`;
  const switchField = (name,label,checked,value='') =>
    `<label class="switch-row"><span class="switch-text"><b>${label}</b></span><span class="switch">
      <input type="checkbox" role="switch" name="${name}" value="${value}" ${checked?'checked':''}><span aria-hidden="true"></span>
    </span></label>`;
  const levels = [['light',t('خلوت','Light')],['normal',t('معمولی','Normal')],['busy',t('شلوغ','Busy')]];
  const groupTitle = history => history?t('سابقهٔ دسترسی','Availability history'):t('سرویس‌ها و مسیرها','Services and routes');
  const addButton = history => button(history?'add-history':'add-service',history?t('افزودن سابقه','Add history'):t('افزودن سرویس','Add service'),'btn-sm','plus');
  const proxy = key => sources.monitors.some(m=>m.type==='proxy' && key===`${m.id}:${m.revision}`);
  const proxyConsent = (key,checked) => proxy(key)?check('whole_proxy',t('سابقهٔ کل مانیتور، شامل کانفیگ‌های پنهان، منتشر شود.','Publish aggregate history including hidden configurations.'),checked,true):'';
  const control = (row,name) => row.querySelector(`[name="${name}"]`);
  const DEFAULT_COLOR = '#4055ab';
  const hexColor = /^#[0-9a-f]{6}$/i;
  const normalizeColor = value => {
    const color = String(value || '').trim();
    return hexColor.test(color) ? color.toLowerCase() : '';
  };
  const colorPresets = [
    ['#3b82f6', t('آبی','Blue')],
    ['#8b5cf6', t('بنفش','Violet')],
    ['#ec4899', t('صورتی','Pink')],
    ['#f97316', t('نارنجی','Orange')],
    ['#10b981', t('زمردی','Emerald')],
    ['#06b6d4', t('فیروزه‌ای','Cyan')],
  ];
  function colorField(name, label, value) {
    const color = normalizeColor(value), picker = color || DEFAULT_COLOR;
    const custom = color && !colorPresets.some(([hex])=>hex===color);
    return `<div class="field sp-color-field" data-color-field="${name}">
      <span class="sp-color-label">${label}</span>
      <div class="sp-color-row">
        <div class="sp-palette" role="group" aria-label="${t('رنگ‌های آماده','Preset colors')}">
          ${colorPresets.map(([hex,pname])=>`<button type="button" class="sp-swatch${hex===color?' is-active':''}" data-color-set="${hex}" style="--swatch:${hex}" aria-label="${pname}" aria-pressed="${hex===color}" title="${pname}">${icon('check')}</button>`).join('')}
          <label class="sp-swatch sp-swatch-custom${custom?' is-active':''}" style="--custom:${picker}" title="${t('رنگ دلخواه','Custom color')}">
            <input type="color" name="${name}_picker" value="${picker}" aria-label="${t('انتخاب رنگ دلخواه','Choose a custom color')}">
            <span class="sp-swatch-dot" aria-hidden="true"></span>
          </label>
        </div>
        <div class="sp-color-value">
          <input class="input sp-color-hex" name="${name}" value="${esc(color)}" dir="ltr" maxlength="7" pattern="#[0-9a-fA-F]{6}" placeholder="${DEFAULT_COLOR}" aria-label="${t('کد رنگ','Color hex code')}" autocomplete="off" spellcheck="false">
          <button type="button" class="sp-color-clear" data-color-clear aria-label="${t('حذف رنگ','Clear color')}" title="${t('حذف رنگ','Clear color')}" ${color?'':'disabled'}>${icon('close')}</button>
        </div>
      </div>
    </div>`;
  }
  function syncColorField(field, row) {
    const input = control(row, field.dataset.colorField);
    const raw = input?.value.trim() || '';
    const color = normalizeColor(raw);
    const custom = field.querySelector('.sp-swatch-custom');
    if (custom) {
      custom.style.setProperty('--custom', color || DEFAULT_COLOR);
      custom.classList.toggle('is-active', !!color && !colorPresets.some(([hex])=>hex===color));
    }
    const picker = field.querySelector('input[type="color"]');
    if (picker) picker.value = color || DEFAULT_COLOR;
    for (const swatch of field.querySelectorAll('[data-color-set]')) {
      const active = color === swatch.dataset.colorSet;
      swatch.classList.toggle('is-active', active);
      swatch.setAttribute('aria-pressed', String(active));
    }
    const clear = field.querySelector('[data-color-clear]');
    if (clear) clear.disabled = !raw;
  }
  const rowColor = (row, name) => row[name] === undefined || row[name] === null ? (row.color || '') : row[name];
  function trafficPicker(agentMap, selectedIds) {
    const selected = new Set(selectedIds.map(String));
    const entries = [...agentMap];
    return `<div class="sp-multiselect" data-multiselect>
      <div class="sp-ms-anchor">
        <div class="sp-ms-field">
          <span class="sp-ms-search-icon" aria-hidden="true">${icon('search')}</span>
          <input type="search" class="sp-ms-search" data-ms-search placeholder="${t('جستجوی ایجنت…','Search agents…')}" aria-label="${t('جستجوی ایجنت','Search agents')}" autocomplete="off" spellcheck="false">
          <span class="sp-ms-badge" data-ms-badge aria-live="polite"></span>
          <button type="button" class="sp-ms-toggle" data-ms-toggle aria-expanded="false" aria-label="${t('باز کردن فهرست ایجنت‌ها','Open agent list')}" aria-haspopup="listbox">${icon('chevronDown')}</button>
        </div>
        <div class="sp-ms-panel" data-ms-panel aria-hidden="true" inert>
          <div class="sp-ms-options" role="listbox" aria-multiselectable="true" aria-label="${t('ایجنت‌های ترافیک کل','Total traffic agents')}">
            ${entries.map(([id,name])=>`<button type="button" class="sp-ms-option${selected.has(String(id))?' is-selected':''}" role="option" data-ms-option data-id="${esc(id)}" aria-selected="${selected.has(String(id))}">
              <span class="sp-ms-mark" aria-hidden="true">${icon('plus')}${icon('check')}</span>
              <span class="sp-ms-name">${esc(name)}</span>
            </button>`).join('')}
            <p class="sp-ms-empty" data-ms-empty hidden></p>
          </div>
          <div class="sp-ms-foot">
            <button type="button" class="sp-ms-clear" data-ms-clear>${icon('trash')}<span>${t('پاک‌کردن همه','Clear all')}</span></button>
            <span class="sp-ms-tally"><b data-ms-count>0</b> ${t('از','of')} ${entries.length} ${t('انتخاب شده','selected')}</span>
          </div>
        </div>
      </div>
      <div class="sp-ms-selected" data-ms-selected aria-live="polite"></div>
      <div hidden>${entries.map(([id])=>`<input type="checkbox" name="traffic_agent_id" value="${esc(id)}" ${selected.has(String(id))?'checked':''}>`).join('')}</div>
    </div>`;
  }
  function filterMultiselect(ms) {
    const query = ms.querySelector('[data-ms-search]').value.trim().toLocaleLowerCase();
    let visible = 0;
    for (const option of ms.querySelectorAll('[data-ms-option]')) {
      const match = option.querySelector('.sp-ms-name').textContent.toLocaleLowerCase().includes(query);
      option.hidden = !match;
      if (match) visible++;
    }
    const empty = ms.querySelector('[data-ms-empty]');
    empty.hidden = visible > 0;
    empty.textContent = query ? t('ایجنت دیگری پیدا نشد.','No agents match this search.') : t('ایجنتی در دسترس نیست.','No agents available.');
  }
  function syncMultiselect(ms) {
    const inputs = [...ms.querySelectorAll('input[name="traffic_agent_id"]')];
    const ids = inputs.filter(input=>input.checked).map(input=>input.value);
    const selected = new Set(ids);
    const names = new Map([...ms.querySelectorAll('[data-ms-option]')].map(option=>[option.dataset.id,option.querySelector('.sp-ms-name').textContent]));
    for (const option of ms.querySelectorAll('[data-ms-option]')) {
      const on = selected.has(option.dataset.id);
      option.classList.toggle('is-selected', on);
      option.setAttribute('aria-selected', String(on));
    }
    const badge = ms.querySelector('[data-ms-badge]');
    badge.textContent = String(ids.length);
    badge.title = t(`${ids.length} ایجنت انتخاب شده`, `${ids.length} selected`);
    badge.classList.toggle('is-empty', ids.length===0);
    ms.querySelector('[data-ms-count]').textContent = String(ids.length);
    ms.querySelector('[data-ms-clear]').disabled = ids.length===0;
    ms.querySelector('[data-ms-selected]').innerHTML = ids.length ? ids.map(id=>`<span class="sp-chip" data-ms-chip data-id="${esc(id)}">
      <span>${esc(names.get(id) || t('ایجنت حذف‌شده','Removed agent'))}</span>
      <button type="button" data-ms-remove="${esc(id)}" aria-label="${t('حذف','Remove')} ${esc(names.get(id) || '')}">${icon('close')}</button>
    </span>`).join('') : `<span class="sp-ms-hint">${t('هنوز ایجنتی انتخاب نشده است.','No agents selected yet.')}</span>`;
    filterMultiselect(ms);
  }
  function openMultiselect(ms, open) {
    const toggle = ms.querySelector('[data-ms-toggle]');
    const panel = ms.querySelector('[data-ms-panel]');
    ms.classList.toggle('is-open', open);
    if (!open) {
      ms.querySelector('[data-ms-search]').value = '';
      filterMultiselect(ms);
    }
    panel.setAttribute('aria-hidden', String(!open));
    panel.inert = !open;
    toggle.setAttribute('aria-expanded', String(open));
    toggle.setAttribute('aria-label', open ? t('بستن فهرست ایجنت‌ها','Close agent list') : t('باز کردن فهرست ایجنت‌ها','Open agent list'));
  }
  function sourceLabel(key, history) {
    return history ? histories.get(key) : options.get(key);
  }
  function sourcePicker(row, history) {
    const key = sourceKey(row);
    const label = sourceLabel(key, history);
    const selected = key && label ? key : '';
    return `<div class="field sp-picker-field">
      <span class="sp-picker-label">${history?t('مانیتور یا ایجنت','Monitor or agent'):t('مانیتور یا کانفیگ','Monitor or configuration')}</span>
      <div class="sp-picker" data-picker>
        <button type="button" class="sp-picker-trigger" data-picker-toggle aria-haspopup="listbox" aria-expanded="false">
          <span class="sp-picker-value${selected?'':' is-placeholder'}" data-picker-value>${esc(label || t('انتخاب کنید','Select'))}</span>
          <span class="sp-picker-chevron" aria-hidden="true">${icon('chevronDown')}</span>
        </button>
        <input type="hidden" name="source" value="${esc(key)}">
        <div class="sp-picker-panel" data-picker-panel aria-hidden="true" inert>
          <div class="sp-picker-search"><span aria-hidden="true">${icon('search')}</span><input type="search" data-picker-search placeholder="${t('جستجو…','Search…')}" aria-label="${t('جستجو در فهرست','Search list')}" autocomplete="off" spellcheck="false"></div>
          <div class="sp-picker-list" data-picker-list role="listbox">${pickerOptions(history, selected)}</div>
          <p class="sp-picker-empty" data-picker-empty hidden>${t('موردی پیدا نشد.','Nothing found.')}</p>
        </div>
      </div>
    </div>`;
  }
  function pickerOptions(history, selected) {
    const option = (value, title, meta = '') => `<button type="button" class="sp-picker-option${value===selected?' is-selected':''}" role="option" data-picker-option data-value="${esc(value)}" aria-selected="${value===selected}">
      <span class="sp-picker-option-main"><b>${esc(title)}</b>${meta?`<small>${esc(meta)}</small>`:''}</span>
      <span class="sp-picker-check" aria-hidden="true">${icon('check')}</span>
    </button>`;
    const groups = [];
    if (history) {
      const monitorOptions = sources.monitors.map(m => option(`${m.id}:${m.revision}`, m.name, m.type));
      groups.push(`<div class="sp-picker-group" data-picker-group><div class="sp-picker-group-head"><b>${t('مانیتورها','Monitors')}</b><span>${monitorOptions.length}</span></div>${monitorOptions.join('')}</div>`);
      const agentOptions = agents.map(([id,name]) => option(`a:${id}`, name, t('ایجنت','Agent')));
      groups.push(`<div class="sp-picker-group" data-picker-group><div class="sp-picker-group-head"><b>${t('ایجنت‌ها','Agents')}</b><span>${agentOptions.length}</span></div>${agentOptions.join('')}</div>`);
      return groups.join('');
    }
    for (const m of sources.monitors) {
      const base = `${m.id}:${m.revision}`;
      if (m.type === 'proxy') {
        const configs = m.configs.map(c => option(`${base}:${c.key}`, c.name || c.address, `${c.protocol}${c.address ? ' · ' + c.address : ''}${c.sni ? ' · SNI: ' + c.sni : ''}`));
        groups.push(`<div class="sp-picker-group" data-picker-group><div class="sp-picker-group-head"><b>${esc(m.name)}</b><span>${t('پروکسی','Proxy')}</span></div>${configs.length ? configs.join('') : `<p class="sp-picker-note">${t('کانفیگ یکتایی در گزارش‌ها پیدا نشد.','No distinct configurations found in reports.')}</p>`}</div>`);
      } else {
        groups.push(`<div class="sp-picker-group" data-picker-group><div class="sp-picker-group-head"><b>${esc(m.name)}</b><span>${esc(m.type || '')}</span></div>${option(base, m.name, m.group || m.type || '')}</div>`);
      }
    }
    return groups.join('');
  }
  function openPicker(picker, open) {
    picker.classList.toggle('is-open', open);
    const panel = picker.querySelector('[data-picker-panel]');
    const toggle = picker.querySelector('[data-picker-toggle]');
    panel.setAttribute('aria-hidden', String(!open));
    panel.inert = !open;
    toggle.setAttribute('aria-expanded', String(open));
    if (!open) {
      picker.classList.remove('is-filtering');
      picker.querySelector('[data-picker-search]').value = '';
      filterPicker(picker);
    }
  }
  function filterPicker(picker) {
    const query = picker.querySelector('[data-picker-search]').value.trim().toLocaleLowerCase();
    const empty = picker.querySelector('[data-picker-empty]');
    if (!query) {
      for (const group of picker.querySelectorAll('[data-picker-group]')) {
        group.hidden = false;
        for (const item of group.querySelectorAll('[data-picker-option]')) item.hidden = false;
      }
      empty.hidden = true;
      return;
    }
    let visible = 0;
    for (const group of picker.querySelectorAll('[data-picker-group]')) {
      let groupVisible = 0;
      const headMatch = group.querySelector('.sp-picker-group-head').textContent.toLocaleLowerCase().includes(query);
      for (const item of group.querySelectorAll('[data-picker-option]')) {
        const match = headMatch || item.textContent.toLocaleLowerCase().includes(query);
        item.hidden = !match;
        if (match) groupVisible++;
      }
      const note = group.querySelector('.sp-picker-note');
      group.hidden = groupVisible === 0 && !(note && headMatch);
      visible += groupVisible;
    }
    empty.hidden = visible > 0 || !!picker.querySelector('[data-picker-group]:not([hidden]) .sp-picker-note');
  }
  const agentName = id => sources.agents[id] || t('ایجنت حذف‌شده','Removed agent');
  const nodeDisplayName = id => names?.[id] || agentName(id);
  function routeText(viaName, destName) {
    return viaName ? `${viaName} ${t('به','to')} ${destName}` : `${t('مستقیم به','Direct to')} ${destName}`;
  }
  function initialRouteSummary(row, history) {
    if (history) {
      const key = sourceKey(row);
      return histories.get(key) || t('منبع انتخاب نشده','No source selected');
    }
    if (!row.destination_id) return t('بدون مقصد','No destination');
    return routeText(row.via_id ? nodeDisplayName(row.via_id) : '', nodeDisplayName(row.destination_id));
  }
  function rowHTML(row,history) {
    const key = sourceKey(row), choices = history?histories:options;
    const missing = (key && !choices.has(key)) || [row.via_id,row.destination_id].some(id=>id && !sources.agents[id]);
    const bodyId = `sp-card-body-${++rowSeq}`;
    const color = normalizeColor(row.color);
    const title = row.label || (history ? t('سابقه جدید','New history') : t('سرویس جدید','New service'));
    return `<div class="sp-row sp-card">
      <div class="sp-card-head">
        <button type="button" class="sp-card-toggle" data-sp-toggle aria-expanded="false" aria-controls="${bodyId}">
          <span class="sp-row-dot${color?'':' is-empty'}" data-row-dot style="--dot:${color || 'transparent'}" aria-hidden="true"></span>
          <span class="sp-card-headline"><b data-row-title>${esc(title)}</b><small data-row-route>${esc(initialRouteSummary(row,history))}</small></span>
          <span class="sp-card-chevron" aria-hidden="true">${icon('chevronDown')}</span>
        </button>
        <div class="sp-card-actions">
          ${iconButton('up',t('انتقال به بالا','Move up'),'btn-sm btn-icon sp-up','chevronDown')}
          ${iconButton('down',t('انتقال به پایین','Move down'),'btn-sm btn-icon','chevronDown')}
          ${iconButton('remove',remove,'btn-sm btn-icon btn-danger','trash')}
        </div>
      </div>
      ${missing?`<p class="sp-warning sp-card-warning">${review}</p>`:''}
      <div class="sp-card-body" id="${bodyId}" hidden>
        <div class="sp-card-section">
          <div class="sp-card-section-title">${history?t('منبع سابقه','History source'):t('سرویس','Service')}</div>
          <div class="sp-grid">
            ${sourcePicker(row, history)}
            ${field(t('نام عمومی','Public name'),'label',row.label,`required maxlength="120" placeholder="${esc(t('مثلاً آلمان ۰۱','e.g. Germany 01'))}"`)}
            ${field(t('گروه (اختیاری)','Group (optional)'),'group',row.group,'maxlength="120"')}
            ${field(t('تگ‌های عمومی (حداکثر ۳ تگ، هرکدام ۱۲ نویسه)','Public tags (up to 3, 12 characters each)'),'tags',row.tags?.join(', '),'maxlength="80" placeholder="EU, Core"')}
          </div>
          ${history?`<div class="sp-consent">${proxyConsent(key,row.whole_proxy)}</div>`:''}
        </div>
        ${!history?`<div class="sp-card-section">
          <div class="sp-card-section-title">${t('مسیر و مقصد','Route and destination')}</div>
          <div class="sp-grid">
            ${select(t('ایجنت مقصد','Destination agent'),'destination_id',agents,row.destination_id,t('بدون مسیر','No route'))}
            ${select(t('ایجنت میانی','Intermediate agent'),'via_id',agents,row.via_id,t('مستقیم','Direct'))}
            ${switchField('show_latency',t('نمایش تأخیر این سرویس','Show this service’s latency'),row.show_latency)}
          </div>
        </div>`:''}
        <div class="sp-card-section sp-card-colors">
          <div class="sp-card-section-title">${history?t('رنگ سابقه','History color'):t('رنگ بخش‌ها','Section colors')}</div>
          <div class="sp-grid sp-colors">
            ${colorField('color', history?t('رنگ سابقه (اختیاری)','History color (optional)'):t('رنگ سرویس (اختیاری)','Service color (optional)'),row.color)}
            ${!history?colorField('via_color',t('رنگ مسیر (اختیاری)','Route color (optional)'),rowColor(row,'via_color')):''}
            ${!history?colorField('destination_color',t('رنگ مقصد (اختیاری)','Destination color (optional)'),rowColor(row,'destination_color')):''}
          </div>
        </div>
      </div>
    </div>`;
  }
  function liveRouteSummary(row, history) {
    if (history) {
      return sourceLabel(control(row,'source')?.value, true) || t('منبع انتخاب نشده','No source selected');
    }
    const dest = control(row,'destination_id');
    const via = control(row,'via_id');
    if (!dest?.value) return t('بدون مقصد','No destination');
    return routeText(via?.value ? nodeDisplayName(via.value) : '', nodeDisplayName(dest.value));
  }
  function syncRowSummary(row) {
    const history = !!row.closest('#sp-history');
    const title = control(row,'label')?.value.trim() || (history ? t('سابقه جدید','New history') : t('سرویس جدید','New service'));
    const titleEl = row.querySelector('[data-row-title]');
    if (titleEl) titleEl.textContent = title;
    const routeEl = row.querySelector('[data-row-route]');
    if (routeEl) routeEl.textContent = liveRouteSummary(row, history);
    const color = normalizeColor(control(row,'color')?.value.trim());
    const dot = row.querySelector('[data-row-dot]');
    if (dot) {
      dot.classList.toggle('is-empty', !color);
      dot.style.setProperty('--dot', color || 'transparent');
    }
  }

  let page, names;
  function syncNodes() {
    const container = ui.querySelector('.sp-names');
    if (!container) return;
    for (const el of container.querySelectorAll('input')) names[el.name]=el.value;
    const roles = new Map();
    for (const row of ui.querySelectorAll('#sp-services .sp-row')) {
      for (const [name, label] of [['via_id',t('مسیر','Route')],['destination_id',t('مقصد','Destination')]]) {
        const id = control(row,name)?.value;
        if (!id) continue;
        if (!roles.has(id)) roles.set(id, new Set());
        roles.get(id).add(label);
      }
    }
    if (!roles.size) {
      container.innerHTML = `<p class="sp-empty">${t('پس از انتخاب مقصد یا مسیر برای سرویس‌ها، نام عمومی نودها اینجا نمایش داده می‌شود.','Public node names appear here once a service has a destination or route.')}</p>`;
      return;
    }
    container.innerHTML = [...roles].map(([id,set]) => `<label class="field sp-node-field">
      <span class="sp-node-head"><b>${esc(sources.agents[id] || id)}</b><span class="sp-node-roles">${esc([...set].join(' · '))}</span></span>
      <input class="input" name="${esc(id)}" value="${esc(names[id]||'')}" required maxlength="120" placeholder="${esc(t('نام نمایشی نود','Node display name'))}">
    </label>`).join('');
  }
  function editor(p) {
    page = p;
    const layout = p.layout;
    names = {...layout.nodes};
    const trafficAgents = new Map(agents);
    const selectedAgents = (layout.traffic_agent_ids || []).map(String);
    for (const id of selectedAgents) {
      if (!trafficAgents.has(id)) trafficAgents.set(id,t('ایجنت حذف‌شده','Removed agent'));
    }
    ui.innerHTML = `<form id="status-editor">
      <div class="section-head">${title(p.id?edit:t('صفحهٔ جدید','New page'),p.published?
        t('پس از تأیید، تغییرات بلافاصله عمومی می‌شوند.','Confirmed changes go live immediately.'):
        t('پیش‌نویس فقط برای مدیر قابل مشاهده است.','Only the administrator can see drafts.'))}
        ${button('cancel',t('بازگشت','Back'))}</div>
      <div class="panel panel-pad sp-grid">
        ${field(t('عنوان صفحه','Page title'),'title',p.title)}
        ${field(t('نشانی بعد از ‎/status/‎','Address after /status/'),'slug',p.slug,'required dir="ltr" maxlength="64" pattern="[a-z0-9]+(-[a-z0-9]+)*" placeholder="network"')}
        ${select(t('زبان پیش‌فرض','Default language'),'language',[['fa','فارسی'],['en','English']],p.language)}
      </div>
      <section class="panel panel-pad sp-group">
        <h3>${t('نمایش روی صفحه','Page visibility')}</h3>
        ${switchField('show_page_latency',t('نمایش پینگ سرویس‌ها','Show service latency'),!layout.hide_latency)}
        ${switchField('show_page_zoom',t('امکان زوم روی نقشه','Allow map zoom'),!layout.disable_zoom)}
        <div class="sp-grid sp-level-switches">
          ${levels.map(([key,label])=>switchField('show_traffic_label',label,!layout.hide_traffic_labels?.includes(key),key)).join('')}
        </div>
      </section>
      <section class="panel panel-pad sp-group">
        <h3>${t('پهنای باند لحظه‌ای','Live bandwidth')}</h3>
        <p>${t('ایجنت‌های ترافیک کل را انتخاب کنید. برای جلوگیری از شمارش دوبارهٔ ترافیک تونل، فقط یک سمت آن را انتخاب کنید.','Choose agents for the total. Select only one end of a tunnel to avoid counting its traffic twice.')}</p>
        <div class="sp-traffic-field">
          ${trafficAgents.size ? trafficPicker(trafficAgents,selectedAgents) : `<p class="sp-empty">${t('ایجنتی در دسترس نیست.','No agents available.')}</p>`}
        </div>
        ${switchField('show_destination_rates',t('نمایش سرعت دریافت و ارسال کنار مقصدها','Show receive and send rates beside destinations'),layout.show_destination_rates)}
      </section>
      <section class="panel panel-pad sp-group sp-services-panel">
        <div class="sp-line"><div><h3>${groupTitle(false)}</h3><p>${t('برای مسیر تونلی، ایجنت میانی و مقصد را انتخاب کنید.','For a tunnel, select both the intermediate and destination agents.')}</p></div>${addButton(false)}</div>
        <div class="sp-stack" id="sp-services">${(layout.items||[]).map(row=>rowHTML(row,false)).join('')}</div>
      </section>
      <section class="panel panel-pad sp-group sp-nodes-panel">
        <div class="sp-line"><div><h3>${t('نام‌های عمومی نودها','Public node names')}</h3><p>${t('نام عمومی هر نود در همهٔ مسیرها یکسان است.','Each node has one public name across all routes.')}</p></div></div>
        <div class="sp-names sp-nodes-grid"></div>
      </section>
      <section class="panel panel-pad sp-group sp-history-panel">
        <div class="sp-line"><div><h3>${groupTitle(true)}</h3><p>${t('آپتایم از زمان دارای داده در هر بازه محاسبه می‌شود.','Uptime uses only observed time in each period.')}</p></div>${addButton(true)}</div>
        ${field(t('بازه‌ها به ساعت، با ویرگول جدا کنید (۲۴، ۱۶۸، ۷۲۰)','Periods in hours, separated by commas (24, 168, 720)'),'hours',(layout.hours||[24,168,720]).join(', '),'dir="ltr" maxlength="96"')}
        <div class="sp-stack" id="sp-history">${(layout.history||[]).map(row=>rowHTML(row,true)).join('')}</div>
      </section>
      <div class="sp-actions"><button class="btn btn-primary" type="submit">${p.published?t('ذخیره و انتشار','Save and publish'):t('ذخیرهٔ پیش‌نویس','Save draft')}</button>
        ${button('cancel',t('انصراف','Cancel'))}</div>
    </form>`;
    for (const multiselect of ui.querySelectorAll('[data-multiselect]')) syncMultiselect(multiselect);
    syncNodes();
    control(ui,'title').focus();
  }

  function readRow(row) {
    const [id,revision,key] = control(row,'source').value.split(':');
    const label = control(row,'label').value.trim();
    const group = control(row,'group').value.trim();
    const color = control(row,'color').value.trim().toLowerCase();
    const tags = [...new Set(control(row,'tags').value.split(/[,،]/).map(tag=>tag.trim()).filter(Boolean))];
    if (color && !hexColor.test(color)) throw Error(t('کد رنگ باید شش رقم هگز مانند #4055ab باشد.','Color must be a six-digit hex value like #4055ab.'));
    if (tags.length>3 || tags.some(tag=>!/^[\p{L}\p{N}][\p{L}\p{N}\p{M} _\u200c-]{0,11}$/u.test(tag))) {
      throw Error(t('حداکثر ۳ تگ، هر تگ تا ۱۲ نویسه؛ با حرف یا عدد شروع کنید.','Enter up to 3 tags, 12 characters each, starting with a letter or number.'));
    }
    const classification = {label,group,color,tags};
    if (id==='a') return {...classification,agent_id:Number(revision)};
    const result = {...classification,monitor_id:Number(id),source_revision:Number(revision)};
    if (row.closest('#sp-history')) return {...result,whole_proxy:!!control(row,'whole_proxy')?.checked};
    const via_id = Number(control(row,'via_id').value);
    const destination_id = Number(control(row,'destination_id').value);
    const via_color = control(row,'via_color').value.trim().toLowerCase();
    const destination_color = control(row,'destination_color').value.trim().toLowerCase();
    if ((via_color && !hexColor.test(via_color)) || (destination_color && !hexColor.test(destination_color))) {
      throw Error(t('کد رنگ باید شش رقم هگز مانند #4055ab باشد.','Color must be a six-digit hex value like #4055ab.'));
    }
    if (via_id && (!destination_id || destination_id===via_id)) throw Error(t('برای مسیر تونلی دو ایجنت متفاوت انتخاب کنید.','Choose two different agents for a tunnel.'));
    return {...result,via_id,destination_id,config_key:key||'',show_latency:control(row,'show_latency').checked,via_color,destination_color};
  }
  function readPage() {
    const items = [...ui.querySelectorAll('#sp-services .sp-row')].map(readRow);
    const history = [...ui.querySelectorAll('#sp-history .sp-row')].map(readRow);
    const nodes = Object.fromEntries([...ui.querySelectorAll('.sp-names input')].map(el=>[el.name,el.value.trim()]));
    const traffic_agent_ids = [...ui.querySelectorAll('[name=traffic_agent_id]:checked')].map(el=>Number(el.value));
    if (traffic_agent_ids.length>50) throw Error(t('حداکثر ۵۰ ایجنت انتخاب کنید.','Select up to 50 agents.'));
    const show_destination_rates = control(ui,'show_destination_rates').checked;
    const hide_latency = !control(ui,'show_page_latency').checked;
    const hide_traffic_labels = [...ui.querySelectorAll('[name=show_traffic_label]:not(:checked)')].map(el=>el.value);
    const hours = control(ui,'hours').value.replace(/[۰-۹٠-٩]/g,d=>d.charCodeAt(0)&15).split(/[,،]/).map(s=>s.trim()).filter(Boolean).map(Number);
    if ((history.length && !hours.length) || hours.length>12 || new Set(hours).size!==hours.length || hours.some(h=>!Number.isInteger(h)||h<1||h>8760))
      throw Error(t('حداکثر ۱۲ بازهٔ متفاوت از ۱ تا ۸۷۶۰ ساعت وارد کنید.','Enter up to 12 distinct periods of 1–8760 hours.'));
    return {...page,title:control(ui,'title').value,slug:control(ui,'slug').value,language:control(ui,'language').value,layout:{items,history,nodes,hours,traffic_agent_ids,show_destination_rates,disable_zoom:!control(ui,'show_page_zoom').checked,hide_latency,hide_traffic_labels}};
  }
  async function save(p,action) {
    const deleting = action==='delete', hiding = action==='unpublish';
    const verb = deleting?remove:hiding?unpublish:publish;
    if (deleting || hiding || p.published) {
      const message = deleting?t('این صفحه برای همیشه حذف می‌شود.','This permanently deletes the page.'):
        hiding?t('لینک عمومی از دسترس خارج می‌شود.','The public link will stop working.'):
        t('نام‌ها، مسیرها و سوابق انتخاب‌شده برای همهٔ دارندگان لینک قابل مشاهده خواهند بود.','Anyone with the link will see the selected names, routes and histories.');
      if (!await confirmAction({title:`${verb} · ${p.title}`,message,confirmText:verb,danger:deleting})) return;
    }
    if (deleting) {
      await api(`${path}/${p.id}?revision=${p.revision}`,{method:'DELETE'});
      pages = pages.filter(other=>other.id!==p.id);
    } else {
      const saved = p.id ? await api(`${path}/${p.id}${hiding?'?unpublish=1':p.published?'?confirm=1':''}`,{method:'PUT',body:p})
        : await api(path,{method:'POST',body:p});
      if (p.id) pages[pages.findIndex(other=>other.id===p.id)] = saved;
      else pages.push(saved);
    }
    list();
    toast(t('تغییرات ذخیره شد.','Changes saved.'),'success');
  }
  let busy = false;
  async function run(fn) {
    if (busy) return;
    busy = true;
    try { await fn(); } catch (e) { toast(e.message,'error'); }
    finally { busy = false; }
  }
  ui.onsubmit = e => { e.preventDefault(); run(()=>save(readPage(),'save')); };
  ui.oninput = e => {
    const multiselect = e.target.closest('[data-multiselect]');
    if (multiselect && e.target.matches('[data-ms-search]')) {
      filterMultiselect(multiselect);
      openMultiselect(multiselect,true);
      return;
    }
    const picker = e.target.closest('[data-picker]');
    if (picker && e.target.matches('[data-picker-search]')) {
      filterPicker(picker);
      openPicker(picker, true);
      picker.classList.toggle('is-filtering', !!e.target.value.trim());
      return;
    }
    const colorField = e.target.closest('.sp-color-field');
    if (colorField) {
      const row = colorField.closest('.sp-row');
      if (!row) return;
      const input = control(row, colorField.dataset.colorField);
      if (e.target.type === 'color') input.value = e.target.value;
      if (e.target === input || e.target.type === 'color') {
        syncColorField(colorField, row);
        syncRowSummary(row);
      }
      return;
    }
    const row = e.target.closest('.sp-row');
    if (row && ['label','color','via_color','destination_color'].includes(e.target.name)) syncRowSummary(row);
    if (e.target.closest('.sp-names')) {
      names[e.target.name] = e.target.value;
      for (const serviceRow of ui.querySelectorAll('#sp-services .sp-row')) syncRowSummary(serviceRow);
    }
  };
  ui.onchange = e => {
    const row = e.target.closest('.sp-row');
    if (!row) return;
    const colorField = e.target.closest('.sp-color-field');
    if (colorField) {
      const input = control(row, colorField.dataset.colorField);
      if (e.target.type === 'color') input.value = e.target.value;
      syncColorField(colorField, row);
      syncRowSummary(row);
      return;
    }
    if (e.target.name==='source') {
      row.querySelector('.sp-card-warning')?.remove();
      const consent = row.querySelector('.sp-consent');
      if (consent) consent.innerHTML = proxyConsent(e.target.value,false);
      syncRowSummary(row);
    }
    if (['via_id','destination_id'].includes(e.target.name)) {
      syncNodes();
      syncRowSummary(row);
    }
  };
  ui.addEventListener('invalid', e => {
    const body = e.target.closest('.sp-card-body[hidden]');
    if (body) body.closest('.sp-row').querySelector('[data-sp-toggle]').click();
  }, true);
  ui.onkeydown = e => {
    const picker = e.target.closest('[data-picker]');
    if (picker) {
      if (e.key === 'Escape') {
        e.preventDefault();
        openPicker(picker, false);
        picker.querySelector('[data-picker-toggle]')?.focus({preventScroll:true});
        return;
      }
      const search = e.target.matches('[data-picker-search]');
      if (search && e.key === 'Enter') {
        e.preventDefault();
        picker.querySelector('[data-picker-option]:not([hidden])')?.click();
        return;
      }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        const items = [...picker.querySelectorAll('[data-picker-option]:not([hidden])')];
        if (!items.length) return;
        e.preventDefault();
        openPicker(picker, true);
        const at = items.indexOf(document.activeElement);
        const next = at < 0 ? (e.key === 'ArrowUp' ? items.length-1 : 0)
          : (at + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
        items[next].focus();
      }
      return;
    }
    const multiselect = e.target.closest('[data-multiselect]');
    if (!multiselect) return;
    const search = e.target.matches('[data-ms-search]');
    if (search && e.key === 'Enter') {
      e.preventDefault();
      if (!multiselect.classList.contains('is-open')) return openMultiselect(multiselect,true);
      multiselect.querySelector('[data-ms-option]:not([hidden])')?.click();
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      openMultiselect(multiselect,false);
      multiselect.querySelector('[data-ms-toggle]')?.focus({preventScroll:true});
      return;
    }
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const options = [...multiselect.querySelectorAll('[data-ms-option]:not([hidden])')];
      if (!options.length) return;
      e.preventDefault();
      openMultiselect(multiselect,true);
      const at = options.indexOf(document.activeElement);
      const next = at < 0 ? (e.key === 'ArrowUp' ? options.length-1 : 0)
        : (at + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length;
      options[next].focus();
    }
  };
  ui.onclick = e => {
    const picker = e.target.closest('[data-picker]');
    if (picker) {
      const toggle = e.target.closest('[data-picker-toggle]');
      if (toggle) {
        const open = !picker.classList.contains('is-open');
        for (const other of ui.querySelectorAll('[data-picker].is-open')) if (other !== picker) openPicker(other, false);
        openPicker(picker, open);
        if (open) picker.querySelector('[data-picker-search]')?.focus({preventScroll:true});
        return;
      }
      const option = e.target.closest('[data-picker-option]');
      if (option) {
        const row = picker.closest('.sp-row');
        const value = option.dataset.value;
        const input = control(row, 'source');
        if (input) input.value = value;
        const valueEl = picker.querySelector('[data-picker-value]');
        valueEl.textContent = sourceLabel(value, !!row.closest('#sp-history'));
        valueEl.classList.remove('is-placeholder');
        for (const other of picker.querySelectorAll('[data-picker-option]')) {
          const on = other === option;
          other.classList.toggle('is-selected', on);
          other.setAttribute('aria-selected', String(on));
        }
        openPicker(picker, false);
        row.querySelector('.sp-card-warning')?.remove();
        const consent = row.querySelector('.sp-consent');
        if (consent) consent.innerHTML = proxyConsent(value, false);
        syncNodes();
        syncRowSummary(row);
        picker.querySelector('[data-picker-toggle]')?.focus({preventScroll:true});
        return;
      }
      return;
    }
    const multiselect = e.target.closest('[data-multiselect]');
    if (multiselect) {
      if (e.target.matches('[data-ms-search]')) return openMultiselect(multiselect,true);
      const toggle = e.target.closest('[data-ms-toggle]');
      if (toggle) {
        const open = toggle.getAttribute('aria-expanded') !== 'true';
        openMultiselect(multiselect,open);
        if (open) multiselect.querySelector('[data-ms-search]')?.focus({preventScroll:true});
        return;
      }
      const option = e.target.closest('[data-ms-option]');
      if (option) {
        const input = [...multiselect.querySelectorAll('input[name="traffic_agent_id"]')].find(el=>el.value===option.dataset.id);
        if (input) input.checked = !input.checked;
        syncMultiselect(multiselect);
        openMultiselect(multiselect,false);
        multiselect.querySelector('[data-ms-toggle]').focus({preventScroll:true});
        return;
      }
      const removeChip = e.target.closest('[data-ms-remove]');
      if (removeChip) {
        const input = [...multiselect.querySelectorAll('input[name="traffic_agent_id"]')].find(el=>el.value===removeChip.dataset.msRemove);
        if (input) input.checked = false;
        syncMultiselect(multiselect);
        multiselect.querySelector('[data-ms-search]')?.focus({preventScroll:true});
        return;
      }
      const clear = e.target.closest('[data-ms-clear]');
      if (clear) {
        if (!clear.disabled) {
          for (const input of multiselect.querySelectorAll('input[name="traffic_agent_id"]')) input.checked = false;
          syncMultiselect(multiselect);
          openMultiselect(multiselect,false);
          multiselect.querySelector('[data-ms-toggle]').focus({preventScroll:true});
        }
        return;
      }
      return;
    }
    const toggle = e.target.closest('[data-sp-toggle]');
    if (toggle) {
      const row = toggle.closest('.sp-row');
      const body = row.querySelector('.sp-card-body');
      const open = toggle.getAttribute('aria-expanded') !== 'true';
      toggle.setAttribute('aria-expanded', String(open));
      body.hidden = !open;
      row.classList.toggle('is-open', open);
      return;
    }
    const colorSet = e.target.closest('[data-color-set]');
    if (colorSet) {
      const field = colorSet.closest('.sp-color-field');
      const row = colorSet.closest('.sp-row');
      control(row, field.dataset.colorField).value = colorSet.dataset.colorSet;
      syncColorField(field, row);
      syncRowSummary(row);
      return;
    }
    const clearColor = e.target.closest('[data-color-clear]');
    if (clearColor) {
      const field = clearColor.closest('.sp-color-field');
      const row = clearColor.closest('.sp-row');
      const input = control(row, field.dataset.colorField);
      input.value = '';
      syncColorField(field, row);
      syncRowSummary(row);
      input.focus({preventScroll:true});
      return;
    }
    const trigger = e.target.closest('[data-sp]');
    if (!trigger || busy) return;
    const action = trigger.dataset.sp;
    const row = trigger.closest('.sp-row');
    const p = pages.find(other=>other.id===Number(trigger.closest('[data-id]')?.dataset.id));
    switch (action) {
      case 'new': editor({layout:{},language:EN?'en':'fa'}); break;
      case 'cancel': list(); break;
      case 'edit': editor(p); break;
      case 'copy': run(()=>copyText(publicURL(p))); break;
      case 'delete': case 'unpublish': run(()=>save(p,action)); break;
      case 'publish': run(()=>save({...p,published:true},action)); break;
      case 'add-history': case 'add-service': {
        const history = action==='add-history';
        const container = ui.querySelector(history?'#sp-history':'#sp-services');
        container.insertAdjacentHTML('beforeend',rowHTML({},history));
        const added = container.lastElementChild;
        const toggle = added.querySelector('[data-sp-toggle]');
        if (toggle) toggle.setAttribute('aria-expanded','true');
        added.querySelector('.sp-card-body').hidden = false;
        added.classList.add('is-open');
        syncRowSummary(added);
        syncNodes();
        added.querySelector('[data-picker-toggle]').focus();
        added.scrollIntoView({block:'nearest'});
        break;
      }
      case 'remove': row.remove(); syncNodes(); break;
      case 'up': row.previousElementSibling?.before(row); syncNodes(); trigger.focus(); break;
      case 'down': row.nextElementSibling?.after(row); syncNodes(); trigger.focus(); break;
    }
  };
  list();
}
