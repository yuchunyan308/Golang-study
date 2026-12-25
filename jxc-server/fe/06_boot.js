
/* ===================== 导航与启动 ===================== */
const NAV = [
  ['总览', [['dashboard', '工作台']]],
  ['基础资料', [['products', '商品'], ['categories', '商品分类'], ['units', '计量单位'], ['suppliers', '供应商'], ['customers', '客户'], ['warehouses', '仓库']]],
  ['采购', [['purchase-orders', '采购订单'], ['purchase-receipts', '采购入库'], ['purchase-returns', '采购退货']]],
  ['销售', [['sales-orders', '销售订单'], ['sales-deliveries', '销售发货'], ['sales-returns', '销售退货']]],
  ['库存', [['stock-balances', '库存查询'], ['stock-ledger', '库存流水'], ['stock-transfers', '库存调拨'], ['stock-checks', '库存盘点'], ['stock-adjusts', '报损报溢']]],
  ['财务', [['receivables', '应收账款'], ['payables', '应付账款'], ['payments', '收付款单'], ['invoices', '发票管理'], ['periods', '期末结账']]],
  ['报表', [['report-stock', '收发存汇总'], ['report-sales', '销售汇总'], ['report-purchases', '采购汇总'], ['report-aging', '账龄分析'], ['report-expiring', '临期批次']]],
  ['系统', [['users', '用户管理'], ['logs', '操作日志']]],
];
const TITLES = {}; NAV.forEach(([, items]) => items.forEach(([p, t]) => { TITLES[p] = t; }));

function defaultBase() { return location.protocol === 'file:' ? 'http://localhost:8080' : ''; }

function logout(expired) {
  S.token = ''; S.user = null; ls.del('jxc_token');
  if (!expired) { api('POST', '/logout').catch(() => { }); }
  showLogin(expired ? '登录已过期,请重新登录' : '');
}

function showLogin(msg) {
  const root = $('#root'); root.replaceChildren();
  const base = h('input', { class: 'inp', value: ls.get('jxc_base') != null ? ls.get('jxc_base') : defaultBase(), placeholder: '留空 = 当前站点' });
  const user = h('input', { class: 'inp', value: ls.get('jxc_user') || 'admin', autocomplete: 'username' });
  const pw = h('input', { class: 'inp', type: 'password', value: '', autocomplete: 'current-password', placeholder: '默认 admin123' });
  const err = h('div', { class: 'form-err' }, msg || '');
  const btn = h('button', { class: 'btn primary', style: 'width:100%;justify-content:center;padding:9px' }, '登 录');
  const advBox = h('div', { class: 'fld', style: 'display:none' }, h('span', { class: 'lab' }, '后端服务地址(跨域部署时填写)'), base);
  async function submit() {
    err.textContent = ''; btn.disabled = true;
    S.base = base.value.trim().replace(/\/+$/, '');
    try {
      const d = await api('POST', '/login', { username: user.value.trim(), password: pw.value });
      S.token = d.token; S.user = d.user;
      ls.set('jxc_token', S.token); ls.set('jxc_base', S.base); ls.set('jxc_user', user.value.trim());
      await bootApp();
    } catch (e) { err.textContent = e.message; } finally { btn.disabled = false; }
  }
  btn.onclick = submit;
  [user, pw].forEach(i => i.addEventListener('keydown', e => { if (e.key === 'Enter') submit(); }));
  root.append(h('div', { id: 'login' }, h('div', { class: 'box' },
    h('h1', null, '进销存管理系统'), h('p', null, '采购 · 销售 · 库存 · 财务一体化'),
    h('div', { class: 'fld' }, h('span', { class: 'lab' }, '账号'), user), h('div', { class: 'fld' }, h('span', { class: 'lab' }, '密码'), pw), advBox, err, btn,
    h('div', { class: 'adv' }, h('a', { href: 'javascript:void 0', onclick: e => { advBox.style.display = advBox.style.display === 'none' ? '' : 'none'; } }, '服务器设置')))));
  if (location.protocol === 'file:') advBox.style.display = '';
  pw.focus();
}

function buildLayout() {
  const root = $('#root'); root.replaceChildren();
  const side = h('nav', { id: 'side' }, h('div', { class: 'brand' }, h('i'), '进销存系统'));
  for (const [g, items] of NAV) {
    side.append(h('div', { class: 'grp' }, g));
    for (const [p, t] of items) side.append(h('a', { class: 'nav', href: '#/' + p, 'data-p': p, onclick: () => side.classList.remove('open') }, t));
  }
  side.append(h('div', { class: 'foot' }, 'v1.0 · Go + SQLite'));
  const title = h('h1', { id: 'title' });
  const top = h('div', { id: 'top' }, h('button', { id: 'burger', class: 'btn sm', onclick: () => side.classList.toggle('open') }, '☰'), title,
    h('span', { class: 'who' }, (S.user.real_name || S.user.username)),
    h('button', { class: 'btn sm', onclick: () => formModal({ title: '修改密码', fields: [f('old_password', '原密码', 'password', { req: 1 }), f('new_password', '新密码', 'password', { req: 1, ph: '至少 6 位' })], onSubmit: async v => { await api('POST', '/me/password', v); toast('密码已修改'); } }) }, '修改密码'),
    h('button', { class: 'btn sm', onclick: () => logout(false) }, '退出'));
  root.append(h('div', { id: 'app', style: 'display:flex;min-height:100vh' }, side, h('div', { id: 'main' }, top, h('div', { id: 'view' }))));
}

let renderSeq = 0;
function route() {
  if (!S.token) return;
  const { path } = parseHash();
  const view = $('#view'); if (!view) return;
  const mk = PAGES[path] || PAGES.dashboard;
  document.querySelectorAll('#side a.nav').forEach(a => a.classList.toggle('on', a.dataset.p === (PAGES[path] ? path : 'dashboard')));
  $('#title').textContent = TITLES[PAGES[path] ? path : 'dashboard'] || '';
  document.title = ($('#title').textContent || '') + ' - 进销存系统';
  document.querySelectorAll('.combo-list').forEach(x => x.remove());
  renderSeq++;
  try { view.replaceChildren(mk()); } catch (e) { view.replaceChildren(h('div', { class: 'callout bad' }, '页面出错:' + e.message)); console.error(e); }
  window.scrollTo(0, 0);
}

async function bootApp() {
  await loadLookups();
  buildLayout();
  if (!location.hash || location.hash === '#') location.hash = '#/dashboard';
  route();
}
window.addEventListener('hashchange', route);
window.addEventListener('unhandledrejection', e => { toast((e.reason && e.reason.message) || String(e.reason), 'err'); });

(async function init() {
  const base = ls.get('jxc_base'); S.base = base != null ? base : defaultBase();
  const tk = ls.get('jxc_token');
  if (tk) {
    S.token = tk;
    try { S.user = await api('GET', '/me'); await bootApp(); return; } catch (e) { S.token = ''; ls.del('jxc_token'); }
  }
  showLogin('');
})();
