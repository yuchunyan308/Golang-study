#!/usr/bin/env python3
"""进销存后端端到端测试:python3 tests/api_test.py http://127.0.0.1:8080  (需要空数据库,admin/admin123)"""
import json, sys, urllib.request, urllib.error, urllib.parse, datetime

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080").rstrip("/") + "/api"
TOKEN = None
passed = failed = 0


def call(method, path, body=None, expect=200, token=True):
    global TOKEN
    req = urllib.request.Request(BASE + path, method=method)
    req.add_header("Content-Type", "application/json")
    if token and TOKEN:
        req.add_header("Authorization", "Bearer " + TOKEN)
    data = json.dumps(body).encode() if body is not None else None
    try:
        with urllib.request.urlopen(req, data) as r:
            status, txt = r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        status, txt = e.code, e.read().decode()
    js = json.loads(txt) if txt else {}
    if status != expect:
        raise AssertionError(f"{method} {path} 期望 {expect} 实际 {status}: {js.get('message') or txt[:200]}")
    return js.get("data") if status == 200 else js


def check(name, cond, extra=""):
    global passed, failed
    if cond:
        passed += 1
        print(f"  ✓ {name}")
    else:
        failed += 1
        print(f"  ✗ {name} {extra}")


def eq(name, a, b):
    check(name, abs(a - b) < 0.005 if isinstance(a, (int, float)) and isinstance(b, (int, float)) else a == b, f"(实际 {a!r},期望 {b!r})")


def bal(pid, wh=None, batch=None):
    q = f"/stock/balances?product_id={pid}&include_zero=1&page_size=100"
    if wh: q += f"&warehouse_id={wh}"
    rows = call("GET", q)["items"]
    if batch is not None:
        rows = [r for r in rows if r["batch_no"] == batch]
    return rows


def qty(pid, wh=None, batch=None):
    return sum(r["qty"] for r in bal(pid, wh, batch))


def section(t): print(f"\n== {t}")


today = datetime.date.today().isoformat()

section("登录与鉴权")
call("GET", "/products", expect=401, token=False)
call("POST", "/login", {"username": "admin", "password": "wrong"}, expect=401, token=False)
TOKEN = call("POST", "/login", {"username": "admin", "password": "admin123"})["token"]
check("登录成功拿到 token", bool(TOKEN))
eq("health", call("GET", "/health", token=False)["status"], "ok")

section("基础资料")
units = call("GET", "/units")["items"]
uid_box = next(u["id"] for u in units if u["name"] == "箱")
cat = call("GET", "/categories")["items"][0]["id"]
A = call("POST", "/products", {"code": "TA", "name": "测试商品A", "category_id": cat, "base_unit_id": uid_box, "cost_price": 10, "sale_price": 20, "safe_stock": 20})["id"]
B = call("POST", "/products", {"code": "TB", "name": "测试商品B(批次)", "category_id": cat, "base_unit_id": uid_box, "batch_managed": 1, "sale_price": 30})["id"]
call("POST", "/products", {"code": "TA", "name": "重复", "category_id": cat, "base_unit_id": uid_box}, expect=409)
call("POST", "/products", {"name": "缺编码", "category_id": cat, "base_unit_id": uid_box}, expect=400)
S = call("POST", "/suppliers", {"code": "TS", "name": "测试供应商", "settle_days": 30})["id"]
C = call("POST", "/customers", {"code": "TC", "name": "测试客户(限额1000)", "credit_limit": 1000, "settle_days": 15})["id"]
C2 = call("POST", "/customers", {"code": "TC2", "name": "测试客户2(不限额)"})["id"]
W1 = call("GET", "/warehouses")["items"][0]["id"]
W2 = call("POST", "/warehouses", {"code": "WH02", "name": "二号仓"})["id"]
call("PUT", f"/products/{A}", {"sale_price": 21})
eq("修改商品", call("GET", f"/products/{A}")["sale_price"], 21)
call("PUT", f"/products/{A}", {"sale_price": 20})
lk = call("GET", "/lookups")
check("lookups 含 products/suppliers/customers/warehouses", all(k in lk for k in ["products", "suppliers", "customers", "warehouses", "units", "categories", "users"]))

section("采购:订单 → 入库 → 应付")
po = call("POST", "/purchase-orders", {"supplier_id": S, "items": [
    {"product_id": A, "qty": 100, "price": 10}, {"product_id": B, "qty": 50, "price": 20}]})
eq("订单合计", po["total_amount"], 2000)
call("DELETE", f"/products/{A}", expect=409)  # 被引用
call("POST", f"/purchase-orders/{po['id']}/audit")
call("PUT", f"/purchase-orders/{po['id']}", {"remark": "x"}, expect=409)
r1 = call("POST", f"/purchase-orders/{po['id']}/make-receipt", {"warehouse_id": W1})
check("生成入库单草稿含 2 行", len(r1["items"]) == 2)
items = [{"order_item_id": i["order_item_id"], "product_id": i["product_id"], "qty": 60 if i["product_id"] == A else 30,
          "price": i["price"], "batch_no": "B1" if i["product_id"] == B else "", "expire_date": "2027-01-01" if i["product_id"] == B else None} for i in r1["items"]]
call("PUT", f"/purchase-receipts/{r1['id']}", {"items": items})
call("POST", f"/purchase-receipts/{r1['id']}/audit")
eq("A 库存 60", qty(A), 60)
eq("B(B1) 库存 30", qty(B, W1, "B1"), 30)
eq("订单状态=部分到货", call("GET", f"/purchase-orders/{po['id']}")["status"], 3)
pay = call("GET", f"/payables?supplier_id={S}")["items"]
eq("应付 1 条 1200", sum(p["amount"] for p in pay), 1200)
call("POST", f"/purchase-receipts/{r1['id']}/audit", expect=409)  # 重复审核
call("PUT", f"/purchase-receipts/{r1['id']}", {"remark": "x"}, expect=409)
call("DELETE", f"/purchase-receipts/{r1['id']}", expect=409)

r2 = call("POST", f"/purchase-orders/{po['id']}/make-receipt", {"warehouse_id": W1})
rem = {i["product_id"]: i["qty"] for i in r2["items"]}
eq("第二张入库单带出剩余数量 A=40", rem[A], 40)
call("POST", f"/purchase-receipts/{r2['id']}/audit", expect=400)  # B 缺批次
items = [{"order_item_id": i["order_item_id"], "product_id": i["product_id"], "qty": 50 if i["product_id"] == A else 20,
          "price": i["price"], "batch_no": "B2" if i["product_id"] == B else "", "expire_date": "2026-12-01" if i["product_id"] == B else None} for i in r2["items"]]
call("PUT", f"/purchase-receipts/{r2['id']}", {"items": items})
call("POST", f"/purchase-receipts/{r2['id']}/audit", expect=409)  # A 超过订单数量
eq("超收被拒绝后库存不变", qty(A), 60)
items[0 if items[0]["product_id"] == A else 1]["qty"] = 40
call("PUT", f"/purchase-receipts/{r2['id']}", {"items": items})
call("POST", f"/purchase-receipts/{r2['id']}/audit")
eq("A 库存 100", qty(A), 100)
eq("订单已完成", call("GET", f"/purchase-orders/{po['id']}")["status"], 4)
eq("A 加权成本 10", bal(A)[0]["avg_cost"], 10)
call("POST", f"/purchase-orders/{po['id']}/void", expect=409)

section("采购退货")
ret = call("POST", f"/purchase-receipts/{r1['id']}/make-return")
ret_items = [{"receipt_item_id": i["receipt_item_id"], "product_id": i["product_id"], "qty": 10, "price": i["price"], "batch_no": i["batch_no"]} for i in ret["items"] if i["product_id"] == A]
call("PUT", f"/purchase-returns/{ret['id']}", {"items": ret_items})
call("POST", f"/purchase-returns/{ret['id']}/audit")
eq("退货后 A=90", qty(A), 90)
ret2 = call("POST", f"/purchase-receipts/{r1['id']}/make-return")
eq("再次生成退货单只剩可退数量 A=50", [i["qty"] for i in ret2["items"] if i["product_id"] == A][0], 50)
bad_items = [{"receipt_item_id": i["receipt_item_id"], "product_id": i["product_id"], "qty": 55 if i["product_id"] == A else i["qty"], "price": i["price"], "batch_no": i["batch_no"]} for i in ret2["items"]]
call("PUT", f"/purchase-returns/{ret2['id']}", {"items": bad_items})
call("POST", f"/purchase-returns/{ret2['id']}/audit", expect=409)
call("POST", f"/purchase-returns/{ret2['id']}/void")
eq("退货产生负数应付", sum(p["amount"] for p in call("GET", f"/payables?supplier_id={S}&page_size=50")["items"]), 1200 + 800 - 100)

section("销售:订单 → 预留 → 出库 → 应收")
def so(cust, lines, wh=W1, **kw):
    return call("POST", "/sales-orders", {"customer_id": cust, "warehouse_id": wh, "items": lines, **kw})
so1 = so(C, [{"product_id": A, "qty": 40, "price": 20}])
call("POST", f"/sales-orders/{so1['id']}/audit")
a = bal(A, W1)[0]
eq("预留后锁定 40", a["locked_qty"], 40)
eq("可用 50", a["available_qty"], 50)
so2 = so(C, [{"product_id": A, "qty": 20, "price": 20}])
r = call("POST", f"/sales-orders/{so2['id']}/audit", expect=409)
check("超信用额度被拒绝", "信用额度" in r["message"], r["message"])
call("POST", f"/sales-orders/{so2['id']}/void")
so3 = so(C, [{"product_id": A, "qty": 10, "price": 20}])
call("POST", f"/sales-orders/{so3['id']}/audit")
eq("锁定 50", bal(A, W1)[0]["locked_qty"], 50)
so4 = so(C2, [{"product_id": A, "qty": 100, "price": 20}])
r = call("POST", f"/sales-orders/{so4['id']}/audit", expect=409)
check("库存不足被拒绝", "库存不足" in r["message"], r["message"])
call("POST", f"/sales-orders/{so4['id']}/void")
eq("失败的审核不影响锁定量", bal(A, W1)[0]["locked_qty"], 50)
so5 = call("POST", "/sales-orders", {"customer_id": C2, "items": [{"product_id": A, "qty": 1, "price": 20}]})
r = call("POST", f"/sales-orders/{so5['id']}/audit", expect=400)
check("未选仓库不能审核", "仓库" in r["message"])
call("POST", f"/sales-orders/{so5['id']}/void")

d1 = call("POST", f"/sales-orders/{so1['id']}/make-delivery")
call("POST", f"/sales-deliveries/{d1['id']}/audit")
a = bal(A, W1)[0]
eq("出库后 A=50", a["qty"], 50)
eq("出库后锁定剩 10(SO3)", a["locked_qty"], 10)
d1f = call("GET", f"/sales-deliveries/{d1['id']}")
eq("出库成本 400", d1f["total_cost"], 400)
eq("出库金额 800", d1f["total_amount"], 800)
eq("SO1 已完成", call("GET", f"/sales-orders/{so1['id']}")["status"], 4)
eq("应收 800", sum(x["amount"] for x in call("GET", f"/receivables?customer_id={C}")["items"]), 800)
d3 = call("POST", f"/sales-orders/{so3['id']}/make-delivery")
call("PUT", f"/sales-deliveries/{d3['id']}", {"items": [{"order_item_id": d3["items"][0]["order_item_id"], "product_id": A, "qty": 4, "price": 20}]})
call("POST", f"/sales-deliveries/{d3['id']}/audit")
eq("SO3 部分发货", call("GET", f"/sales-orders/{so3['id']}")["status"], 3)
eq("锁定剩 6", bal(A, W1)[0]["locked_qty"], 6)
call("POST", f"/sales-orders/{so3['id']}/close")
eq("结束订单释放锁定", bal(A, W1)[0]["locked_qty"], 0)
eq("A=46", qty(A, W1), 46)
call("POST", f"/sales-orders/{so3['id']}/void", expect=409)

section("销售退货")
sr = call("POST", f"/sales-deliveries/{d1['id']}/make-return")
call("PUT", f"/sales-returns/{sr['id']}", {"items": [{"delivery_item_id": sr["items"][0]["delivery_item_id"], "product_id": A, "qty": 5, "price": 20, "resellable": 1}]})
call("POST", f"/sales-returns/{sr['id']}/audit")
eq("退货入库 A=51", qty(A, W1), 51)
eq("应收冲减后 800+80-100", sum(x["amount"] for x in call("GET", f"/receivables?customer_id={C}&page_size=50")["items"]), 780)
sr2 = call("POST", f"/sales-deliveries/{d1['id']}/make-return")
call("PUT", f"/sales-returns/{sr2['id']}", {"items": [{"delivery_item_id": sr2["items"][0]["delivery_item_id"], "product_id": A, "qty": 36, "price": 20, "resellable": 1}]})
call("POST", f"/sales-returns/{sr2['id']}/audit", expect=409)
call("POST", f"/sales-returns/{sr2['id']}/void")
# 不可再售退货:入库后立即报损,库存不变
sr3 = call("POST", f"/sales-deliveries/{d1['id']}/make-return")
call("PUT", f"/sales-returns/{sr3['id']}", {"items": [{"delivery_item_id": sr3["items"][0]["delivery_item_id"], "product_id": A, "qty": 2, "price": 20, "resellable": 0}]})
call("POST", f"/sales-returns/{sr3['id']}/audit")
eq("不可再售退货不增加库存", qty(A, W1), 51)

section("批次商品:先到期先出、自动拆行")
so6 = so(C2, [{"product_id": B, "qty": 8, "price": 30}])
call("POST", f"/sales-orders/{so6['id']}/audit")
bb = {r["batch_no"]: r for r in bal(B, W1)}
eq("预留优先锁定先到期的 B2", bb["B2"]["locked_qty"], 8)
d6 = call("POST", f"/sales-orders/{so6['id']}/make-delivery")
d6 = call("POST", f"/sales-deliveries/{d6['id']}/audit")
eq("出库自动取 B2", d6["items"][0]["batch_no"], "B2")
dd = call("POST", "/sales-deliveries", {"customer_id": C2, "warehouse_id": W1, "items": [{"product_id": B, "qty": 25, "price": 30}]})
dd = call("POST", f"/sales-deliveries/{dd['id']}/audit")
check("25 件拆成 2 行(B2 先 12、B1 后 13)", [(i["batch_no"], i["qty"]) for i in dd["items"]] == [("B2", 12), ("B1", 13)], str([(i["batch_no"], i["qty"]) for i in dd["items"]]))
eq("B 剩余库存 17", qty(B, W1), 17)

section("调拨:调出 → 在途 → 调入")
tf = call("POST", "/stock-transfers", {"from_warehouse_id": W1, "to_warehouse_id": W1, "items": [{"product_id": A, "qty": 1}]}, expect=400)
tf = call("POST", "/stock-transfers", {"from_warehouse_id": W1, "to_warehouse_id": W2, "items": [{"product_id": A, "qty": 10}]})
call("POST", f"/stock-transfers/{tf['id']}/audit")
eq("调出后 WH1=41", qty(A, W1), 41)
w2 = bal(A, W2)[0]
eq("在途 10", w2["in_transit_qty"], 10)
call("POST", f"/stock-transfers/{tf['id']}/void", expect=409)
call("POST", f"/stock-transfers/{tf['id']}/receive")
w2 = bal(A, W2)[0]
eq("调入后 WH2=10", w2["qty"], 10)
eq("在途清零", w2["in_transit_qty"], 0)
eq("调入沿用成本 10", w2["avg_cost"], 10)
call("POST", f"/stock-transfers/{tf['id']}/receive", expect=409)

section("盘点与报损报溢")
ck = call("POST", "/stock-checks", {"warehouse_id": W1})
check("盘点单自动带出库存快照", len(ck["items"]) >= 2)
its = []
for i in ck["items"]:
    act = i["book_qty"]
    if i["product_id"] == A: act -= 3
    if i["product_id"] == B and i["batch_no"] == "B1": act += 2
    its.append({"product_id": i["product_id"], "batch_no": i["batch_no"], "book_qty": i["book_qty"], "actual_qty": act, "unit_cost": i["unit_cost"]})
ck = call("PUT", f"/stock-checks/{ck['id']}", {"items": its})
call("POST", f"/stock-checks/{ck['id']}/audit")
eq("盘亏 3 后 A=38", qty(A, W1), 38)
eq("盘盈 2 后 B1=19", qty(B, W1, "B1"), 19)
adj = call("GET", f"/stock-adjusts?check_id={ck['id']}")["items"]
eq("自动生成 2 张报损报溢单", len(adj), 2)
led = call("GET", "/stock/ledger?biz_type=CHECK_ADJ&page_size=50")["items"]
check("流水类型 CHECK_ADJ", len(led) == 2)
ad = call("POST", "/stock-adjusts", {"warehouse_id": W1, "adjust_type": 1, "reason": "破损", "items": [{"product_id": A, "qty": 1}]})
call("POST", f"/stock-adjusts/{ad['id']}/audit")
eq("报损 1 后 A=37", qty(A, W1), 37)
call("POST", "/stock-adjusts", {"warehouse_id": W1, "adjust_type": 1, "items": [{"product_id": A, "qty": 9999}]})
x = call("GET", "/stock-adjusts?status=0")["items"][0]
call("POST", f"/stock-adjusts/{x['id']}/audit", expect=409)
call("POST", f"/stock-adjusts/{x['id']}/void")

section("收付款与核销(含退货冲减)")
pm = call("POST", "/payments", {"direction": 1, "customer_id": C, "amount": 1000, "method": "转账"})
call("POST", f"/payments/{pm['id']}/settle", {"auto": True}, expect=409)  # 未审核
call("POST", f"/payments/{pm['id']}/audit")
pm = call("POST", f"/payments/{pm['id']}/settle", {"auto": True})
eq("收款单已核销金额 = 800+80-100-40 = 740", pm["settled_amount"], 740)
rc = call("GET", f"/receivables?customer_id={C}&page_size=50")["items"]
check("应收全部结清", all(x["status"] == 2 for x in rc), str([(x["source_no"], x["status"], x["remaining"]) for x in rc]))
st = call("GET", f"/payments/{pm['id']}/settlements")
eq("核销明细 4 条", len(st), 4)
call("DELETE", f"/settlements/{st[0]['id']}")
check("撤销核销后账款恢复未结", any(x["status"] < 2 for x in call("GET", f"/receivables?customer_id={C}&page_size=50")["items"]))
call("POST", f"/payments/{pm['id']}/void", expect=409)  # 仍有核销
pm = call("POST", f"/payments/{pm['id']}/settle", {"auto": True})
eq("重新核销后恢复", pm["settled_amount"], 740)

pp = call("POST", "/payments", {"direction": 2, "supplier_id": S, "amount": 500, "method": "转账"})
call("POST", f"/payments/{pp['id']}/audit")
payables = call("GET", f"/payables?supplier_id={S}&page_size=50")["items"]
big = next(p for p in payables if p["amount"] == 1200)
call("POST", f"/payments/{pp['id']}/settle", {"items": [{"id": big["id"], "amount": 500}]})
big = call("GET", f"/payables/{big['id']}")
eq("部分核销:状态=1 余 700", big["remaining"], 700)
eq("部分核销状态", big["status"], 1)
call("POST", f"/payments/{pp['id']}/settle", {"items": [{"id": big["id"], "amount": 100}]}, expect=409)  # 超过单据余额
call("POST", f"/payments/{pp['id']}/settle", {"items": [{"id": big["id"], "amount": 9999}]}, expect=400)
call("POST", "/payments", {"direction": 1, "amount": 10, "method": "现金"}, expect=400)  # 收款缺客户
supplier = call("GET", f"/suppliers/{S}")
eq("供应商应付余额 = 2000-100-500", supplier["payable_balance"], 1400)

section("发票")
inv = call("POST", "/invoices", {"invoice_no": "FP0001", "direction": 1, "customer_id": C, "amount": 780, "tax_amount": 89.7, "invoice_date": today, "source_no": d1["delivery_no"]})
call("POST", "/invoices", {"invoice_no": "FP0001", "direction": 1, "customer_id": C, "amount": 1, "invoice_date": today}, expect=409)
call("POST", "/invoices", {"invoice_no": "FP0002", "direction": 2, "amount": 1, "invoice_date": today}, expect=400)
eq("发票作废", call("POST", f"/invoices/{inv['id']}/void")["status"], 2)

section("报表与看板")
month = today[:7]
rep = call("GET", f"/reports/stock-summary?date_from={month}-01&date_to={today}")
rowA = next(x for x in rep["items"] if x["product_id"] == A)
eq("收发存 A 期末数量=账面合计", rowA["closing_qty"], qty(A))
eq("收发存 A 期初=0", rowA["opening_qty"], 0)
rs = call("GET", f"/reports/sales?date_from={month}-01&date_to={today}&group=product")
sa = next(x for x in rs["items"] if x["key"] == str(A))
eq("销售报表 A 净销量 = 44-5-0(不可售退货也计退)", sa["net_qty"], 44 - 5 - 2)
check("销售报表有毛利", "profit" in sa and sa["profit"] > 0)
rp = call("GET", f"/reports/purchases?date_from={month}-01&date_to={today}&group=supplier")
eq("采购报表按供应商净额 = 2000-100", rp["totals"]["net_amount"], 1900)
check("销售按客户分组", len(call("GET", f"/reports/sales?group=customer")["items"]) >= 1)
check("按日分组", len(call("GET", f"/reports/sales?group=day")["items"]) >= 1)
ag = call("GET", "/reports/aging?type=payable")
check("应付账龄有数据", len(ag["items"]) == 1 and abs(ag["totals"]["total"] - 1400) < 0.01, str(ag["totals"]))
call("GET", "/reports/aging?type=receivable")
ex = call("GET", "/reports/expiring?days=3650")
check("临期报表有批次", len(ex["items"]) >= 1)
db = call("GET", "/dashboard")
check("看板字段齐全", all(k in db for k in ["counts", "stock", "month", "today", "finance", "pending_audit", "trend", "top_products", "low_items", "recent_logs"]))
eq("看板趋势 14 天", len(db["trend"]), 14)
low = call("GET", "/stock/balances?group=product&low=1")["items"]
check("低库存预警接口可用", isinstance(low, list))
check("操作日志有记录", call("GET", "/logs?page_size=5")["total"] > 20)

section("会计期间结账")
chk = call("GET", f"/periods/{month}/check")
check("结账检查通过(单据已全部审核且账账一致)", chk["ok"], json.dumps(chk, ensure_ascii=False))
call("POST", f"/periods/{month}/close")
r = call("POST", "/purchase-orders", {"supplier_id": S, "items": [{"product_id": A, "qty": 1, "price": 1}]}, expect=409)
check("已结账期间不能新建单据", "已结账" in r["message"], r["message"])
call("POST", f"/periods/{month}/close", expect=409)
call("POST", f"/periods/{month}/reopen")
p = call("POST", "/purchase-orders", {"supplier_id": S, "items": [{"product_id": A, "qty": 1, "price": 1}]})
check("反结账后可新建", p["status"] == 0)
chk = call("GET", f"/periods/{month}/check")
check("存在草稿时检查不通过", not chk["ok"] and chk["pending"])
call("POST", f"/purchase-orders/{p['id']}/submit")
call("POST", f"/purchase-orders/{p['id']}/reject")
call("POST", f"/purchase-orders/{p['id']}/void")
check("期间列表", call("GET", "/periods")[0]["period"] == month)

section("用户管理")
u = call("POST", "/users", {"username": "tester", "real_name": "测试员"})
check("用户列表不返回密码哈希", "password_hash" not in u)
tk = call("POST", "/login", {"username": "tester", "password": "123456"}, token=False)["token"]
saved, TOKEN = TOKEN, tk
call("POST", "/me/password", {"old_password": "bad", "new_password": "abcdef"}, expect=400)
call("POST", "/me/password", {"old_password": "123456", "new_password": "abcdef"})
TOKEN = saved
call("POST", "/login", {"username": "tester", "password": "123456"}, expect=401, token=False)
call("POST", f"/users/{u['id']}/reset-password", {"password": "654321"})
call("POST", "/login", {"username": "tester", "password": "654321"}, token=False)
call("PUT", f"/users/{u['id']}", {"status": 0})
call("POST", "/login", {"username": "tester", "password": "654321"}, expect=401, token=False)
call("DELETE", "/users/1", expect=400)

section("最终对账")
chk = call("GET", f"/periods/{month}/check")
check("库存余额=流水合计、账款=核销合计、锁定/在途一致", chk["issues"] == [], str(chk["issues"]))

print(f"\n通过 {passed} 项,失败 {failed} 项")
sys.exit(1 if failed else 0)
