
/* ===================== 报表 ===================== */
// 通用报表页:filters 定义筛选,load(params)->{items,totals}
function reportPage({ title, sub, filters, initial, cols, load, totalsRow, name }) {
  const params = Object.assign({}, initial || {});
  const body = h('div'); const bar = h('div', { class: 'filters' });
  const fields = {};
  for (const d of filters) {
    const fl = makeField(d, params[d.k] !== undefined ? params[d.k] : d.def, v => { params[d.k] = v === null ? '' : v; if (d.reload !== false) { clearTimeout(bar._t); bar._t = setTimeout(run, d.type === 'text' || !d.type ? 350 : 0); } });
    fields[d.k] = fl; bar.append(fl.el);
    if (params[d.k] === undefined) params[d.k] = d.def !== undefined ? d.def : '';
  }
  let data = { items: [] };
  const exp = h('button', { class: 'btn', onclick: () => exportCSV(name || title, cols, data.items) }, '导出 CSV');
  bar.append(h('div', { class: 'fld' }, h('span', { class: 'lab' }, ' '), h('div', { class: 'row' }, h('button', { class: 'btn primary', onclick: () => run() }, '查询'), exp)));
  let seq = 0;
  async function run() {
    const my = ++seq; body.classList.add('loading');
    try {
      const d = await load(params); if (my !== seq) return; data = d;
      const foot = totalsRow && d.totals ? h('tfoot', null, h('tr', null, totalsRow(d.totals, cols).map(c => h('td', { class: c.num ? 'num' : '' }, c.v)))) : null;
      body.replaceChildren(table(cols, d.items, { foot, empty: '所选范围内没有数据' }));
    } catch (e) { toast(e.message, 'err'); } finally { if (my === seq) body.classList.remove('loading'); }
  }
  run();
  return h('div', null, pageHead(title, sub ? h('span', { class: 'sub' }, sub) : null), h('div', { class: 'card' }, bar, body));
}
const monthRange = () => [{ k: 'date_from', label: '日期从', type: 'date', def: monthStart() }, { k: 'date_to', label: '到', type: 'date', def: today() }];
// 合计行:按 cols 取 totals 里的同名字段
const footBy = (map, label) => (t, cols) => cols.map((c, i) => ({ num: c.num, v: i === 0 ? label || '合计' : (map[c.k] ? (c.fmtT ? c.fmtT(t[map[c.k]]) : money(t[map[c.k]])) : '') }));
const qtyT = v => fq(v);

PAGES['report-stock'] = () => reportPage({
  title: '收发存汇总', sub: '数据来自库存流水;周转次数 = 发出金额 ÷ 平均库存金额', name: '收发存汇总',
  filters: monthRange().concat([f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' }), f('category_id', '分类', 'ref', { ref: 'categories' }), qFilter('商品')]),
  cols: [col('code', '编码'), col('name', '商品'), col('spec', '规格'), col('unit_name', '单位'), cQty('opening_qty', '期初数量'), cMoney('opening_amount', '期初金额'), cQty('in_qty', '本期收入'), cMoney('in_amount', '收入金额'),
    cQty('out_qty', '本期发出'), cMoney('out_amount', '发出金额'), cQty('closing_qty', '期末数量'), cMoney('closing_amount', '期末金额'), col('turnover', '周转次数', { num: true })],
  load: p => api('GET', '/reports/stock-summary' + qs(p)),
  totalsRow: footBy({ opening_amount: 'opening_amount', in_amount: 'in_amount', out_amount: 'out_amount', closing_amount: 'closing_amount' }),
});

function tradeReportPage(sales) {
  const noun = sales ? '销售' : '采购';
  const gOpts = [['product', '按商品'], [sales ? 'customer' : 'supplier', sales ? '按客户' : '按供应商'], ['day', '按日'], ['month', '按月']];
  const cols = [col('code', '编码/期间', { fmt: r => r.code || r.key }), col('name', '名称'), cQty('qty', '总数量'), cMoney('amount', '总金额'), cQty('return_qty', '退货数量'), cMoney('return_amount', '退货金额'), cQty('net_qty', '净数量'), cMoney('net_amount', '净金额')]
    .concat(sales ? [cMoney('net_cost', '成本'), cMoney('profit', '毛利'), col('margin', '毛利率', { num: true, fmt: r => pct(r.margin) })] : []);
  return reportPage({
    title: noun + '汇总', sub: '已审核单据,已扣除退货', name: noun + '汇总',
    filters: monthRange().concat([f('group', '分组', 'select', { options: gOpts, def: 'product' }), f('product_id', '商品', 'ref', { ref: 'products' }),
      sales ? f('customer_id', '客户', 'ref', { ref: 'customers' }) : f('supplier_id', '供应商', 'ref', { ref: 'suppliers' })]),
    cols, load: p => api('GET', '/reports/' + (sales ? 'sales' : 'purchases') + qs(p)),
    totalsRow: (t, cs) => cs.map((c, i) => ({ num: c.num, v: i === 0 ? '合计' : c.k === 'net_qty' ? fq(t.net_qty) : c.k === 'net_amount' ? money(t.net_amount) : c.k === 'net_cost' ? money(t.net_cost) : c.k === 'profit' ? money(t.profit) : '' })),
  });
}
PAGES['report-sales'] = () => tradeReportPage(true);
PAGES['report-purchases'] = () => tradeReportPage(false);
PAGES['report-aging'] = () => reportPage({
  title: '账龄分析', sub: '按到期日起算的逾期天数分段,未到期单列', name: '账龄分析',
  filters: [f('type', '类型', 'select', { options: [['receivable', '应收账款(客户)'], ['payable', '应付账款(供应商)']], def: 'receivable' })],
  cols: [col('code', '编码'), col('name', '往来单位'), cMoney('not_due', '未到期'), cMoney('d1_30', '逾期 1-30 天'), cMoney('d31_60', '31-60 天'), cMoney('d61_90', '61-90 天'), cMoney('d90_plus', '90 天以上'), cMoney('total', '合计')],
  load: p => api('GET', '/reports/aging' + qs(p)),
  totalsRow: footBy({ not_due: 'not_due', d1_30: 'd1_30', d31_60: 'd31_60', d61_90: 'd61_90', d90_plus: 'd90_plus', total: 'total' }),
});
PAGES['report-expiring'] = () => reportPage({
  title: '临期 / 过期批次', sub: '展示库存大于 0 且到期日在所选天数内(含已过期)的批次', name: '临期批次',
  filters: [f('days', '未来天数', 'number', { def: 30 })],
  cols: [col('product_code', '商品编码'), col('product_name', '商品'), col('warehouse_name', '仓库'), col('batch_no', '批次'), cQty('qty', '库存'), col('expire_date', '到期日'),
    col('days_left', '剩余天数', { num: true, fmt: r => r.days_left < 0 ? h('span', { class: 'badge bad' }, '已过期 ' + (-r.days_left) + ' 天') : h('span', { class: 'badge ' + (r.days_left <= 7 ? 'warn' : 'info') }, r.days_left + ' 天') })],
  load: p => api('GET', '/reports/expiring' + qs(p)),
});

/* ===================== 看板 ===================== */
function barChart(trend) {
  const W = 720, H = 220, L = 52, B = 26, T = 10, R = 8;
  const max = Math.max(1, ...trend.map(t => Math.max(t.sales, t.purchase)));
  const step = Math.pow(10, Math.floor(Math.log10(max))); const top = Math.ceil(max / step) * step || 1;
  const iw = W - L - R, ih = H - T - B, gw = iw / trend.length, bw = Math.min(14, gw / 2.6);
  const svg = sv('svg', { viewBox: `0 0 ${W} ${H}`, width: '100%', role: 'img', 'aria-label': '近14天销售与采购趋势' });
  for (let i = 0; i <= 4; i++) {
    const y = T + ih - ih * i / 4, v = top * i / 4;
    svg.append(sv('line', { x1: L, x2: W - R, y1: y, y2: y, stroke: 'var(--line)', 'stroke-width': 1 }), sv('text', { x: L - 6, y: y + 4, 'text-anchor': 'end', 'font-size': 11, fill: 'var(--muted)' }, v >= 10000 ? (v / 10000) + '万' : v));
  }
  trend.forEach((t, i) => {
    const cx = L + gw * i + gw / 2;
    [[t.sales, 'var(--pri)', -bw - 1, '销售'], [t.purchase, '#f59e0b', 1, '采购']].forEach(([v, c, dx, nm]) => {
      const bh = ih * v / top;
      const r = sv('rect', { x: cx + dx, y: T + ih - bh, width: bw, height: Math.max(bh, v > 0 ? 1 : 0), rx: 2, fill: c }, sv('title', {}, t.date + ' ' + nm + ' ' + money(v)));
      svg.append(r);
    });
    if (i % 2 === 0 || trend.length < 8) svg.append(sv('text', { x: cx, y: H - 8, 'text-anchor': 'middle', 'font-size': 11, fill: 'var(--muted)' }, t.date.slice(5)));
  });
  return svg;
}
PAGES.dashboard = () => {
  const root = h('div', null, pageHead('工作台', h('span', { class: 'sub' }, '欢迎,' + (S.user ? S.user.real_name : ''))));
  const body = h('div', { class: 'muted' }, '加载中…'); root.append(body);
  api('GET', '/dashboard').then(d => {
    const k = (t, v, s, link) => h('div', { class: 'kpi' + (link ? ' link' : ''), onclick: link ? () => go(link) : null }, h('div', { class: 't' }, t), h('div', { class: 'v' }, v), s ? h('div', { class: 's' }, s) : null);
    const kpis = h('div', { class: 'kpis' },
      k('本月销售(净)', money(d.month.sales), '今日 ' + money(d.today.sales), 'report-sales'), k('本月采购(净)', money(d.month.purchase), '今日 ' + money(d.today.purchase), 'report-purchases'),
      k('本月毛利', money(d.month.profit), d.month.sales ? '毛利率 ' + pct(d.month.profit / d.month.sales) : ''), k('库存金额', money(d.stock.value), '库存总量 ' + fq(d.stock.qty), 'stock-balances'),
      k('应收账款', money(d.finance.receivable), '其中逾期 ' + money(d.finance.receivable_overdue), 'receivables'), k('应付账款', money(d.finance.payable), '其中逾期 ' + money(d.finance.payable_overdue), 'payables'),
      k('低库存商品', d.stock.low_count + ' 个', '低于安全库存', 'stock-balances?low=1'), k('临期批次', d.stock.expiring_count + ' 个', '30 天内到期', 'report-expiring'));
    const PEND = [['purchase_orders', '采购订单', 'purchase-orders'], ['purchase_receipts', '采购入库', 'purchase-receipts'], ['purchase_returns', '采购退货', 'purchase-returns'], ['sales_orders', '销售订单', 'sales-orders'],
      ['sales_deliveries', '销售发货', 'sales-deliveries'], ['sales_returns', '销售退货', 'sales-returns'], ['stock_transfers', '调拨单', 'stock-transfers'], ['stock_checks', '盘点单', 'stock-checks'], ['stock_adjusts', '报损报溢', 'stock-adjusts'], ['payments', '收付款', 'payments']];
    const pend = PEND.filter(([key]) => d.pending_audit[key] > 0);
    const chart = h('div', { class: 'card' }, h('h3', null, '近 14 天走势(销售出库 / 采购入库金额)'), h('div', { class: 'legend' }, h('span', null, h('i', { style: 'background:var(--pri)' }), '销售'), h('span', null, h('i', { style: 'background:#f59e0b' }), '采购')), barChart(d.trend));
    const side = h('div', null,
      h('div', { class: 'card' }, h('h3', null, '待审核单据'), pend.length ? pend.map(([key, name, path]) => h('span', { class: 'chip', onclick: () => go(path, { status: 1 }) }, name, h('b', null, d.pending_audit[key]))) : h('span', { class: 'muted' }, '没有待审核单据 🎉')),
      h('div', { class: 'card' }, h('h3', null, '库存预警'), d.low_items.length ? h('ul', { class: 'list-plain' }, d.low_items.map(x => h('li', null, h('span', null, x.code + ' ' + x.name), h('span', { class: 'spacer' }), h('span', { class: 'neg' }, fq(x.qty) + ' / ' + fq(x.safe_stock))))) : h('span', { class: 'muted' }, '库存充足')));
    const bottom = h('div', { class: 'grid2' },
      h('div', { class: 'card' }, h('h3', null, '近 30 天畅销商品 Top5'), table([col('code', '编码'), col('name', '商品'), cQty('qty', '数量'), cMoney('amount', '金额')], d.top_products, { empty: '暂无销售数据' })),
      h('div', { class: 'card' }, h('h3', null, '最近操作'), h('ul', { class: 'list-plain' }, d.recent_logs.length ? d.recent_logs.map(l => h('li', null, h('span', { class: 'muted', style: 'min-width:92px' }, dt(l.created_at).slice(5)), h('span', null, (l.user_name || '') + ' ' + l.action + ' ' + (l.detail || '')))) : h('li', { class: 'muted' }, '暂无'))));
    body.replaceWith(h('div', null, kpis, h('div', { class: 'grid2' }, chart, side), bottom));
  }).catch(e => { body.textContent = e.message; });
  return root;
};
