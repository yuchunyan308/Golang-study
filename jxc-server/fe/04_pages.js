
/* ===================== 基础资料页面 ===================== */
const f = (k, label, type, o) => Object.assign({ k, label, type }, o);
const bm = r => r.product_batch_managed ? 0 : 1; // 非批次商品禁用批次输入
const noBatch = r => !r.product_id ? true : !(+r.product_batch_managed);
const pNum = (k, t, o) => Object.assign({ k, t, type: 'num', w: '90px' }, o);
const PRODUCT_COL = { k: 'product_id', t: '商品', type: 'product', w: '230px' };
const amtCalc = (disc) => ({ t: '金额', type: 'calc', sum: true, fn: r => r2((+r.qty || 0) * (+r.price || 0) * (disc ? (+r.discount_rate || 1) : 1)) });

PAGES.users = () => crudPage({
  title: '用户', path: 'users', ref: 'users', wide: false,
  columns: [col('username', '登录名'), col('real_name', '姓名'), col('dept', '部门'), col('phone', '电话'), cStatus(STATUS_EN)],
  fields: isNew => [f('username', '登录名', 'text', { req: 1, readonly: !isNew }), f('real_name', '姓名', 'text', { req: 1 }), f('dept', '部门', 'text'), f('phone', '电话', 'text'),
    isNew ? f('password', '初始密码', 'password', { hint: '不填则为 123456', ph: '至少 6 位' }) : null,
    f('status', '状态', 'select', { options: statusOpt, def: 1 })].filter(Boolean),
  extraRow: r => h('button', { class: 'btn sm', onclick: e => { e.stopPropagation(); resetPw(r); } }, '重置密码'),
});
function resetPw(u) {
  formModal({
    title: '重置密码:' + u.username, fields: [f('password', '新密码', 'password', { req: 1, ph: '至少 6 位' })],
    onSubmit: async v => { await api('POST', '/users/' + u.id + '/reset-password', { password: v.password }); toast('密码已重置'); },
  });
}
PAGES.warehouses = () => crudPage({
  title: '仓库', path: 'warehouses', ref: 'warehouses',
  columns: [col('code', '编码'), col('name', '名称'), col('address', '地址'), col('manager_name', '负责人'), cStatus(STATUS_EN)],
  fields: () => [f('code', '仓库编码', 'text', { req: 1 }), f('name', '仓库名称', 'text', { req: 1 }), f('address', '地址', 'text'), f('manager_id', '负责人', 'ref', { ref: 'users' }), f('status', '状态', 'select', { options: statusOpt, def: 1 })],
});
PAGES.categories = () => crudPage({
  title: '商品分类', path: 'categories', ref: 'categories', filters: [qFilter('分类名称')],
  columns: [col('name', '名称'), col('parent_name', '上级分类'), col('sort', '排序', { num: true })],
  fields: (isNew, row) => [f('name', '分类名称', 'text', { req: 1 }), f('parent_id', '上级分类', 'ref', { ref: 'categories' }), f('sort', '排序', 'number', { def: 0 })],
});
PAGES.units = () => crudPage({
  title: '计量单位', path: 'units', ref: 'units', filters: [qFilter('单位名称')],
  columns: [col('name', '名称')], fields: () => [f('name', '单位名称', 'text', { req: 1 })],
});
PAGES.products = () => crudPage({
  title: '商品', path: 'products', ref: 'products', wide: true,
  filters: [qFilter('编码 / 名称 / 条码'), f('category_id', '分类', 'ref', { ref: 'categories' }), statusFilterDef],
  columns: [col('code', '编码'), col('name', '名称'), col('spec', '规格'), col('category_name', '分类'), col('unit_name', '单位'),
    cMoney('cost_price', '参考成本'), cMoney('sale_price', '售价'), cQty('stock_qty', '库存'),
    { t: '批次', fmt: r => r.batch_managed ? '是' : '' }, cStatus(STATUS_EN)],
  fields: () => [f('code', '商品编码', 'text', { req: 1 }), f('name', '商品名称', 'text', { req: 1 }), f('spec', '规格型号', 'text'),
    f('category_id', '分类', 'ref', { ref: 'categories', req: 1 }), f('base_unit_id', '基本单位', 'ref', { ref: 'units', req: 1 }), f('barcode', '条码', 'text'),
    f('cost_price', '参考成本价', 'number', { def: 0 }), f('sale_price', '销售价', 'number', { def: 0 }),
    f('safe_stock', '安全库存', 'number', { def: 0, hint: '低于该值在看板预警,0 不预警' }), f('max_stock', '最大库存', 'number', { def: 0 }),
    f('batch_managed', '批次/保质期管理', 'select', { options: [[0, '否'], [1, '是']], def: 0, hint: '开启后入库须有批次号,出库按先到期先出' }),
    f('status', '状态', 'select', { options: statusOpt, def: 1 })],
  extraRow: r => h('button', { class: 'btn sm', onclick: e => { e.stopPropagation(); productUnits(r); } }, '多单位'),
});
async function productUnits(p) {
  const holder = h('div');
  const m = modal({ title: '多单位换算:' + p.name, wide: true, body: holder });
  async function load() {
    const d = await api('GET', '/product-units' + qs({ product_id: p.id, page_size: 100 }));
    holder.replaceChildren(h('p', { class: 'muted' }, '基本单位:' + (p.unit_name || '') + '。换算率 = 1 个该单位等于多少基本单位。'),
      table([col('unit_name', '单位'), cQty('ratio', '换算率'), { t: '采购', fmt: r => r.is_purchase ? '✓' : '' }, { t: '销售', fmt: r => r.is_sale ? '✓' : '' },
        { t: '', fmt: r => h('button', { class: 'btn sm danger', onclick: async () => { if (await attempt(() => api('DELETE', '/product-units/' + r.id), '已删除')) load(); } }, '删除') }], d.items),
      h('div', { class: 'items-title' }, '新增换算'));
    const form = makeForm([f('unit_id', '单位', 'ref', { ref: 'units', req: 1 }), f('ratio', '换算率', 'number', { req: 1, def: 1 }),
      f('is_purchase', '用于采购', 'select', { options: [[1, '是'], [0, '否']], def: 1 }), f('is_sale', '用于销售', 'select', { options: [[1, '是'], [0, '否']], def: 1 })]);
    holder.append(form.el, h('div', { style: 'margin-top:10px' }, h('button', { class: 'btn primary', onclick: async () => { if (await attempt(() => api('POST', '/product-units', Object.assign({ product_id: p.id }, form.values())), '已添加')) load(); } }, '添加')));
  }
  load().catch(e => toast(e.message, 'err'));
}
PAGES.suppliers = () => crudPage({
  title: '供应商', path: 'suppliers', ref: 'suppliers', wide: true,
  columns: [col('code', '编码'), col('name', '名称'), col('contact', '联系人'), col('phone', '电话'), col('settle_days', '账期(天)', { num: true }), cMoney('payable_balance', '应付余额'), cStatus(STATUS_EN)],
  fields: () => [f('code', '供应商编码', 'text', { req: 1 }), f('name', '供应商名称', 'text', { req: 1 }), f('contact', '联系人', 'text'), f('phone', '电话', 'text'),
    f('address', '地址', 'text', { span: 2 }), f('tax_no', '税号', 'text'), f('bank_account', '银行账号', 'text'), f('settle_days', '账期(天)', 'number', { def: 0 }), f('status', '状态', 'select', { options: statusOpt, def: 1 })],
});
PAGES.customers = () => crudPage({
  title: '客户', path: 'customers', ref: 'customers', wide: true,
  columns: [col('code', '编码'), col('name', '名称'), col('contact', '联系人'), col('phone', '电话'), cMoney('credit_limit', '信用额度'), col('settle_days', '账期(天)', { num: true }), cMoney('receivable_balance', '应收余额'), cStatus(STATUS_EN)],
  fields: () => [f('code', '客户编码', 'text', { req: 1 }), f('name', '客户名称', 'text', { req: 1 }), f('contact', '联系人', 'text'), f('phone', '电话', 'text'),
    f('address', '地址', 'text', { span: 2 }), f('tax_no', '税号', 'text'), f('credit_limit', '信用额度', 'number', { def: 0, hint: '0 = 不限制' }), f('settle_days', '账期(天)', 'number', { def: 0 }),
    f('salesman_id', '业务员', 'ref', { ref: 'users' }), f('status', '状态', 'select', { options: statusOpt, def: 1 })],
});

/* ===================== 采购 ===================== */
const dateCol = (k, t) => col(k, t || '日期');
const noCol = k => col(k, '单号', { fmt: r => h('b', null, r[k]) });
const unitNote = '数量单位均为商品的基本单位';

const CFG = {};
CFG.po = {
  path: 'purchase-orders', title: '采购订单', noKey: 'order_no', stMap: ORDER_ST,
  keep: [], itemKeys: ['product_id', 'qty', 'price', 'tax_rate'],
  fields: () => [f('supplier_id', '供应商', 'ref', { ref: 'suppliers', req: 1 }), f('order_date', '订单日期', 'date', { def: today(), req: 1 }), f('expect_date', '期望到货', 'date'),
    f('buyer_id', '采购员', 'ref', { ref: 'users', def: S.user && S.user.id }), f('remark', '备注', 'text', { span: 2 })],
  cols: doc => [PRODUCT_COL, pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }), pNum('tax_rate', '税率%', { def: 0, w: '70px' }), amtCalc(false),
    doc && doc.id ? { t: '已入库', type: 'ro', fmt: r => fq(r.received_qty), num: true } : null].filter(Boolean).map(c => c.k === 'product_id' ? Object.assign({}, c, { onPick: (r, p) => { r.price = p.cost_price || 0; if (!r.qty) r.qty = 1; } }) : c),
  extras: (doc, x) => {
    const out = [];
    if (doc.status === 2 || doc.status === 3) {
      out.push(h('button', { class: 'btn', onclick: async () => { if (await confirmBox('结束订单后不再继续收货,确定?', '结束订单')) x.act(() => api('POST', '/purchase-orders/' + doc.id + '/close'), '订单已结束'); } }, '结束订单'));
      out.push(h('button', { class: 'btn ok', onclick: () => pickWarehouse('生成采购入库单', async wh => { const r = await api('POST', '/purchase-orders/' + doc.id + '/make-receipt', { warehouse_id: wh }); x.onChange(); x.close(); toast('已生成入库单草稿 ' + r.receipt_no); openDoc(CFG.pr, r.id, null, () => { }); }) }, '生成入库单'));
    }
    return out;
  },
};
CFG.pr = {
  path: 'purchase-receipts', title: '采购入库单', noKey: 'receipt_no', keep: ['order_id'], whKey: 'warehouse_id',
  itemKeys: ['order_item_id', 'product_id', 'batch_no', 'produce_date', 'expire_date', 'qty', 'price'],
  fields: doc => [doc.order_no ? f('order_no_show', '来源订单', 'info', { def: doc.order_no }) : null, f('supplier_id', '供应商', 'ref', { ref: 'suppliers', req: 1 }),
    f('warehouse_id', '入库仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() }), f('receipt_date', '入库日期', 'date', { def: today(), req: 1 }), f('remark', '备注', 'text', { span: 2 })].filter(Boolean),
  cols: () => [Object.assign({ onPick: (r, p) => { r.price = p.cost_price || 0; if (!r.qty) r.qty = 1; } }, PRODUCT_COL),
    { k: 'batch_no', t: '批次号', type: 'text', w: '110px', dis: noBatch, ph: '批次商品必填' }, { k: 'produce_date', t: '生产日期', type: 'date', w: '130px', dis: noBatch }, { k: 'expire_date', t: '到期日', type: 'date', w: '130px', dis: noBatch },
    pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }), amtCalc(false)],
  extras: (doc, x) => doc.status === 2 ? [h('button', { class: 'btn', onclick: async () => { const r = await attempt(() => api('POST', '/purchase-receipts/' + doc.id + '/make-return')); if (r) { x.onChange(); x.close(); toast('已生成采购退货单草稿'); openDoc(CFG.prt, r.id, null, () => { }); } } }, '生成退货单')] : [],
};
CFG.prt = {
  path: 'purchase-returns', title: '采购退货单', noKey: 'return_no', keep: ['receipt_id'], whKey: 'warehouse_id',
  itemKeys: ['receipt_item_id', 'product_id', 'batch_no', 'qty', 'price'],
  fields: doc => [doc.receipt_no ? f('rn', '来源入库单', 'info', { def: doc.receipt_no }) : null, f('supplier_id', '供应商', 'ref', { ref: 'suppliers', req: 1 }),
    f('warehouse_id', '出库仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() }), f('return_date', '退货日期', 'date', { def: today(), req: 1 }), f('reason', '退货原因', 'text', { span: 2 }), f('remark', '备注', 'text')].filter(Boolean),
  cols: () => [Object.assign({ onPick: (r, p) => { r.price = p.cost_price || 0; if (!r.qty) r.qty = 1; } }, PRODUCT_COL), { k: 'batch_no', t: '批次', type: 'batchout', w: '190px' }, pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }), amtCalc(false)],
};
function defWh() { const w = (S.L.warehouses || []).find(x => x.status !== 0); return w ? w.id : null; }
function pickWarehouse(title, onOk) {
  formModal({ title, okText: '生成', fields: [f('warehouse_id', '仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() })], onSubmit: v => { if (!v.warehouse_id) throw new Error('请选择仓库'); return onOk(v.warehouse_id); } });
}

const partnerCol = (k, t) => col(k, t);
PAGES['purchase-orders'] = () => docPage(Object.assign({}, CFG.po, {
  filters: [f('supplier_id', '供应商', 'ref', { ref: 'suppliers' })],
  columns: [noCol('order_no'), col('order_date', '日期'), col('supplier_name', '供应商'), col('buyer_name', '采购员'), cMoney('total_amount', '金额'), col('item_count', '行数', { num: true }), cStatus(ORDER_ST)],
}));
PAGES['purchase-receipts'] = () => docPage(Object.assign({}, CFG.pr, {
  filters: [f('supplier_id', '供应商', 'ref', { ref: 'suppliers' }), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' })],
  columns: [noCol('receipt_no'), col('receipt_date', '日期'), col('supplier_name', '供应商'), col('warehouse_name', '仓库'), col('order_no', '来源订单'), cMoney('total_amount', '金额'), cStatus(DOC_ST)],
}));
PAGES['purchase-returns'] = () => docPage(Object.assign({}, CFG.prt, {
  filters: [f('supplier_id', '供应商', 'ref', { ref: 'suppliers' }), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' })],
  columns: [noCol('return_no'), col('return_date', '日期'), col('supplier_name', '供应商'), col('warehouse_name', '仓库'), col('receipt_no', '来源入库单'), cMoney('total_amount', '金额'), cStatus(DOC_ST)],
}));

/* ===================== 销售 ===================== */
CFG.so = {
  path: 'sales-orders', title: '销售订单', noKey: 'order_no', stMap: ORDER_ST, keep: [], whKey: 'warehouse_id',
  itemKeys: ['product_id', 'qty', 'price', 'discount_rate', 'tax_rate'],
  banner: doc => doc && doc.status === 2 ? h('div', { class: 'callout info' }, '订单审核后会按「发货仓库」锁定库存(先到期先出),发货时释放锁定并扣减库存。') : null,
  fields: () => [f('customer_id', '客户', 'ref', { ref: 'customers', req: 1 }), f('order_date', '订单日期', 'date', { def: today(), req: 1 }), f('delivery_date', '交货日期', 'date'),
    f('warehouse_id', '发货仓库', 'ref', { ref: 'warehouses', def: defWh(), hint: '审核时按此仓库锁定库存' }), f('salesman_id', '业务员', 'ref', { ref: 'users', def: S.user && S.user.id }), f('quote_no', '报价单号', 'text'), f('remark', '备注', 'text', { span: 2 })],
  cols: doc => [Object.assign({ onPick: (r, p) => { r.price = p.sale_price || 0; r.discount_rate = 1; if (!r.qty) r.qty = 1; } }, PRODUCT_COL), pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }),
    pNum('discount_rate', '折扣率', { def: 1, w: '70px', step: '0.01' }), pNum('tax_rate', '税率%', { def: 0, w: '70px' }), amtCalc(true)]
    .concat(doc && doc.id ? [{ t: '已锁定', type: 'ro', num: true, fmt: r => fq(r.locked_qty) }, { t: '已发货', type: 'ro', num: true, fmt: r => fq(r.shipped_qty) }] : []),
  extras: (doc, x) => {
    const out = [];
    if (doc.status === 2 || doc.status === 3) {
      out.push(h('button', { class: 'btn', onclick: async () => { if (await confirmBox('结束订单会释放未发货部分锁定的库存,确定?', '结束订单')) x.act(() => api('POST', '/sales-orders/' + doc.id + '/close'), '订单已结束'); } }, '结束订单'));
      out.push(h('button', { class: 'btn ok', onclick: async () => { const r = await attempt(() => api('POST', '/sales-orders/' + doc.id + '/make-delivery', {})); if (r) { x.onChange(); x.close(); toast('已生成发货单草稿 ' + r.delivery_no); openDoc(CFG.sd, r.id, null, () => { }); } } }, '生成发货单'));
    }
    return out;
  },
};
CFG.sd = {
  path: 'sales-deliveries', title: '销售发货单', noKey: 'delivery_no', keep: ['order_id'], whKey: 'warehouse_id',
  itemKeys: ['order_item_id', 'product_id', 'batch_no', 'qty', 'price'],
  banner: doc => !doc || doc.status < 2 ? h('div', { class: 'callout info' }, '批次选「自动」时,系统按先到期先出分配库存,必要时自动拆分成多行。审核时检查客户信用额度与逾期欠款。') : null,
  fields: doc => [doc.order_no ? f('on', '来源订单', 'info', { def: doc.order_no }) : null, f('customer_id', '客户', 'ref', { ref: 'customers', req: 1 }),
    f('warehouse_id', '出库仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() }), f('delivery_date', '发货日期', 'date', { def: today(), req: 1 }), f('logistics_no', '物流单号', 'text'), f('remark', '备注', 'text', { span: 2 })].filter(Boolean),
  cols: doc => [Object.assign({ onPick: (r, p) => { r.price = p.sale_price || 0; if (!r.qty) r.qty = 1; } }, PRODUCT_COL), { k: 'batch_no', t: '批次', type: 'batchout', w: '190px' }, pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }), amtCalc(false)]
    .concat(doc && doc.status === 2 ? [{ t: '成本价', type: 'ro', num: true, fmt: r => money(r.cost_price) }] : []),
  extras: (doc, x) => doc.status === 2 ? [h('button', { class: 'btn', onclick: async () => { const r = await attempt(() => api('POST', '/sales-deliveries/' + doc.id + '/make-return')); if (r) { x.onChange(); x.close(); toast('已生成销售退货单草稿'); openDoc(CFG.srt, r.id, null, () => { }); } } }, '生成退货单')] : [],
};
CFG.srt = {
  path: 'sales-returns', title: '销售退货单', noKey: 'return_no', keep: ['delivery_id'], whKey: 'warehouse_id',
  itemKeys: ['delivery_item_id', 'product_id', 'batch_no', 'qty', 'price', 'resellable'],
  fields: doc => [doc.delivery_no ? f('dn', '来源发货单', 'info', { def: doc.delivery_no }) : null, f('customer_id', '客户', 'ref', { ref: 'customers', req: 1 }),
    f('warehouse_id', '退回仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() }), f('return_date', '退货日期', 'date', { def: today(), req: 1 }), f('reason', '退货原因', 'text', { span: 2 }), f('remark', '备注', 'text')].filter(Boolean),
  cols: () => [Object.assign({ onPick: (r, p) => { r.price = p.sale_price || 0; if (!r.qty) r.qty = 1; } }, PRODUCT_COL), { k: 'batch_no', t: '批次', type: 'text', w: '110px', dis: noBatch }, pNum('qty', '数量', { def: 1 }), pNum('price', '单价(元)', { def: 0 }),
    { k: 'resellable', t: '退回品', type: 'sel', def: 1, opts: [[1, '可再售(入库)'], [0, '不可售(转报损)']], w: '130px' }, amtCalc(false)],
};
PAGES['sales-orders'] = () => docPage(Object.assign({}, CFG.so, {
  filters: [f('customer_id', '客户', 'ref', { ref: 'customers' })],
  columns: [noCol('order_no'), col('order_date', '日期'), col('customer_name', '客户'), col('warehouse_name', '发货仓库'), col('salesman_name', '业务员'), cMoney('total_amount', '金额'), col('item_count', '行数', { num: true }), cStatus(ORDER_ST)],
}));
PAGES['sales-deliveries'] = () => docPage(Object.assign({}, CFG.sd, {
  filters: [f('customer_id', '客户', 'ref', { ref: 'customers' }), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' })],
  columns: [noCol('delivery_no'), col('delivery_date', '日期'), col('customer_name', '客户'), col('warehouse_name', '仓库'), col('order_no', '来源订单'), cMoney('total_amount', '金额'), cMoney('total_cost', '成本'), cStatus(DOC_ST)],
}));
PAGES['sales-returns'] = () => docPage(Object.assign({}, CFG.srt, {
  filters: [f('customer_id', '客户', 'ref', { ref: 'customers' }), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' })],
  columns: [noCol('return_no'), col('return_date', '日期'), col('customer_name', '客户'), col('warehouse_name', '仓库'), col('delivery_no', '来源发货单'), cMoney('total_amount', '金额'), cStatus(DOC_ST)],
}));

/* ===================== 库存 ===================== */
PAGES['stock-balances'] = () => {
  const root = h('div'); let group = 'product';
  const mk = () => {
    const byProd = group === 'product';
    const cols = byProd
      ? [col('code', '商品编码'), col('name', '商品名称'), col('spec', '规格'), col('unit_name', '单位'), cQty('qty', '库存数量'), cQty('locked_qty', '已锁定'), cQty('available_qty', '可用'), cQty('in_transit_qty', '在途'), cMoney('stock_value', '库存金额'),
        { t: '预警', fmt: r => r.low ? h('span', { class: 'badge bad' }, '低于安全库存 ' + fq(r.safe_stock)) : '' }]
      : [col('product_code', '商品编码'), col('product_name', '商品名称'), col('warehouse_name', '仓库'), col('batch_no', '批次'), col('expire_date', '到期日'), cQty('qty', '数量'), cQty('locked_qty', '已锁定'), cQty('available_qty', '可用'), cQty('in_transit_qty', '在途'), cMoney('avg_cost', '平均成本'), cMoney('stock_value', '金额')];
    const lv = ListView({
      filters: [qFilter('商品编码 / 名称'), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' }), f('category_id', '分类', 'ref', { ref: 'categories' }),
        byProd ? f('low', '预警', 'select', { options: [['', '全部'], [1, '仅低于安全库存']] }) : null].filter(Boolean),
      columns: cols, pageSize: 50, fetch: p => api('GET', '/stock/balances' + qs(Object.assign({ group: byProd ? 'product' : '' }, p))),
      toolbar: [h('button', { class: 'btn', onclick: () => exportCSV('库存', cols, lv.st.rows) }, '导出本页 CSV')],
    });
    return lv.el;
  };
  const body = h('div', null, mk());
  const sw = h('div', { class: 'row' }, h('button', { class: 'btn sm', onclick: () => { group = 'product'; body.replaceChildren(mk()); } }, '按商品汇总'), h('button', { class: 'btn sm', onclick: () => { group = 'detail'; body.replaceChildren(mk()); } }, '按仓库/批次明细'));
  root.append(pageHead('库存查询', sw), body); return root;
};
const LEDGER_TYPES = { PURCHASE_IN: '采购入库', PURCHASE_RETURN: '采购退货', SALES_OUT: '销售出库', SALES_RETURN: '销售退货', TRANSFER_OUT: '调拨调出', TRANSFER_IN: '调拨调入', LOSS: '报损', GAIN: '报溢', CHECK_ADJ: '盘点调整' };
PAGES['stock-ledger'] = () => {
  const cols = [col('biz_time', '时间', { fmt: r => dt(r.biz_time) }), col('product_code', '商品编码'), col('product_name', '商品'), col('warehouse_name', '仓库'), col('batch_no', '批次'),
    col('biz_type', '业务类型', { fmt: r => LEDGER_TYPES[r.biz_type] || r.biz_type }), col('biz_no', '单号'),
    cQty('qty', '数量', { fmt: r => h('span', { class: r.direction > 0 ? 'pos' : 'neg' }, (r.direction > 0 ? '+' : '-') + fq(r.qty)) }), cMoney('unit_cost', '单位成本'), cMoney('amount', '金额'), cQty('balance_qty', '结存数量')];
  const lv = ListView({
    filters: [qFilter('单号 / 商品 / 批次'), f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' }), f('product_id', '商品', 'ref', { ref: 'products' }),
      f('biz_type', '类型', 'select', { options: [['', '全部']].concat(Object.entries(LEDGER_TYPES)) }), f('date_from', '日期从', 'date'), f('date_to', '到', 'date')],
    columns: cols, pageSize: 50, fetch: p => api('GET', '/stock/ledger' + qs(p)),
    toolbar: [h('button', { class: 'btn', onclick: () => exportCSV('库存流水', cols, lv.st.rows) }, '导出本页 CSV')],
  });
  return h('div', null, pageHead('库存流水'), lv.el);
};

CFG.tr = {
  path: 'stock-transfers', title: '调拨单', noKey: 'transfer_no', stMap: TRANSFER_ST, whKey: 'from_warehouse_id', keep: [], itemKeys: ['product_id', 'batch_no', 'qty'],
  banner: doc => h('div', { class: 'callout info' }, '审核 = 调出(调出仓库存减少,进入在途);调入仓确认收货后才增加库存。'),
  fields: () => [f('from_warehouse_id', '调出仓库', 'ref', { ref: 'warehouses', req: 1 }), f('to_warehouse_id', '调入仓库', 'ref', { ref: 'warehouses', req: 1 }), f('transfer_date', '调拨日期', 'date', { def: today(), req: 1 }), f('remark', '备注', 'text')],
  cols: () => [PRODUCT_COL, { k: 'batch_no', t: '批次', type: 'batchout', w: '190px' }, pNum('qty', '数量', { def: 1 })],
  auditText: '保存并调出', canVoid: () => false,
  extras: (doc, x) => doc.status === 2 ? [h('button', { class: 'btn ok', onclick: async () => { if (await confirmBox('确认货物已到调入仓并入库?', '确认调入')) x.act(() => api('POST', '/stock-transfers/' + doc.id + '/receive'), '已确认调入'); } }, '确认调入')] : [],
};
PAGES['stock-transfers'] = () => docPage(Object.assign({}, CFG.tr, {
  filters: [f('from_warehouse_id', '调出仓', 'ref', { ref: 'warehouses' }), f('to_warehouse_id', '调入仓', 'ref', { ref: 'warehouses' })],
  columns: [noCol('transfer_no'), col('transfer_date', '日期'), col('from_warehouse_name', '调出仓'), col('to_warehouse_name', '调入仓'), col('item_count', '行数', { num: true }), cStatus(TRANSFER_ST)],
}));
CFG.ck = {
  path: 'stock-checks', title: '盘点单', noKey: 'check_no', stMap: CHECK_ST, whKey: 'warehouse_id', keep: [], itemKeys: ['product_id', 'batch_no', 'book_qty', 'actual_qty', 'unit_cost'],
  createOnly: true, noAdd: true, createHint: '点击「生成」后,系统会按所选仓库(及分类)当前库存生成盘点明细(账面数量即快照),然后录入实盘数量。',
  banner: doc => doc && doc.status === 0 ? h('div', { class: 'callout info' }, '录入各行「实盘数量」;审核时差异自动生成报损单(盘亏)/报溢单(盘盈)并调整库存。') : null,
  fields: (doc, isNew) => [f('warehouse_id', '盘点仓库', 'ref', { ref: 'warehouses', req: 1, readonly: !isNew && true }), f('check_date', '盘点日期', 'date', { def: today(), req: 1 }),
    isNew ? f('category_id', '限定分类(可选)', 'ref', { ref: 'categories' }) : null, f('remark', '备注', 'text')].filter(Boolean),
  cols: () => [Object.assign({}, PRODUCT_COL, { type: 'ro' }), { k: 'batch_no', t: '批次', type: 'ro' }, { t: '账面数量', type: 'ro', num: true, fmt: r => fq(r.book_qty) }, pNum('actual_qty', '实盘数量'),
    { t: '差异', type: 'calc', money: false, fn: r => r4((r.actual_qty == null ? r.book_qty : r.actual_qty) - r.book_qty) }, { t: '成本', type: 'ro', num: true, fmt: r => money(r.unit_cost) }],
};
PAGES['stock-checks'] = () => docPage(Object.assign({}, CFG.ck, {
  filters: [f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' })],
  columns: [noCol('check_no'), col('check_date', '日期'), col('warehouse_name', '仓库'), col('item_count', '行数', { num: true }), cStatus(CHECK_ST)],
}));
CFG.adj = {
  path: 'stock-adjusts', title: '报损报溢单', noKey: 'adjust_no', whKey: 'warehouse_id', keep: ['check_id'], itemKeys: ['product_id', 'batch_no', 'qty', 'unit_cost'],
  fields: doc => [f('warehouse_id', '仓库', 'ref', { ref: 'warehouses', req: 1, def: defWh() }), f('adjust_type', '类型', 'select', { options: [[1, '报损(减少库存)'], [2, '报溢(增加库存)']], def: 1 }), f('reason', '原因', 'text', { span: 2 }),
    doc.check_no ? f('ck', '来源盘点单', 'info', { def: doc.check_no }) : null, f('remark', '备注', 'text')].filter(Boolean),
  cols: () => [Object.assign({ onPick: (r, p) => { r.unit_cost = 0; if (!r.qty) r.qty = 1; } }, PRODUCT_COL), { k: 'batch_no', t: '批次', type: 'batchout', w: '190px' }, pNum('qty', '数量', { def: 1 }), pNum('unit_cost', '单位成本', { def: 0, ph: '0=自动' }),
    { t: '金额', type: 'calc', sum: true, fn: r => r2((+r.qty || 0) * (+r.unit_cost || 0)) }],
  banner: () => h('div', { class: 'callout info' }, '单位成本填 0 表示取库存当前平均成本。报溢的批次商品请直接输入批次号(见下方说明)。\n报溢批次商品:在批次列选择「自动」会失败,请先在库存中已有该批次。'),
};
PAGES['stock-adjusts'] = () => docPage(Object.assign({}, CFG.adj, {
  filters: [f('warehouse_id', '仓库', 'ref', { ref: 'warehouses' }), f('adjust_type', '类型', 'select', { options: [['', '全部'], [1, '报损'], [2, '报溢']] })],
  columns: [noCol('adjust_no'), col('warehouse_name', '仓库'), col('adjust_type', '类型', { fmt: r => badge({ 1: ['报损', 'bad'], 2: ['报溢', 'ok'] }, r.adjust_type) }), col('reason', '原因'), col('check_no', '盘点单'), cMoney('total_amount', '金额'), cStatus(DOC_ST)],
}));

/* ===================== 财务 ===================== */
const PAY_ST = DOC_ST;
const METHODS = ['现金', '转账', '微信', '支付宝', '承兑'];
CFG.pay = {
  path: 'payments', title: '收付款单', noKey: 'payment_no', keep: [], itemKeys: [], noItemsApi: true,
  noSubmit: false, canVoid: doc => doc.status === 2 && !(+doc.settled_amount > 0), itemsNone: true,
  fields: (doc) => [f('direction', '方向', 'select', { options: [[1, '收款(客户)'], [2, '付款(供应商)']], def: 1, readonly: !!doc.id }),
    f('customer_id', '客户', 'ref', { ref: 'customers', show: v => +v.direction === 1 }), f('supplier_id', '供应商', 'ref', { ref: 'suppliers', show: v => +v.direction === 2 }),
    f('amount', '金额', 'number', { req: 1 }), f('method', '结算方式', 'select', { options: METHODS.map(x => [x, x]), def: '转账' }), f('pay_date', '日期', 'date', { def: today(), req: 1 }), f('remark', '备注', 'text', { span: 2 })],
  cols: () => [], hideItems: true,
  extras: (doc, x) => doc.status === 2 ? [h('button', { class: 'btn ok', onclick: () => settleDialog(doc, x.reload) }, '核销 / 查看核销')] : [],
  banner: doc => doc && doc.id && doc.status === 2 ? h('div', { class: 'callout ' + (+doc.amount - +doc.settled_amount > 0.004 ? '' : 'ok') }, '已核销 ' + money(doc.settled_amount) + ' / ' + money(doc.amount) + ',未核销 ' + money(doc.amount - doc.settled_amount)) : null,
};
PAGES.payments = () => docPage(Object.assign({}, CFG.pay, {
  filters: [f('direction', '方向', 'select', { options: [['', '全部'], [1, '收款'], [2, '付款']] }), f('customer_id', '客户', 'ref', { ref: 'customers' }), f('supplier_id', '供应商', 'ref', { ref: 'suppliers' })],
  columns: [noCol('payment_no'), col('pay_date', '日期'), col('direction', '方向', { fmt: r => badge({ 1: ['收款', 'ok'], 2: ['付款', 'info'] }, r.direction) }), col('customer_name', '往来单位', { fmt: r => r.customer_name || r.supplier_name }),
    col('method', '方式'), cMoney('amount', '金额'), cMoney('settled_amount', '已核销'), cStatus(PAY_ST)],
}));
async function settleDialog(pay, onDone) {
  const isRecv = +pay.direction === 1;
  const holder = h('div');
  const m = modal({ title: '核销 ' + pay.payment_no, xl: true, body: holder, onClose: () => onDone && onDone() });
  async function load() {
    const p = await api('GET', '/payments/' + pay.id); pay = p;
    const sets = await api('GET', '/payments/' + pay.id + '/settlements');
    const partner = isRecv ? pay.customer_id : pay.supplier_id;
    const open = (await api('GET', (isRecv ? '/receivables' : '/payables') + qs({ [isRecv ? 'customer_id' : 'supplier_id']: partner, open: 1, page_size: 100 }))).items;
    const left = r2(pay.amount - sets.reduce((a, s) => a + s.amount, 0));
    const inputs = [];
    const openTbl = table([col('source_no', '来源单号'), col('source_type', '类型'), col('due_date', '到期日'), cMoney('amount', '应' + (isRecv ? '收' : '付') + '金额'), cMoney('remaining', '未结'),
      { t: '本次核销', fmt: r => { const i = h('input', { class: 'inp', type: 'number', step: 'any', style: 'width:110px;text-align:right', placeholder: '0' }); inputs.push([r, i]); return i; } }], open, { empty: '该往来单位没有未结清的账款' });
    const setTbl = table([col('source_no', '来源单号'), cMoney('amount', '核销金额'), col('settle_date', '核销日期'),
      { t: '', fmt: s => h('button', { class: 'btn sm danger', onclick: async () => { if (await confirmBox('撤销这笔核销?', '撤销', true)) { if (await attempt(() => api('DELETE', '/settlements/' + s.id), '已撤销')) load(); } } }, '撤销') }], sets, { empty: '尚无核销记录' });
    holder.replaceChildren(h('div', { class: 'callout ' + (left > 0.004 ? '' : 'ok') }, '金额 ' + money(pay.amount) + ',未核销 ' + money(left)),
      h('div', { class: 'items-title' }, '未结账款'), openTbl,
      h('div', { class: 'row', style: 'margin-top:10px' },
        h('button', { class: 'btn primary', onclick: async () => {
          const items = inputs.map(([r, i]) => ({ id: r.id, amount: +i.value || 0 })).filter(x => x.amount !== 0);
          if (!items.length) return toast('请填写核销金额', 'err');
          if (await attempt(() => api('POST', '/payments/' + pay.id + '/settle', { items }), '核销成功')) load();
        } }, '按所填金额核销'),
        h('button', { class: 'btn', onclick: async () => { if (await attempt(() => api('POST', '/payments/' + pay.id + '/settle', { auto: true }), '已自动核销')) load(); } }, '自动核销(按到期日先后)')),
      h('div', { class: 'items-title' }, '已核销记录'), setTbl);
  }
  load().catch(e => { toast(e.message, 'err'); m.close(); });
}

function acctPage(isRecv) {
  const path = isRecv ? 'receivables' : 'payables';
  const pk = isRecv ? 'customer_id' : 'supplier_id';
  const st = { 0: [isRecv ? '未收' : '未付', 'warn'], 1: ['部分', 'info'], 2: ['已结清', 'ok'] };
  const cols = [col('source_no', '来源单号'), col('source_type', '来源类型', { fmt: r => ({ SALES_DELIVERY: '销售发货', SALES_RETURN: '销售退货', PURCHASE_RECEIPT: '采购入库', PURCHASE_RETURN: '采购退货' }[r.source_type] || r.source_type) }),
    col('partner_name', isRecv ? '客户' : '供应商'), cMoney('amount', '金额'), cMoney('settled_amount', isRecv ? '已收' : '已付'), cMoney('remaining', '未结'), col('due_date', '到期日', { fmt: r => r.overdue ? h('span', { class: 'neg' }, r.due_date + ' 逾期') : r.due_date }), cStatus(st)];
  let total = h('b');
  const lv = ListView({
    filters: [qFilter('单号 / 往来单位'), f(pk, isRecv ? '客户' : '供应商', 'ref', { ref: isRecv ? 'customers' : 'suppliers' }), f('status', '状态', 'select', { options: [['', '全部'], [0, st[0][0]], [1, '部分'], [2, '已结清']] }),
      f('overdue', '逾期', 'select', { options: [['', '全部'], [1, '仅逾期']] })],
    initial: parseHash().query, columns: cols, fetch: p => api('GET', '/' + path + qs(p)), rowClass: r => r.overdue ? 'overdue' : '',
    onRow: r => api('GET', '/' + path + '/' + r.id).then(d => modal({ title: '账款 ' + d.source_no, wide: true, body: [h('p', null, (isRecv ? '客户:' : '供应商:') + d.partner_name + ',金额 ' + money(d.amount) + ',未结 ' + money(d.remaining)),
      h('div', { class: 'items-title' }, '核销记录'), table([col('payment_no', '收付款单'), col('pay_date', '收付款日期'), col('method', '方式'), cMoney('amount', '核销金额'), col('settle_date', '核销日期')], d.settlements || [], { empty: '尚无核销' })] })).catch(e => toast(e.message, 'err')),
    toolbar: [h('button', { class: 'btn', onclick: () => exportCSV(isRecv ? '应收账款' : '应付账款', cols, lv.st.rows) }, '导出本页 CSV')],
  });
  return h('div', null, pageHead(isRecv ? '应收账款' : '应付账款', h('span', { class: 'sub' }, '账款由发货/入库及退货审核自动产生;收付款请在「收付款单」中核销')), lv.el);
}
PAGES.receivables = () => acctPage(true);
PAGES.payables = () => acctPage(false);

PAGES.invoices = () => crudPage({
  title: '发票', path: 'invoices', wide: true, filters: [qFilter('发票号 / 往来单位'), f('direction', '方向', 'select', { options: [['', '全部'], [1, '销项'], [2, '进项']] }), f('status', '状态', 'select', { options: [['', '全部'], [1, '有效'], [0, '作废']] })],
  columns: [col('invoice_no', '发票号'), col('invoice_date', '日期'), col('direction', '方向', { fmt: r => badge({ 1: ['销项', 'ok'], 2: ['进项', 'info'] }, r.direction) }), col('customer_name', '往来单位', { fmt: r => r.customer_name || r.supplier_name }), col('source_no', '来源单号'), cMoney('amount', '价税合计'), cMoney('tax_amount', '税额'), cStatus({ 1: ['有效', 'ok'], 0: ['作废', 'bad'] })],
  fields: () => [f('direction', '方向', 'select', { options: [[1, '销项(开给客户)'], [2, '进项(供应商开来)']], def: 1 }), f('invoice_no', '发票号', 'text', { req: 1 }), f('invoice_date', '开票日期', 'date', { def: today(), req: 1 }),
    f('customer_id', '客户', 'ref', { ref: 'customers', show: v => +v.direction === 1 }), f('supplier_id', '供应商', 'ref', { ref: 'suppliers', show: v => +v.direction === 2 }),
    f('source_no', '来源单号', 'text'), f('amount', '价税合计', 'number', { req: 1 }), f('tax_amount', '税额', 'number', { def: 0 })],
  extraRow: (r, reload) => r.status === 1 ? h('button', { class: 'btn sm', onclick: async e => { e.stopPropagation(); if (await confirmBox('作废这张发票?', '作废', true)) { if (await attempt(() => api('POST', '/invoices/' + r.id + '/void'), '已作废')) reload(); } } }, '作废') : null,
});

PAGES.periods = () => {
  const holder = h('div');
  async function load() {
    const rows = await api('GET', '/periods');
    holder.replaceChildren(table([col('period', '期间'), col('status', '状态', { fmt: r => badge({ 1: ['已结账', 'ok'], 0: ['未结账', 'gray'] }, r.status) }), col('closed_by_name', '结账人'), col('closed_at', '结账时间', { fmt: r => dt(r.closed_at) }),
      { t: '操作', fmt: r => h('span', { class: 'row', style: 'gap:6px' },
        h('button', { class: 'btn sm', onclick: () => checkPeriod(r.period, load) }, '检查'),
        r.status === 1 ? h('button', { class: 'btn sm danger', onclick: async () => { if (await confirmBox('反结账 ' + r.period + '?\n之后可再次修改该期间的单据。', '反结账', true)) { if (await attempt(() => api('POST', '/periods/' + r.period + '/reopen'), '已反结账')) load(); } } }, '反结账')
          : h('button', { class: 'btn sm primary', onclick: () => checkPeriod(r.period, load, true) }, '结账')) }], rows));
  }
  load().catch(e => toast(e.message, 'err'));
  return h('div', null, pageHead('期末结账', h('span', { class: 'sub' }, '结账前需:当期无待审核/草稿单据,且库存账与明细、应收应付账与单据核对一致。结账后该期间的单据不能再新增、修改或作废。')), h('div', { class: 'card' }, holder));
};
async function checkPeriod(period, reload, tryClose) {
  const r = await attempt(() => api('GET', '/periods/' + period + '/check'));
  if (!r) return;
  const body = [h('div', { class: 'callout ' + (r.ok ? 'ok' : 'bad') }, r.ok ? '检查通过,可以结账。' : '存在需要处理的问题,暂不能结账。'),
    r.pending && r.pending.length ? [h('div', { class: 'items-title' }, '未审核单据'), table([col('type', '单据类型', { fmt: x => x.label || x.type || x.table }), col('count', '数量', { num: true })], r.pending)] : null,
    r.issues && r.issues.length ? [h('div', { class: 'items-title' }, '账账不一致'), h('ul', null, r.issues.map(i => h('li', null, String(i))))] : null];
  const m = modal({
    title: '期间检查 ' + period, wide: true, body,
    footer: [h('button', { class: 'btn', onclick: () => m.close() }, '关闭'), tryClose && r.ok && !r.closed ? h('button', { class: 'btn primary', onclick: async () => { if (await attempt(() => api('POST', '/periods/' + period + '/close'), '结账成功')) { m.close(); reload(); } } }, '确认结账') : null],
  });
}

PAGES.logs = () => {
  const lv = ListView({
    filters: [qFilter('动作 / 详情 / 操作人'), f('doc_type', '单据类型', 'text')], pageSize: 50,
    columns: [col('created_at', '时间', { fmt: r => dt(r.created_at) }), col('user_name', '操作人'), col('doc_type', '对象'), col('action', '动作'), col('detail', '详情')],
    fetch: p => api('GET', '/logs' + qs(p)),
  });
  return h('div', null, pageHead('操作日志'), lv.el);
};
