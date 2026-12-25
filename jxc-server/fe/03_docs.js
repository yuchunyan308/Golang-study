
/* ===================== 基础资料 CRUD ===================== */
const STATUS_EN = { 1: ['启用', 'ok'], 0: ['停用', 'gray'] };
const statusOpt = [[1, '启用'], [0, '停用']];
const statusFilterDef = { k: 'status', label: '状态', type: 'select', options: [['', '全部'], [1, '启用'], [0, '停用']] };
const qFilter = ph => ({ k: 'q', label: '关键字', ph: ph || '编码 / 名称', type: 'text' });

// cfg: {title, path, columns, filters, fields(isNew,row)->defs, ref (刷新 lookups 的名称), extraRow(row,reload)->buttons, wide}
function crudPage(cfg) {
  const root = h('div');
  const lv = ListView({
    filters: cfg.filters || [qFilter(), statusFilterDef],
    columns: cfg.columns.concat([{
      t: '操作', fmt: r => h('span', { class: 'row', style: 'gap:6px;flex-wrap:nowrap' },
        h('button', { class: 'btn sm', onclick: e => { e.stopPropagation(); edit(r); } }, '编辑'),
        cfg.extraRow ? cfg.extraRow(r, () => lv.reload()) : null,
        h('button', { class: 'btn sm danger', onclick: e => { e.stopPropagation(); del(r); } }, '删除')),
    }]),
    fetch: p => api('GET', '/' + cfg.path + qs(p)),
    onRow: edit,
    toolbar: [h('button', { class: 'btn primary', onclick: () => edit(null) }, '+ 新增')],
  });
  async function refreshRefs() { if (cfg.ref) { try { await loadLookups(); } catch (e) { /* ignore */ } } }
  function edit(row) {
    const isNew = !row;
    const m = formModal({
      title: (isNew ? '新增' : '编辑') + cfg.title, wide: cfg.wide, fields: cfg.fields(isNew, row), values: row ? Object.assign({}, row) : (cfg.defaults || {}),
      onSubmit: async v => {
        await api(isNew ? 'POST' : 'PUT', '/' + cfg.path + (isNew ? '' : '/' + row.id), v);
        toast(isNew ? '已新增' : '已保存'); await refreshRefs(); lv.reload();
      },
    });
    if (!isNew && cfg.after) cfg.after(row, m);
  }
  async function del(row) {
    if (!await confirmBox('确定删除这条记录吗?\n如已被单据引用,系统会拒绝删除,请改为「停用」。', '删除', true)) return;
    if (await attempt(() => api('DELETE', '/' + cfg.path + '/' + row.id), '已删除')) { await refreshRefs(); lv.reload(); }
  }
  root.append(pageHead(cfg.title), lv.el);
  return root;
}

/* ===================== 单据编辑器 ===================== */
const ORDER_ST = { 0: ['草稿', 'gray'], 1: ['待审核', 'warn'], 2: ['已审核', 'info'], 3: ['部分完成', 'info'], 4: ['已完成', 'ok'], 5: ['已作废', 'bad'] };
const DOC_ST = { 0: ['草稿', 'gray'], 1: ['待审核', 'warn'], 2: ['已审核', 'ok'], 3: ['已作废', 'bad'] };
const TRANSFER_ST = { 0: ['草稿', 'gray'], 1: ['待审核', 'warn'], 2: ['已调出(在途)', 'info'], 3: ['已调入', 'ok'], 4: ['已作废', 'bad'] };
const CHECK_ST = { 0: ['盘点中', 'gray'], 1: ['待审核', 'warn'], 2: ['已审核', 'ok'], 3: ['已作废', 'bad'] };
const stOptions = m => [['', '全部']].concat(Object.keys(m).map(k => [k, m[k][0]]));

// 明细编辑器。cols: [{k,t,type:product|num|text|date|batchin|batchout|calc|ro|sel, w, step, def, fn, opts, dis(row), req}]
function itemsEditor({ cols, rows, editable, canAdd = true, getWh, getTypeHint, onChange, fixedRows, priceKey }) {
  const wrap = h('div');
  const foot = h('div', { class: 'row', style: 'margin-top:8px' });
  const sumEl = h('b');
  const refreshers = [];

  function calcOf(c, r) { try { return c.fn(r); } catch (e) { return ''; } }
  function recompute() {
    refreshers.forEach(f => f());
    let tot = 0;
    for (const r of rows) {
      const ac = cols.find(c => c.sum);
      if (ac) tot += +calcOf(ac, r) || 0;
    }
    sumEl.textContent = cols.some(c => c.sum) ? '合计金额:' + money(tot) : '';
    if (onChange) onChange();
  }
  function build() {
    refreshers.length = 0;
    const head = h('tr', null, h('th', { style: 'width:36px' }, '#'),
      cols.map(c => h('th', { class: c.num || ['num', 'calc'].includes(c.type) ? 'num' : '', style: c.w ? 'min-width:' + c.w : null }, c.t)),
      editable && !fixedRows ? h('th', { style: 'width:50px' }, '') : null);
    const body = h('tbody');
    rows.forEach((r, i) => body.append(rowEl(r, i)));
    if (!rows.length) body.append(h('tr', null, h('td', { colspan: cols.length + 2, class: 'empty' }, '暂无明细' + (editable && canAdd ? ',点击下方「添加明细」' : ''))));
    wrap.replaceChildren(h('div', { class: 'tbl-wrap' }, h('table', { class: 'tbl' }, h('thead', null, head), body)));
    foot.replaceChildren(...(editable && canAdd && !fixedRows ? [h('button', { class: 'btn sm', onclick: () => { const nr = {}; cols.forEach(c => { if (c.def !== undefined) nr[c.k] = c.def; }); rows.push(nr); build(); recompute(); } }, '+ 添加明细')] : []), h('div', { class: 'spacer' }), sumEl);
    recompute();
  }
  function rowEl(r, i) {
    const tr = h('tr');
    tr.append(h('td', { class: 'muted' }, i + 1));
    for (const c of cols) {
      const td = h('td', { class: ['num', 'calc'].includes(c.type) || c.num ? 'num' : '' });
      const ro = !editable || c.type === 'ro' || c.type === 'calc';
      if (c.type === 'product') {
        if (ro) td.textContent = r.product_code ? r.product_code + ' ' + r.product_name + (r.product_spec ? ' (' + r.product_spec + ')' : '') : refText('products', r.product_id);
        else {
          const cb = combo({
            items: keep => refList('products', keep), value: r.product_id, placeholder: '选择商品',
            onChange: pid => {
              r.product_id = pid; const p = refRaw('products', pid);
              r.product_batch_managed = p ? p.batch_managed : 0; r.product_code = r.product_name = r.product_spec = undefined;
              if (p && c.onPick) c.onPick(r, p);
              build();
            },
          });
          td.append(cb.el);
        }
      } else if (c.type === 'calc') {
        const sp = h('span'); td.append(sp);
        refreshers.push(() => { const v = calcOf(c, r); sp.textContent = c.money === false ? fq(v) : money(v); });
      } else if (ro) {
        const v = c.fmt ? c.fmt(r) : r[c.k];
        td.append(v == null ? '' : (c.k && c.money ? money(v) : (typeof v === 'number' ? fq(v) : v)));
      } else if (c.type === 'sel') {
        const s = h('select', { class: 'inp' }, c.opts.map(([v, t]) => h('option', { value: String(v), selected: String(r[c.k] == null ? c.def : r[c.k]) === String(v) }, t)));
        if (r[c.k] == null) r[c.k] = c.def;
        s.onchange = () => { r[c.k] = +s.value; recompute(); };
        td.append(s);
      } else if (c.type === 'batchout') {
        td.append(batchSelect(r, c));
      } else {
        const bm = c.dis ? c.dis(r) : false;
        const inp = h('input', {
          class: 'inp', type: c.type === 'num' ? 'number' : c.type === 'date' ? 'date' : 'text', step: c.type === 'num' ? (c.step || 'any') : null, min: c.min,
          value: r[c.k] == null ? '' : r[c.k], disabled: bm, placeholder: c.ph, style: c.type === 'num' ? 'text-align:right;min-width:84px' : null,
        });
        inp.oninput = () => { r[c.k] = c.type === 'num' ? (inp.value === '' ? null : +inp.value) : inp.value; recompute(); };
        td.append(inp);
      }
      tr.append(td);
    }
    if (editable && !fixedRows) tr.append(h('td', null, h('button', { class: 'btn sm danger', onclick: () => { rows.splice(i, 1); build(); } }, '删')));
    return tr;
  }
  // 出库类单据的批次下拉:拉取仓库-商品的可用批次
  function batchSelect(r, c) {
    const s = h('select', { class: 'inp' }, h('option', { value: '' }, '自动(先到期先出)'));
    const wh = getWh && getWh();
    if (!r.product_id) { s.disabled = true; return s; }
    if (r.batch_no) s.append(h('option', { value: r.batch_no, selected: true }, r.batch_no));
    if (wh) api('GET', '/stock/batches' + qs({ warehouse_id: wh, product_id: r.product_id })).then(d => {
      const cur = r.batch_no || '';
      s.replaceChildren(h('option', { value: '' }, d.batches.length ? '自动(先到期先出)' : '无库存'),
        d.batches.filter(b => b.batch_no).map(b => h('option', { value: b.batch_no, selected: b.batch_no === cur }, b.batch_no + ' · 可用 ' + fq(b.available_qty) + (b.expire_date ? ' · 到期 ' + b.expire_date : ''))));
      if (cur && !d.batches.some(b => b.batch_no === cur)) s.append(h('option', { value: cur, selected: true }, cur));
      s.value = cur;
      if (!r._hint) { r._hint = 1; }
    }).catch(() => { });
    s.onchange = () => { r.batch_no = s.value; recompute(); };
    return s;
  }
  build();
  return { el: h('div', null, wrap, foot), rows, rebuild: build, recompute };
}

/* ---- 单据弹窗 ----
 cfg: {path,title,stMap,noKey,fields(doc)->defs,cols(doc,ctx)->cols,keep:[],itemKeys:[],newItems:bool(是否新建时可编辑明细),
       extras(doc,ctx)->buttons, canVoid(doc), canDelete, auditText, noSubmit, createOnly:bool(新建只填表头,明细由后端生成)} */
async function openDoc(cfg, id, preset, onChange) {
  let doc = id ? await api('GET', '/' + cfg.path + '/' + id) : null;
  let rows = [];
  const m = modal({ title: cfg.title, xl: true, body: h('div', { class: 'muted' }, '加载中…'), onClose: () => { if (changed && onChange) onChange(); } });
  let changed = false;
  const touch = () => { changed = true; };

  function render() {
    const isNew = !doc;
    const st = doc ? doc.status : 0;
    const editable = isNew || st === 0;
    const stMap = cfg.stMap || DOC_ST;
    rows = doc ? (doc.items || []).map(x => Object.assign({}, x)) : (preset && preset.items ? preset.items.map(x => Object.assign({}, x)) : []);
    const base = Object.assign({}, preset || {}, doc || {});
    const form = makeForm(cfg.fields(doc || {}, isNew).map(f => Object.assign({}, f, { readonly: f.readonly || !editable })), base, () => { if (ed) ed.rebuild(); });
    const ctx = { form, getDoc: () => doc };
    let ed = null;
    const showItems = !(isNew && cfg.createOnly) && !cfg.hideItems;
    if (showItems) {
      ed = itemsEditor({
        cols: cfg.cols(doc, ctx), rows, editable: editable && !cfg.itemsReadonly, canAdd: !cfg.noAdd, fixedRows: cfg.fixedRows && !isNew,
        getWh: () => form.map[cfg.whKey || 'warehouse_id'] ? form.map[cfg.whKey || 'warehouse_id'].get() : null,
      });
    }
    m.setTitle(cfg.title + (doc ? ' ' + doc[cfg.noKey] : '(新建)'), doc ? badge(stMap, st) : null);

    const err = h('div', { class: 'form-err' });
    const payload = () => {
      const v = form.values();
      for (const k of cfg.keep || []) if (base[k] !== undefined && base[k] !== null) v[k] = base[k];
      if (ed) v.items = rows.map(r => { const o = {}; for (const k of cfg.itemKeys) if (r[k] !== undefined && r[k] !== null && r[k] !== '') o[k] = r[k]; return o; });
      return v;
    };
    // 统一的动作执行:成功后用返回的单据刷新
    async function act(fn, okMsg, closeAfter) {
      err.textContent = '';
      try {
        const r = await fn();
        touch(); if (okMsg) toast(okMsg);
        if (closeAfter) { m.close(); return; }
        if (r && typeof r === 'object' && r.id) { doc = r; render(); }
      } catch (e) { err.textContent = e.message; toast(e.message, 'err'); }
    }
    const save = async () => {
      const p = payload();
      if (doc) return api('PUT', '/' + cfg.path + '/' + doc.id, p);
      return api('POST', '/' + cfg.path, p);
    };
    const B = (t, cls, fn) => h('button', { class: 'btn ' + (cls || ''), onclick: fn }, t);
    const foot = [];
    if (doc) foot.push(B('打印', '', () => window.print()));
    const spacer = h('div', { class: 'spacer' }); foot.push(spacer);
    if (editable) {
      if (doc && !cfg.noDelete) foot.push(B('删除', 'danger', async () => { if (await confirmBox('确定删除该草稿?', '删除', true)) act(async () => { await api('DELETE', '/' + cfg.path + '/' + doc.id); return null; }, '已删除', true); }));
      if (doc && cfg.canVoidDraft !== false) foot.push(B('作废', 'danger', async () => { if (await confirmBox('确定作废该单据?', '作废', true)) act(() => api('POST', '/' + cfg.path + '/' + doc.id + '/void'), '已作废'); }));
      foot.push(B(isNew && cfg.createOnly ? '生成' : '保存', cfg.createOnly && isNew ? 'primary' : '', () => act(save, '已保存')));
      if (!cfg.createOnly || !isNew) {
        if (!cfg.noSubmit) foot.push(B('保存并提交', '', () => act(async () => { const d = await save(); return api('POST', '/' + cfg.path + '/' + d.id + '/submit'); }, '已提交,待审核')));
        foot.push(B(cfg.auditText || '保存并审核', 'primary', () => act(async () => { const d = await save(); return api('POST', '/' + cfg.path + '/' + d.id + '/audit'); }, '已审核')));
      }
    } else if (doc) {
      if (st === 1) {
        foot.push(B('驳回', '', () => act(() => api('POST', '/' + cfg.path + '/' + doc.id + '/reject'), '已驳回')));
        foot.push(B('作废', 'danger', async () => { if (await confirmBox('确定作废该单据?', '作废', true)) act(() => api('POST', '/' + cfg.path + '/' + doc.id + '/void'), '已作废'); }));
        foot.push(B(cfg.auditText ? '审核' : '审核通过', 'primary', () => act(() => api('POST', '/' + cfg.path + '/' + doc.id + '/audit'), '已审核')));
      } else if (cfg.canVoid && cfg.canVoid(doc)) {
        foot.push(B('作废', 'danger', async () => { if (await confirmBox('确定作废该单据?', '作废', true)) act(() => api('POST', '/' + cfg.path + '/' + doc.id + '/void'), '已作废'); }));
      }
    }
    if (doc && cfg.extras) for (const b of cfg.extras(doc, { act, reload: async () => { doc = await api('GET', '/' + cfg.path + '/' + doc.id); touch(); render(); }, close: () => m.close(), onChange: touch })) if (b) foot.splice(foot.indexOf(spacer) + 1, 0, b);

    const info = doc ? h('div', { class: 'doc-info' },
      h('span', null, '制单:' + (doc.created_by_name || '-') + ' ' + dt(doc.created_at)),
      doc.audit_by_name ? h('span', null, '审核:' + doc.audit_by_name + ' ' + dt(doc.audit_time)) : null,
      doc.total_amount != null ? h('span', null, '单据金额:' + money(doc.total_amount)) : null,
      doc.tax_amount ? h('span', null, '其中税额:' + money(doc.tax_amount)) : null) : null;
    m.setBody([cfg.banner ? cfg.banner(doc) : null, form.el, info,
      showItems ? [h('div', { class: 'items-title' }, '明细'), ed.el] : (cfg.createHint ? h('p', { class: 'muted' }, cfg.createHint) : null), err]);
    m.setFooter(foot);
    cfg.afterRender && cfg.afterRender(doc, ctx, m);
  }
  render();
  return m;
}

/* ---- 单据列表页 ---- */
function docPage(cfg) {
  const root = h('div');
  const lv = ListView({
    filters: [qFilter('单号 / 往来单位')].concat(cfg.filters || [], [
      { k: 'status', label: '状态', type: 'select', options: stOptions(cfg.stMap || DOC_ST) },
      { k: 'date_from', label: '日期从', type: 'date' }, { k: 'date_to', label: '到', type: 'date' }]),
    initial: parseHash().query,
    columns: cfg.columns,
    fetch: p => api('GET', '/' + cfg.path + qs(p)),
    onRow: r => openDoc(cfg, r.id, null, () => lv.reload()),
    toolbar: [h('button', { class: 'btn primary', onclick: () => openDoc(cfg, null, cfg.preset ? cfg.preset() : null, () => lv.reload()) }, '+ 新建' + cfg.title)],
  });
  root.append(pageHead(cfg.title + '管理'), lv.el);
  const q = parseHash().query;
  if (q.open) openDoc(cfg, +q.open, null, () => lv.reload());
  return root;
}

// 从其他页面直接打开某单据
function openDocById(cfg, id, cb) { return openDoc(cfg, id, null, cb); }
