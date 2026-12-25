package main

import (
	"fmt"
	"math"
	"net/http"
)

// 库存记账核心:所有库存变动都必须走 stockIn / stockOut,同时写入 stock_ledger(只增不改)。

type Move struct {
	WH, Product int64
	Batch       string
	Qty, Cost   float64
	Type        string // PURCHASE_IN / SALES_OUT / ...
	BizID       int64
	BizNo       string
	Expire      string
}

const fifoOrder = "CASE WHEN expire_date IS NULL OR expire_date='' THEN 1 ELSE 0 END, expire_date, id"

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func getProduct(q Q, id int64) (Row, error) {
	p, err := queryRow(q, `SELECT id, code, name, batch_managed, cost_price, status FROM product WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, bad("商品不存在(ID=%d)", id)
	}
	return p, nil
}

// normBatch:未启用批次管理的商品批次恒为空串;启用后 require=true 时必须填写。
func normBatch(p Row, batch string, require bool) (string, error) {
	if toInt(p["batch_managed"]) != 1 {
		return "", nil
	}
	if batch == "" && require {
		return "", bad("商品【%s】启用了批次管理,请填写批次号", str(p["name"]))
	}
	return batch, nil
}

func whName(q Q, id int64) string { return scalarS(q, "SELECT name FROM warehouse WHERE id=?", id) }

func batchLabel(b string) string {
	if b == "" {
		return ""
	}
	return "批次 " + b
}

func writeLedger(c *Ctx, m Move, dir int, cost, balance float64) error {
	_, err := c.tx.Exec(`INSERT INTO stock_ledger(warehouse_id, product_id, batch_no, biz_type, biz_id, biz_no, direction, qty, unit_cost, amount, balance_qty, biz_time)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.WH, m.Product, m.Batch, m.Type, m.BizID, m.BizNo, dir, r4(m.Qty), r4(cost), r2(m.Qty*cost), r4(balance), c.now)
	return err
}

// stockIn 入库,并按移动加权平均重算成本。
func stockIn(c *Ctx, m Move) error {
	if r4(m.Qty) <= 0 {
		return bad("入库数量必须大于 0")
	}
	row, err := queryRow(c.tx, `SELECT id, qty, avg_cost, expire_date FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?`, m.WH, m.Product, m.Batch)
	if err != nil {
		return err
	}
	var newQty float64
	if row == nil {
		newQty = r4(m.Qty)
		_, err = c.tx.Exec(`INSERT INTO stock_balance(warehouse_id, product_id, batch_no, qty, avg_cost, expire_date) VALUES(?,?,?,?,?,?)`,
			m.WH, m.Product, m.Batch, newQty, r4(m.Cost), nilIfEmpty(m.Expire))
	} else {
		old, oldCost := num(row["qty"]), num(row["avg_cost"])
		newQty = r4(old + m.Qty)
		avg := r4(m.Cost)
		if old > 0 {
			avg = r4((old*oldCost + m.Qty*m.Cost) / newQty)
		}
		exp := str(row["expire_date"])
		if exp == "" {
			exp = m.Expire
		}
		_, err = c.tx.Exec(`UPDATE stock_balance SET qty=?, avg_cost=?, expire_date=?, updated_at=datetime('now','localtime') WHERE id=?`,
			newQty, avg, nilIfEmpty(exp), toInt(row["id"]))
	}
	if err != nil {
		return err
	}
	return writeLedger(c, m, 1, m.Cost, newQty)
}

// stockOut 出库,返回出库成本(加权平均成本)。可用库存 = 现存 - 已锁定,不允许负库存。
func stockOut(c *Ctx, m Move) (float64, error) {
	if r4(m.Qty) <= 0 {
		return 0, bad("出库数量必须大于 0")
	}
	row, err := queryRow(c.tx, `SELECT id, qty, locked_qty, avg_cost FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?`, m.WH, m.Product, m.Batch)
	if err != nil {
		return 0, err
	}
	avail := 0.0
	if row != nil {
		avail = num(row["qty"]) - num(row["locked_qty"])
	}
	if row == nil || r4(avail) < r4(m.Qty) {
		return 0, conflict("库存不足:商品【%s】%s(仓库:%s)可用 %v,需要 %v",
			scalarS(c.tx, "SELECT name FROM product WHERE id=?", m.Product), batchLabel(m.Batch), whName(c.tx, m.WH), r4(avail), r4(m.Qty))
	}
	newQty := r4(num(row["qty"]) - m.Qty)
	if _, err = c.tx.Exec(`UPDATE stock_balance SET qty=?, updated_at=datetime('now','localtime') WHERE id=?`, newQty, toInt(row["id"])); err != nil {
		return 0, err
	}
	cost := num(row["avg_cost"])
	return cost, writeLedger(c, m, -1, cost, newQty)
}

// addInTransit 调整在途数量(调拨在途挂在调入仓库的余额行上)。
func addInTransit(c *Ctx, wh, pid int64, batch string, delta float64, expire string) error {
	row, err := queryRow(c.tx, `SELECT id, in_transit_qty FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?`, wh, pid, batch)
	if err != nil {
		return err
	}
	if row == nil {
		if delta < 0 {
			return conflict("在途库存不存在,无法扣减")
		}
		_, err = c.tx.Exec(`INSERT INTO stock_balance(warehouse_id, product_id, batch_no, qty, in_transit_qty, avg_cost, expire_date) VALUES(?,?,?,?,?,?,?)`,
			wh, pid, batch, 0, r4(delta), 0, nilIfEmpty(expire))
		return err
	}
	n := r4(num(row["in_transit_qty"]) + delta)
	if n < 0 {
		return conflict("在途库存不足,无法扣减")
	}
	_, err = c.tx.Exec(`UPDATE stock_balance SET in_transit_qty=?, updated_at=datetime('now','localtime') WHERE id=?`, n, toInt(row["id"]))
	return err
}

type seg struct {
	batch string
	qty   float64
}

// allocate 按先到期先出、先进先出从可用库存中分配批次。
func allocate(c *Ctx, wh, pid int64, qty float64) ([]seg, error) {
	rows, err := queryMaps(c.tx, `SELECT batch_no, qty, locked_qty FROM stock_balance WHERE warehouse_id=? AND product_id=? AND qty-locked_qty>0 ORDER BY `+fifoOrder, wh, pid)
	if err != nil {
		return nil, err
	}
	need := r4(qty)
	var out []seg
	for _, r := range rows {
		avail := r4(num(r["qty"]) - num(r["locked_qty"]))
		take := math.Min(avail, need)
		if take > 0 {
			out = append(out, seg{str(r["batch_no"]), r4(take)})
			need = r4(need - take)
		}
		if need <= 0 {
			break
		}
	}
	if need > eps {
		return nil, conflict("库存不足:商品【%s】(仓库:%s)可用 %v,需要 %v",
			scalarS(c.tx, "SELECT name FROM product WHERE id=?", pid), whName(c.tx, wh), r4(qty-need), r4(qty))
	}
	return out, nil
}

// reserve 为销售订单预留库存(增加 locked_qty),按先到期先出分配到各批次。
func reserve(c *Ctx, wh, pid int64, qty float64) error {
	segs, err := allocate(c, wh, pid, qty)
	if err != nil {
		return err
	}
	for _, s := range segs {
		if _, err := c.tx.Exec(`UPDATE stock_balance SET locked_qty=locked_qty+?, updated_at=datetime('now','localtime') WHERE warehouse_id=? AND product_id=? AND batch_no=?`,
			s.qty, wh, pid, s.batch); err != nil {
			return err
		}
	}
	return nil
}

// release 释放预留库存,优先释放 prefer 批次。库存总锁定量不足时按实际可释放量处理。
func release(c *Ctx, wh, pid int64, qty float64, prefer string) (float64, error) {
	rows, err := queryMaps(c.tx, `SELECT id, locked_qty FROM stock_balance WHERE warehouse_id=? AND product_id=? AND locked_qty>0 ORDER BY (batch_no=?) DESC, `+fifoOrder, wh, pid, prefer)
	if err != nil {
		return 0, err
	}
	need, done := r4(qty), 0.0
	for _, r := range rows {
		if need <= 0 {
			break
		}
		take := math.Min(num(r["locked_qty"]), need)
		if _, err := c.tx.Exec(`UPDATE stock_balance SET locked_qty=ROUND(locked_qty-?,4), updated_at=datetime('now','localtime') WHERE id=?`, take, toInt(r["id"])); err != nil {
			return done, err
		}
		need = r4(need - take)
		done = r4(done + take)
	}
	return done, nil
}

// ---------------------------------------------------------------- 库存查询接口

func registerStock(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/stock/balances", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		qv := r.URL.Query()
		if qv.Get("group") == "product" {
			// 按商品汇总(跨仓库、跨批次)
			inner := `SELECT p.id AS product_id, p.code, p.name, p.spec, un.name AS unit_name, c.name AS category_name, p.safe_stock, p.max_stock,
				COALESCE(SUM(sb.qty),0) AS qty, COALESCE(SUM(sb.locked_qty),0) AS locked_qty, COALESCE(SUM(sb.in_transit_qty),0) AS in_transit_qty,
				COALESCE(SUM(sb.qty-sb.locked_qty),0) AS available_qty, COALESCE(SUM(sb.qty*sb.avg_cost),0) AS stock_value,
				CASE WHEN p.safe_stock>0 AND COALESCE(SUM(sb.qty),0) < p.safe_stock THEN 1 ELSE 0 END AS low
				FROM product p LEFT JOIN stock_balance sb ON sb.product_id=p.id`
			var args []any
			if v := qv.Get("warehouse_id"); v != "" {
				inner += " AND sb.warehouse_id=?"
				args = append(args, v)
			}
			inner += " LEFT JOIN unit un ON un.id=p.base_unit_id LEFT JOIN product_category c ON c.id=p.category_id WHERE p.status=1"
			if v := qv.Get("category_id"); v != "" {
				inner += " AND p.category_id=?"
				args = append(args, v)
			}
			if v := qv.Get("q"); v != "" {
				inner += " AND (p.code LIKE ? OR p.name LIKE ?)"
				args = append(args, "%"+v+"%", "%"+v+"%")
			}
			inner += " GROUP BY p.id"
			wh := &Where{}
			if qv.Get("low") == "1" {
				wh.And("x.low=1")
			}
			if qv.Get("include_zero") != "1" {
				wh.And("(x.qty<>0 OR x.locked_qty<>0 OR x.in_transit_qty<>0 OR x.low=1)")
			}
			return pagedWith(db, "SELECT * FROM ("+inner+") x", args, rewriteX(wh), "x.code", r)
		}
		wh := &Where{}
		wh.Like(qv.Get("q"), "p.code", "p.name", "sb.batch_no")
		for k, col := range map[string]string{"warehouse_id": "sb.warehouse_id", "product_id": "sb.product_id", "category_id": "p.category_id", "batch_no": "sb.batch_no"} {
			if v := qv.Get(k); v != "" {
				wh.And(col+"=?", v)
			}
		}
		if qv.Get("include_zero") != "1" {
			wh.And("(sb.qty<>0 OR sb.locked_qty<>0 OR sb.in_transit_qty<>0)")
		}
		base := `SELECT sb.*, p.code AS product_code, p.name AS product_name, p.spec AS product_spec, un.name AS unit_name, w.name AS warehouse_name,
			p.safe_stock, (sb.qty-sb.locked_qty) AS available_qty, ROUND(sb.qty*sb.avg_cost,2) AS stock_value
			FROM stock_balance sb JOIN product p ON p.id=sb.product_id JOIN warehouse w ON w.id=sb.warehouse_id LEFT JOIN unit un ON un.id=p.base_unit_id`
		return paged(db, base, wh, "p.code, w.code, sb.batch_no", r)
	}))

	mux.HandleFunc("GET /api/stock/ledger", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		qv := r.URL.Query()
		wh := &Where{}
		wh.Like(qv.Get("q"), "l.biz_no", "p.code", "p.name", "l.batch_no")
		for k, col := range map[string]string{"warehouse_id": "l.warehouse_id", "product_id": "l.product_id", "biz_type": "l.biz_type", "batch_no": "l.batch_no"} {
			if v := qv.Get(k); v != "" {
				wh.And(col+"=?", v)
			}
		}
		if v := qv.Get("date_from"); v != "" {
			wh.And("l.biz_time>=?", v+" 00:00:00")
		}
		if v := qv.Get("date_to"); v != "" {
			wh.And("l.biz_time<=?", v+" 23:59:59")
		}
		base := `SELECT l.*, p.code AS product_code, p.name AS product_name, w.name AS warehouse_name
			FROM stock_ledger l JOIN product p ON p.id=l.product_id JOIN warehouse w ON w.id=l.warehouse_id`
		return paged(db, base, wh, "l.id DESC", r)
	}))

	// 指定仓库、商品的可用批次(按先到期先出排序),开单时用于选批次、看可用量。
	mux.HandleFunc("GET /api/stock/batches", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		qv := r.URL.Query()
		if qv.Get("warehouse_id") == "" || qv.Get("product_id") == "" {
			return nil, bad("需要 warehouse_id 和 product_id")
		}
		rows, err := queryMaps(db, `SELECT batch_no, qty, locked_qty, ROUND(qty-locked_qty,4) AS available_qty, avg_cost, expire_date
			FROM stock_balance WHERE warehouse_id=? AND product_id=? AND qty<>0 ORDER BY `+fifoOrder, qv.Get("warehouse_id"), qv.Get("product_id"))
		if err != nil {
			return nil, err
		}
		var q, l float64
		for _, x := range rows {
			q += num(x["qty"])
			l += num(x["locked_qty"])
		}
		return Row{"batches": rows, "qty": r4(q), "locked_qty": r4(l), "available_qty": r4(q - l)}, nil
	}))

	mux.HandleFunc("GET /api/logs", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		qv := r.URL.Query()
		wh := &Where{}
		wh.Like(qv.Get("q"), "o.detail", "o.doc_type", "o.action", "u.real_name")
		if v := qv.Get("doc_type"); v != "" {
			wh.And("o.doc_type=?", v)
		}
		if v := qv.Get("doc_id"); v != "" {
			wh.And("o.doc_id=?", v)
		}
		if v := qv.Get("user_id"); v != "" {
			wh.And("o.user_id=?", v)
		}
		base := `SELECT o.*, u.real_name AS user_name FROM operation_log o LEFT JOIN sys_user u ON u.id=o.user_id`
		return paged(db, base, wh, "o.id DESC", r)
	}))
}

// rewriteX 当前 Where 已经直接使用 x. 前缀,原样返回(保留函数是为了让意图清晰)。
func rewriteX(w *Where) *Where { return w }

func fmtQty(f float64) string { return fmt.Sprintf("%g", r4(f)) }
