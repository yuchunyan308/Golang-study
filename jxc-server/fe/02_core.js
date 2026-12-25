'use strict';
/* ===================== 基础工具 ===================== */
const S = { base: '', token: '', user: null, L: {} };
const ls = {
  get(k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* 隐私模式下忽略 */ } },
  del(k) { try { localStorage.removeItem(k); } catch (e) { /* ignore */ } },
};
const $ = (s, r = document) => r.querySelector(s);
const pad2 = n => String(n).padStart(2, '0');
const today = () => { const d = new Date(); return d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()); };
const monthStart = () => today().slice(0, 8) + '01';

// 创建 DOM:文本一律走 textNode,避免 XSS
function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  let val;
  if (props) for (const k in props) {
    const v = props[k];
    if (v == null || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k === 'style') { if (typeof v === 'string') e.style.cssText = v; else Object.assign(e.style, v); }
    else if (k.slice(0, 2) === 'on') e.addEventListener(k.slice(2), v);
    else if (k === 'value') val = v;
    else if (k === 'checked' || k === 'disabled' || k === 'readOnly' || k === 'selected') e[k] = !!v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat(Infinity)) {
    if (c == null || c === false) continue;
    e.append(c.nodeType ? c : document.createTextNode(String(c)));
  }
  if (val !== undefined) e.value = val;
  return e;
}
const svgNS = 'http://www.w3.org/2000/svg';
function sv(tag, attrs, ...kids) {
  const e = document.createElementNS(svgNS, tag);
  for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
  for (const c of kids.flat(Infinity)) if (c != null) e.append(c.nodeType ? c : document.createTextNode(String(c)));
  return e;
}

const nf2 = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const money = v => (v == null || v === '' || isNaN(+v)) ? '' : nf2.format(+v);
const fq = v => (v == null || v === '' || isNaN(+v)) ? '' : String(Math.round(+v * 10000) / 10000);
const pct = v => (v == null || isNaN(+v)) ? '' : (+v * 100).toFixed(1) + '%';
const r2 = x => Math.round((+x || 0) * 100) / 100;
const r4 = x => Math.round((+x || 0) * 10000) / 10000;
const dt = v => v ? String(v).replace('T', ' ').slice(0, 16) : '';

function toast(msg, type = 'ok') {
  const t = h('div', { class: 'toast ' + type }, msg);
  $('#toasts').append(t);
  setTimeout(() => t.remove(), type === 'err' ? 6500 : 2600);
}

/* ===================== 接口 ===================== */
async function api(method, path, body) {
  let res;
  try {
    res = await fetch(S.base + '/api' + path, {
      method,
      headers: Object.assign({ 'Content-Type': 'application/json' }, S.token ? { Authorization: 'Bearer ' + S.token } : {}),
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    throw new Error('无法连接服务器(' + (S.base || location.origin) + '):' + e.message);
  }
  let js;
  try { js = await res.json(); } catch (e) { throw new Error('服务器返回了无法解析的内容(HTTP ' + res.status + ')'); }
  if (res.status === 401 && path !== '/login') { logout(true); throw new Error(js.message || '登录已过期,请重新登录'); }
  if (!res.ok || js.code !== 0) throw new Error(js.message || ('HTTP ' + res.status));
  return js.data;
}
const qs = o => {
  const p = new URLSearchParams();
  for (const k in o) if (o[k] !== '' && o[k] != null) p.set(k, o[k]);
  const s = p.toString();
  return s ? '?' + s : '';
};
// 执行动作并统一提示
async function attempt(fn, okMsg) {
  try { const r = await fn(); if (okMsg) toast(okMsg, 'ok'); return r === undefined ? true : r; }
  catch (e) { toast(e.message, 'err'); return false; }
}

/* ===================== 弹窗 ===================== */
const modalStack = [];
function modal({ title, body, footer, wide, xl, onClose }) {
  const titleEl = h('b', null, title);
  const hdr = h('div', { class: 'modal-h' }, titleEl, h('button', { class: 'x', title: '关闭(Esc)', onclick: () => close() }, '×'));
  const mb = h('div', { class: 'modal-b' }, body);
  const mf = h('div', { class: 'modal-f' }, footer);
  const back = h('div', { class: 'modal-back' }, h('div', { class: 'modal' + (xl ? ' xl' : wide ? ' wide' : '') }, hdr, mb, mf));
  document.body.append(back);
  let closed = false;
  function close() {
    if (closed) return;
    closed = true; back.remove();
    const i = modalStack.indexOf(close); if (i >= 0) modalStack.splice(i, 1);
    if (onClose) onClose();
  }
  modalStack.push(close);
  return {
    close,
    setTitle: (...n) => titleEl.replaceChildren(...n.flat(Infinity).filter(x => x != null && x !== false).map(x => x.nodeType ? x : document.createTextNode(String(x)))),
    setBody: n => mb.replaceChildren(...[n].flat(Infinity).filter(x => x != null && x !== false)),
    setFooter: n => mf.replaceChildren(...[n].flat(Infinity).filter(x => x != null && x !== false)),
    el: back,
  };
}
document.addEventListener('keydown', e => { if (e.key === 'Escape' && modalStack.length) modalStack[modalStack.length - 1](); });

function confirmBox(msg, okText = '确定', danger = false) {
  return new Promise(res => {
    let done = false;
    const fin = v => { if (done) return; done = true; m.close(); res(v); };
    const m = modal({
      title: '请确认', body: h('p', { class: 'confirm-msg' }, msg), onClose: () => fin(false),
      footer: [h('button', { class: 'btn', onclick: () => fin(false) }, '取消'),
        h('button', { class: 'btn ' + (danger ? 'danger' : 'primary'), onclick: () => fin(true) }, okText)],
    });
  });
}

/* ===================== 下拉数据(lookups) ===================== */
const REFS = {
  products: p => p.code + ' ' + p.name + (p.spec ? ' (' + p.spec + ')' : ''),
  suppliers: p => p.name + ' (' + p.code + ')',
  customers: p => p.name + ' (' + p.code + ')',
  warehouses: p => p.name + ' (' + p.code + ')',
  users: u => u.real_name,
  categories: c => c.name,
  units: u => u.name,
};
async function loadLookups() { S.L = await api('GET', '/lookups'); }
function refList(name, keepId) {
  const f = REFS[name];
  return (S.L[name] || []).filter(o => o.status !== 0 || o.id == keepId)
    .map(o => ({ id: o.id, text: f(o), search: (f(o) + ' ' + (o.code || '')).toLowerCase(), raw: o }));
}
const refRaw = (name, id) => (S.L[name] || []).find(o => o.id == id);
const refText = (name, id) => { const o = refRaw(name, id); return o ? REFS[name](o) : ''; };

/* ===================== 搜索下拉 ===================== */
function combo({ items, value, onChange, placeholder, disabled }) {
  let cur = value == null || value === '' ? null : value;
  const inp = h('input', { class: 'inp', placeholder: placeholder || '输入关键字搜索', autocomplete: 'off', disabled });
  const list = h('div', { class: 'combo-list' });
  const wrap = h('div', { class: 'combo' }, inp, list);
  const textOf = id => { const it = items(id).find(i => i.id == id); return it ? it.text : ''; };
  let hi = 0;
  function render(filter) {
    list.replaceChildren();
    const f = (filter || '').trim().toLowerCase();
    let n = 0;
    for (const it of items(cur)) {
      if (f && !it.search.includes(f)) continue;
      if (n >= 60) { list.append(h('div', { class: 'combo-empty' }, '… 还有更多,请继续输入缩小范围')); break; }
      const d = h('div', { class: 'combo-it' + (n === hi ? ' hi' : ''), onmousedown: e => { e.preventDefault(); pick(it.id); } }, it.text);
      d._id = it.id; list.append(d); n++;
    }
    if (!n) list.append(h('div', { class: 'combo-empty' }, '无匹配项'));
  }
  function open() {
    const r = inp.getBoundingClientRect();
    list.style.left = r.left + 'px'; list.style.top = (r.bottom + 2) + 'px';
    list.style.minWidth = Math.max(r.width, 240) + 'px'; list.style.display = 'block';
  }
  function pick(id) {
    cur = id; inp.value = textOf(id); list.style.display = 'none';
    if (onChange) onChange(id);
  }
  inp.addEventListener('focus', () => { inp.select(); hi = 0; render(''); open(); });
  inp.addEventListener('input', () => { hi = 0; render(inp.value); open(); });
  inp.addEventListener('keydown', e => {
    const its = [...list.querySelectorAll('.combo-it')];
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault(); hi = Math.max(0, Math.min(its.length - 1, hi + (e.key === 'ArrowDown' ? 1 : -1)));
      its.forEach((x, i) => x.classList.toggle('hi', i === hi)); its[hi] && its[hi].scrollIntoView({ block: 'nearest' });
    } else if (e.key === 'Enter') { e.preventDefault(); if (its[hi]) pick(its[hi]._id); }
  });
  inp.addEventListener('blur', () => {
    list.style.display = 'none';
    if (inp.value.trim() === '' && cur != null) { cur = null; if (onChange) onChange(null); }
    inp.value = textOf(cur);
  });
  window.addEventListener('scroll', () => { list.style.display = 'none'; }, true);
  inp.value = textOf(cur);
  return { el: wrap, input: inp, get: () => cur, set: v => { cur = v == null || v === '' ? null : v; inp.value = textOf(cur); }, setDisabled: b => { inp.disabled = b; } };
}

/* ===================== 表单 ===================== */
// def: {k,label,type:text|number|date|select|ref|area|bool|info|password, ref, options:[[v,t]], req, ph, span, readonly, show(values), hint, def}
function makeField(def, value, onChange) {
  let ctl, get, set;
  const fire = () => onChange && onChange(get());
  const dis = !!def.readonly;
  const t = def.type || 'text';
  if (t === 'ref') {
    const c = combo({ items: keep => refList(def.ref, keep), value, onChange: v => fire(), placeholder: def.ph, disabled: dis });
    ctl = c.el; get = c.get; set = c.set;
  } else if (t === 'select' || t === 'bool') {
    const opts = def.options || [[0, '否'], [1, '是']];
    const s = h('select', { class: 'inp', disabled: dis }, opts.map(([v, tx]) => h('option', { value: String(v) }, tx)));
    s.addEventListener('change', fire);
    get = () => { const o = opts.find(([v]) => String(v) === s.value); return o ? o[0] : s.value; };
    set = v => { s.value = v == null ? String(opts[0][0]) : String(v); };
    ctl = s;
  } else if (t === 'area') {
    const a = h('textarea', { class: 'inp', placeholder: def.ph, readOnly: dis }); a.addEventListener('input', fire);
    get = () => a.value; set = v => { a.value = v == null ? '' : v; }; ctl = a;
  } else if (t === 'info') {
    const d = h('div', { class: 'inp', style: 'background:var(--gray-l);min-height:32px' });
    get = () => undefined; set = v => { d.textContent = v == null ? '' : v; }; ctl = d;
  } else {
    const i = h('input', { class: 'inp', type: t === 'number' ? 'number' : t === 'date' ? 'date' : t === 'password' ? 'password' : 'text', step: t === 'number' ? 'any' : null, placeholder: def.ph, readOnly: dis, autocomplete: t === 'password' ? 'new-password' : 'off' });
    i.addEventListener(t === 'text' || t === 'number' || t === 'password' ? 'input' : 'change', fire);
    get = () => t === 'number' ? (i.value === '' ? null : +i.value) : i.value.trim();
    set = v => { i.value = v == null ? '' : v; }; ctl = i;
  }
  set(value);
  const wrap = h('div', { class: 'fld' + (def.span ? ' span' + def.span : '') },
    def.label ? h('span', { class: 'lab' }, def.label, def.req ? h('i', { class: 'req' }, '*') : null) : null, ctl,
    def.hint ? h('span', { class: 'hint' }, def.hint) : null);
  return { el: wrap, get, set, def };
}
function makeForm(fields, values = {}, onAnyChange) {
  const map = {};
  const refresh = () => { const v = valuesOf(); fields.forEach(f => { map[f.k].el.classList.toggle('hidden', !!f.show && !f.show(v)); }); };
  const valuesOf = () => { const o = {}; for (const f of fields) { const x = map[f.k].get(); if (x !== undefined) o[f.k] = x; } return o; };
  for (const f of fields) {
    const init = values[f.k] !== undefined ? values[f.k] : f.def;
    map[f.k] = makeField(f, init, () => { refresh(); if (onAnyChange) onAnyChange(f.k, valuesOf()); });
  }
  const el = h('div', { class: 'form-grid' }, fields.map(f => map[f.k].el));
  refresh();
  return {
    el, map,
    values() { const v = valuesOf(); fields.forEach(f => { if (f.show && !f.show(v)) delete v[f.k]; }); return v; },
    set(k, v) { map[k].set(v); refresh(); },
  };
}
function formModal({ title, fields, values, okText = '确定', wide, onSubmit, note }) {
  const form = makeForm(fields, values || {});
  const err = h('div', { class: 'form-err' });
  const ok = h('button', { class: 'btn primary' }, okText);
  const m = modal({ title, wide, body: [note ? h('p', { class: 'muted' }, note) : null, form.el, err], footer: [h('button', { class: 'btn', onclick: () => m.close() }, '取消'), ok] });
  ok.onclick = async () => {
    err.textContent = ''; ok.disabled = true;
    try { await onSubmit(form.values()); m.close(); } catch (e) { err.textContent = e.message; } finally { ok.disabled = false; }
  };
  return m;
}

/* ===================== 表格 / 列表 ===================== */
const col = (k, t, o) => Object.assign({ k, t }, o);
const cMoney = (k, t, o) => Object.assign({ k, t, num: true, fmt: r => money(r[k]) }, o);
const cQty = (k, t, o) => Object.assign({ k, t, num: true, fmt: r => fq(r[k]) }, o);
const badge = (map, v) => { const m = map[v] || [String(v), 'gray']; return h('span', { class: 'badge ' + m[1] }, m[0]); };
const cStatus = (map, o) => Object.assign({ k: 'status', t: '状态', fmt: r => badge(map, r.status) }, o);

function table(cols, rows, opts = {}) {
  const thead = h('thead', null, h('tr', null, cols.map(c => h('th', { class: c.num ? 'num' : '', style: c.w ? 'width:' + c.w : null }, c.t))));
  const tbody = h('tbody');
  rows.forEach(r => {
    const tr = h('tr', { class: opts.rowClass ? opts.rowClass(r) : '', onclick: opts.onRow ? () => opts.onRow(r) : null });
    cols.forEach(c => {
      const v = c.fmt ? c.fmt(r) : r[c.k];
      tr.append(h('td', { class: (c.num ? 'num ' : '') + (c.cls || '') }, v == null ? '' : v));
    });
    tbody.append(tr);
  });
  if (!rows.length) tbody.append(h('tr', null, h('td', { colspan: cols.length, class: 'empty' }, opts.empty || '暂无数据')));
  return h('div', { class: 'tbl-wrap' }, h('table', { class: 'tbl' + (opts.onRow ? ' click' : '') }, thead, tbody, opts.foot));
}

// 带筛选、分页的列表。cfg: {filters, initial, columns, fetch(params), onRow, toolbar, pageSize, rowClass, onLoad, empty}
function ListView(cfg) {
  const st = { page: 1, size: cfg.pageSize || 20, total: 0, rows: [], seq: 0, params: {} };
  const fields = {};
  const bar = h('div', { class: 'filters' });
  let timer;
  for (const f of cfg.filters || []) {
    const init = cfg.initial && cfg.initial[f.k] !== undefined ? cfg.initial[f.k] : (f.def !== undefined ? f.def : '');
    st.params[f.k] = init;
    const fld = makeField(Object.assign({}, f), init, v => {
      st.params[f.k] = v === null ? '' : v; st.page = 1;
      clearTimeout(timer); timer = setTimeout(reload, (f.type || 'text') === 'text' ? 350 : 0);
    });
    fields[f.k] = fld; bar.append(fld.el);
  }
  const reset = h('button', { class: 'btn', onclick: () => { for (const f of cfg.filters || []) { fields[f.k].set(f.def !== undefined ? f.def : ''); st.params[f.k] = f.def !== undefined ? f.def : ''; } st.page = 1; reload(); } }, '重置');
  bar.append(h('div', { class: 'fld' }, h('span', { class: 'lab' }, ' '), h('div', { class: 'row' }, reset, h('button', { class: 'btn', onclick: () => reload() }, '刷新'))));
  bar.append(h('div', { class: 'spacer' }));
  for (const t of cfg.toolbar || []) bar.append(h('div', { class: 'fld' }, h('span', { class: 'lab' }, ' '), t));
  const area = h('div');
  const pg = h('div', { class: 'pager' });
  const el = h('div', { class: 'card' }, bar, area, pg);

  async function reload() {
    const my = ++st.seq;
    area.classList.add('loading');
    try {
      const data = await cfg.fetch(Object.assign({}, st.params, { page: st.page, page_size: st.size }));
      if (my !== st.seq) return;
      st.rows = data.items || []; st.total = data.total || 0;
      area.replaceChildren(table(cfg.columns, st.rows, { onRow: cfg.onRow, rowClass: cfg.rowClass, empty: cfg.empty, foot: cfg.foot && cfg.foot(data) }));
      renderPager();
      if (cfg.onLoad) cfg.onLoad(data, st);
    } catch (e) { if (my === st.seq) toast(e.message, 'err'); }
    finally { if (my === st.seq) area.classList.remove('loading'); }
  }
  function renderPager() {
    const pages = Math.max(1, Math.ceil(st.total / st.size));
    const sel = h('select', { class: 'inp', onchange: e => { st.size = +e.target.value; st.page = 1; reload(); } },
      [10, 20, 50, 100].map(n => h('option', { value: n, selected: n === st.size }, n + ' 条/页')));
    pg.replaceChildren(h('span', null, '共 ' + st.total + ' 条'),
      h('button', { class: 'btn sm', disabled: st.page <= 1, onclick: () => { st.page--; reload(); } }, '上一页'),
      h('span', null, st.page + ' / ' + pages),
      h('button', { class: 'btn sm', disabled: st.page >= pages, onclick: () => { st.page++; reload(); } }, '下一页'), sel);
  }
  reload();
  return { el, reload, st };
}

function exportCSV(name, cols, rows) {
  const q = v => '"' + String(v == null ? '' : v).replace(/"/g, '""') + '"';
  const lines = [cols.map(c => q(c.t)).join(',')];
  for (const r of rows) lines.push(cols.map(c => {
    if (c.csv) return q(c.csv(r));
    if (c.k && r[c.k] != null) return q(r[c.k]);
    const v = c.fmt ? c.fmt(r) : ''; return q(typeof v === 'string' ? v : (v && v.textContent) || '');
  }).join(','));
  const blob = new Blob(['﻿' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
  const a = h('a', { href: URL.createObjectURL(blob), download: name + '_' + today() + '.csv' });
  document.body.append(a); a.click(); a.remove();
}
const pageHead = (title, ...extra) => h('div', { class: 'page-head' }, h('h2', null, title), h('div', { class: 'spacer' }), ...extra);

/* ===================== 路由 ===================== */
const PAGES = {};
function go(path, query) { location.hash = '#/' + path.replace(/^\//, '') + (query ? qs(query) : ''); }
function parseHash() {
  const raw = location.hash.replace(/^#\/?/, '');
  const [path, q] = raw.split('?');
  const query = {}; new URLSearchParams(q || '').forEach((v, k) => { query[k] = v; });
  return { path: path || 'dashboard', query };
}
