export function renderStatusAdmin(root, { pages, sources, api, confirmAction, copyText, toast, icon, esc, EN }) {
  const t = (fa, en) => EN ? en : fa;
  const path = '/api/status-pages';
  const ui = document.createElement('div');
  ui.className = 'status-admin';
  ui.dataset.noI18n = '';
  root.replaceChildren(ui);
  document.addEventListener('pointerdown', e => {
    if (!ui.isConnected) return;
    for (const ms of ui.querySelectorAll('[data-multiselect].is-open')) {
      if (!ms.contains(e.target)) openMultiselect(ms, false);
    }
  });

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
    return `<label class="field">${label}<select class="select" name="${name}" ${empty?'':'required'}>
      <option value="">${empty || t('انتخاب کنید','Select')}</option>
      ${Array.from(choices,([key,name])=>`<option value="${esc(key)}" ${String(value)===key?'selected':''}>${esc(name)}</option>`).join('')}</select></label>`;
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
    return `<div class="sp-multiselect is-open" data-multiselect>
      <div class="sp-ms-field">
        <span class="sp-ms-search-icon" aria-hidden="true">${icon('search')}</span>
        <input type="search" class="sp-ms-search" data-ms-search placeholder="${t('جستجوی ایجنت…','Search agents…')}" aria-label="${t('جستجوی ایجنت','Search agents')}" autocomplete="off" spellcheck="false">
        <span class="sp-ms-badge" data-ms-badge aria-live="polite"></span>
        <button type="button" class="sp-ms-toggle" data-ms-toggle aria-expanded="true" aria-label="${t('بستن فهرست ایجنت‌ها','Collapse agent list')}">${icon('chevronDown')}</button>
      </div>
      <div class="sp-ms-panel" data-ms-panel>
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
    ms.classList.toggle('is-open', open);
    ms.querySelector('[data-ms-panel]').hidden = !open;
    toggle.setAttribute('aria-expanded', String(open));
    toggle.setAttribute('aria-label', open ? t('بستن فهرست ایجنت‌ها','Collapse agent list') : t('باز کردن فهرست ایجنت‌ها','Open agent list'));
  }
  function rowHTML(row,history) {
    const key = sourceKey(row), choices = history?histories:options;
    const missing = (key && !choices.has(key)) || [row.via_id,row.destination_id].some(id=>id && !sources.agents[id]);
    return `<div class="sp-row">
      <div class="sp-line"><div class="sp-actions">
        ${button('up',t('بالاتر','Up'),'btn-sm sp-up','chevronDown')}
        ${button('down',t('پایین‌تر','Down'),'btn-sm','chevronDown')}
        ${button('remove',remove,'btn-sm btn-danger','trash')}</div>
        ${missing?`<span class="sp-warning">${review}</span>`:''}
      </div>
      <div class="sp-grid">
        ${select(history?t('مانیتور یا ایجنت','Monitor or agent'):t('مانیتور یا کانفیگ','Monitor or configuration'),'source',choices,key)}
        ${field(t('نام عمومی','Public name'),'label',row.label)}
        ${field(t('گروه (اختیاری)','Group (optional)'),'group',row.group,'maxlength="120"')}
        ${field(t('تگ‌های عمومی (حداکثر ۳ تگ، هرکدام ۱۲ نویسه)','Public tags (up to 3, 12 characters each)'),'tags',row.tags?.join(', '),'maxlength="80" placeholder="EU, Core"')}
        ${colorField('color', history?t('رنگ سابقه (اختیاری)','History color (optional)'):t('رنگ سرویس (اختیاری)','Service color (optional)'),row.color)}
      </div>
      ${history?`<div class="sp-consent">${proxyConsent(key,row.whole_proxy)}</div>`:`<div class="sp-grid">
        ${select(t('ایجنت مقصد','Destination agent'),'destination_id',agents,row.destination_id,t('بدون مسیر','No route'))}
        ${select(t('ایجنت میانی','Intermediate agent'),'via_id',agents,row.via_id,t('مستقیم','Direct'))}
        ${switchField('show_latency',t('نمایش تأخیر این سرویس','Show this service’s latency'),row.show_latency)}
      </div>
      <div class="sp-grid sp-colors">
        ${colorField('via_color',t('رنگ مسیر (اختیاری)','Route color (optional)'),rowColor(row,'via_color'))}
        ${colorField('destination_color',t('رنگ مقصد (اختیاری)','Destination color (optional)'),rowColor(row,'destination_color'))}
      </div>`}
    </div>`;
  }

  let page, names;
  function syncNodes() {
    const container = ui.querySelector('.sp-names');
    for (const el of container.querySelectorAll('input')) names[el.name]=el.value;
    const ids = new Set([...ui.querySelectorAll('[name=destination_id],[name=via_id]')].map(el=>el.value).filter(Boolean));
    container.innerHTML = [...ids].map(id=>field(`${t('نام عمومی نود','Public node name')} · ${sources.agents[id]}`,id,names[id])).join('');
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
        <div class="sp-grid sp-level-switches">
          ${levels.map(([key,label])=>switchField('show_traffic_label',label,!layout.hide_traffic_labels?.includes(key),key)).join('')}
        </div>
        <p>${t('این سه کلید فقط برچسب و درجه‌نمای شلوغی را کنترل می‌کنند.','These three switches control the traffic labels and meters.')}</p>
      </section>
      <section class="panel panel-pad sp-group">
        <h3>${t('پهنای باند لحظه‌ای','Live bandwidth')}</h3>
        <p>${t('ایجنت‌های ترافیک کل را انتخاب کنید. برای جلوگیری از شمارش دوبارهٔ ترافیک تونل، فقط یک سمت آن را انتخاب کنید.','Choose agents for the total. Select only one end of a tunnel to avoid counting its traffic twice.')}</p>
        <div class="sp-traffic-field">
          ${trafficAgents.size ? trafficPicker(trafficAgents,selectedAgents) : `<p class="sp-empty">${t('ایجنتی در دسترس نیست.','No agents available.')}</p>`}
        </div>
        ${switchField('show_destination_rates',t('نمایش سرعت دریافت و ارسال کنار مقصدها','Show receive and send rates beside destinations'),layout.show_destination_rates)}
      </section>
      <section class="panel panel-pad sp-group">
        <div class="sp-line"><h3>${groupTitle(false)}</h3>${addButton(false)}</div>
        <p>${t('برای هر کانفیگ یک ردیف بسازید. فقط کانفیگ‌های قابل تشخیص در آخرین تست در فهرست می‌آیند. برای مسیر تونلی هر دو ایجنت را انتخاب کنید.','Add one row per configuration. Only distinct configurations from the latest check are listed. For a tunnel, select both agents.')}</p>
        <div class="sp-group" id="sp-services">${(layout.items||[]).map(row=>rowHTML(row,false)).join('')}</div>
        <div class="sp-grid sp-names"></div>
      </section>
      <section class="panel panel-pad sp-group">
        <div class="sp-line"><h3>${groupTitle(true)}</h3>${addButton(true)}</div>
        ${field(t('بازه‌ها به ساعت، با ویرگول جدا کنید (۲۴، ۱۶۸، ۷۲۰)','Periods in hours, separated by commas (24, 168, 720)'),'hours',(layout.hours||[24,168,720]).join(', '),'dir="ltr" maxlength="96"')}
        <div class="sp-group" id="sp-history">${(layout.history||[]).map(row=>rowHTML(row,true)).join('')}</div>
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
    return {...page,title:control(ui,'title').value,slug:control(ui,'slug').value,language:control(ui,'language').value,layout:{items,history,nodes,hours,traffic_agent_ids,show_destination_rates,hide_latency,hide_traffic_labels}};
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
    const colorField = e.target.closest('.sp-color-field');
    if (colorField) {
      const row = colorField.closest('.sp-row');
      if (!row) return;
      const input = control(row, colorField.dataset.colorField);
      if (e.target.type === 'color') input.value = e.target.value;
      if (e.target === input || e.target.type === 'color') syncColorField(colorField, row);
      return;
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
      return;
    }
    if (e.target.name==='source') {
      row.querySelector('.sp-warning')?.remove();
      const consent = row.querySelector('.sp-consent');
      if (consent) consent.innerHTML = proxyConsent(e.target.value,false);
    }
    if (['via_id','destination_id'].includes(e.target.name)) syncNodes();
  };
  ui.onfocusin = e => {
    const multiselect = e.target.closest('[data-multiselect]');
    if (multiselect && e.target.matches('[data-ms-search]')) openMultiselect(multiselect,true);
  };
  ui.onkeydown = e => {
    const multiselect = e.target.closest('[data-multiselect]');
    if (!multiselect) return;
    const search = e.target.matches('[data-ms-search]');
    if (search && e.key === 'Enter') {
      e.preventDefault();
      multiselect.querySelector('[data-ms-option]:not([hidden])')?.click();
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      openMultiselect(multiselect,false);
      multiselect.querySelector('[data-ms-search]')?.focus({preventScroll:true});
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
    const multiselect = e.target.closest('[data-multiselect]');
    if (multiselect) {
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
          multiselect.querySelector('[data-ms-search]')?.focus({preventScroll:true});
        }
        return;
      }
      return;
    }
    const colorSet = e.target.closest('[data-color-set]');
    if (colorSet) {
      const field = colorSet.closest('.sp-color-field');
      const row = colorSet.closest('.sp-row');
      control(row, field.dataset.colorField).value = colorSet.dataset.colorSet;
      syncColorField(field, row);
      return;
    }
    const clearColor = e.target.closest('[data-color-clear]');
    if (clearColor) {
      const field = clearColor.closest('.sp-color-field');
      const row = clearColor.closest('.sp-row');
      const input = control(row, field.dataset.colorField);
      input.value = '';
      syncColorField(field, row);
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
        control(container.lastElementChild,'source').focus();
        break;
      }
      case 'remove': row.remove(); syncNodes(); break;
      case 'up': row.previousElementSibling?.before(row); trigger.focus(); break;
      case 'down': row.nextElementSibling?.after(row); trigger.focus(); break;
    }
  };
  list();
}
