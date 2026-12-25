package main

import (
	"math"
	"net/http"
)

var stockTransfer, stockCheck, stockAdjust *Doc

func init() {
	stockTransfer = &Doc{
		Path: "stock-transfers", Name: "stock_transfer", Table: "stock_transfer", ItemTable: "stock_transfer_item", FK: "transfer_id",
		NoCol: "transfer_no", Prefix: "DB", DateCol: "transfer_date",
		HCols:       []string{"from_warehouse_id", "to_warehouse_id", "transfer_date", "remark"},
		ICols:       []string{"product_id", "batch_no", "qty"},
		Req:         []string{"from_warehouse_id:调出仓库", "to_warehouse_id:调入仓库"},
		Sel:         ", fw.name AS from_warehouse_name, tw.name AS to_warehouse_name",
		Joins:       "LEFT JOIN warehouse fw ON fw.id=d.from_warehouse_id LEFT JOIN warehouse tw ON tw.id=d.to_warehouse_id",
		Filters:     []string{"from_warehouse_id", "to_warehouse_id"},
		AuditStatus: 2, VoidStatus: 4, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			if toInt(h["from_warehouse_id"]) == toInt(h["to_warehouse_id"]) {
				return bad("调出仓库和调入仓库不能相同")
			}
			for n, it := range items {
				it["qty"] = r4(num(it["qty"]))
				if num(it["qty"]) <= 0 {
					return bad("第 %d 行数量必须大于 0", n+1)
				}
			}
			return nil
		},
		// 审核 = 调出:调出仓库存减少,调入仓在途增加
		OnAudit: func(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
			from, to, no := toInt(h["from_warehouse_id"]), toInt(h["to_warehouse_id"]), str(h["transfer_no"])
			for _, it := range items {
				pid, qty := toInt(it["product_id"]), num(it["qty"])
				p, err := getProduct(c.tx, pid)
				if err != nil {
					return err
				}
				batch, err := normBatch(p, str(it["batch_no"]), true)
				if err != nil {
					return err
				}
				exp := scalarS(c.tx, "SELECT expire_date FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?", from, pid, batch)
				if _, err := stockOut(c, Move{WH: from, Product: pid, Batch: batch, Qty: qty, Type: "TRANSFER_OUT", BizID: id, BizNo: no}); err != nil {
					return err
				}
				if err := addInTransit(c, to, pid, batch, qty, exp); err != nil {
					return err
				}
				if batch != str(it["batch_no"]) {
					if _, err := c.tx.Exec("UPDATE stock_transfer_item SET batch_no=? WHERE id=?", batch, toInt(it["id"])); err != nil {
						return err
					}
				}
			}
			return nil
		},
		Extra: func(mux *http.ServeMux, d *Doc) {
			// 确认调入:在途减少,调入仓库存增加(成本沿用调出时的成本)
			mux.HandleFunc("POST /api/stock-transfers/{id}/receive", handle(d.act(func(c *Ctx, id int64) error {
				h, items, err := d.load(c.tx, id)
				if err != nil {
					return err
				}
				if toInt(h["status"]) != 2 {
					return conflict("只有「已调出(在途)」的调拨单才能确认调入")
				}
				if err := guardPeriod(c.tx, today()); err != nil {
					return err
				}
				from, to, no := toInt(h["from_warehouse_id"]), toInt(h["to_warehouse_id"]), str(h["transfer_no"])
				for _, it := range items {
					pid, batch, qty := toInt(it["product_id"]), str(it["batch_no"]), num(it["qty"])
					cost := scalarF(c.tx, `SELECT unit_cost FROM stock_ledger WHERE biz_type='TRANSFER_OUT' AND biz_id=? AND product_id=? AND batch_no=? ORDER BY id LIMIT 1`, id, pid, batch)
					exp := scalarS(c.tx, "SELECT expire_date FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?", from, pid, batch)
					if err := addInTransit(c, to, pid, batch, -qty, ""); err != nil {
						return err
					}
					if err := stockIn(c, Move{WH: to, Product: pid, Batch: batch, Qty: qty, Cost: cost, Type: "TRANSFER_IN", BizID: id, BizNo: no, Expire: exp}); err != nil {
						return err
					}
				}
				return d.setStatus(c, id, 3, "确认调入", no)
			})))
		},
	}

	stockCheck = &Doc{
		Path: "stock-checks", Name: "stock_check", Table: "stock_check", ItemTable: "stock_check_item", FK: "check_id",
		NoCol: "check_no", Prefix: "PD", DateCol: "check_date",
		HCols: []string{"warehouse_id", "check_date", "remark"},
		ICols: []string{"product_id", "batch_no", "book_qty", "actual_qty", "unit_cost"},
		Req:   []string{"warehouse_id:盘点仓库"},
		Sel:   ", w.name AS warehouse_name", Joins: "LEFT JOIN warehouse w ON w.id=d.warehouse_id",
		Filters:     []string{"warehouse_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		// 不传明细时,按仓库(可选按分类)当前库存生成盘点明细,账面数量即快照,实盘数量默认等于账面
		Prepare: func(c *Ctx, m Row) error {
			if len(toRows(m["items"])) > 0 {
				return nil
			}
			wh := toInt(m["warehouse_id"])
			if wh == 0 {
				return bad("盘点仓库不能为空")
			}
			q := `SELECT sb.product_id, sb.batch_no, sb.qty, sb.avg_cost FROM stock_balance sb JOIN product p ON p.id=sb.product_id WHERE sb.warehouse_id=? AND sb.qty<>0`
			args := []any{wh}
			if cid := toInt(m["category_id"]); cid > 0 {
				q += " AND p.category_id=?"
				args = append(args, cid)
			}
			rows, err := queryMaps(c.tx, q+" ORDER BY p.code, sb.batch_no", args...)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return bad("该仓库(范围)内没有库存,无需盘点;如需盘盈新品请手工添加明细")
			}
			lines := make([]any, 0, len(rows))
			for _, r := range rows {
				lines = append(lines, Row{"product_id": r["product_id"], "batch_no": r["batch_no"], "book_qty": r["qty"], "actual_qty": r["qty"], "unit_cost": r["avg_cost"]})
			}
			m["items"] = lines
			return nil
		},
		Calc: func(c *Ctx, h Row, items []Row) error {
			for n, it := range items {
				book := r4(num(it["book_qty"]))
				actual := book
				if v, ok := it["actual_qty"]; ok && v != nil {
					actual = r4(num(v))
				}
				if actual < 0 || book < 0 {
					return bad("第 %d 行数量不能为负数", n+1)
				}
				it["book_qty"], it["actual_qty"], it["diff_qty"] = book, actual, r4(actual-book)
			}
			return nil
		},
		// 审核:盘亏生成报损单、盘盈生成报溢单,并立即审核调整库存
		OnAudit: func(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
			wh, no := toInt(h["warehouse_id"]), str(h["check_no"])
			var gains, losses []any
			for _, it := range items {
				diff := r4(num(it["actual_qty"]) - num(it["book_qty"]))
				if diff == 0 {
					continue
				}
				line := Row{"product_id": it["product_id"], "batch_no": it["batch_no"], "qty": math.Abs(diff), "unit_cost": it["unit_cost"]}
				if diff > 0 {
					gains = append(gains, line)
				} else {
					losses = append(losses, line)
				}
			}
			for _, g := range []struct {
				typ   int
				label string
				lines []any
			}{{1, "盘亏", losses}, {2, "盘盈", gains}} {
				if len(g.lines) == 0 {
					continue
				}
				aid, err := stockAdjust.Create(c, Row{"warehouse_id": wh, "adjust_type": g.typ, "check_id": id, "reason": "盘点 " + no + " " + g.label, "items": g.lines})
				if err != nil {
					return err
				}
				if err := stockAdjust.Audit(c, aid); err != nil {
					return err
				}
			}
			return nil
		},
	}

	stockAdjust = &Doc{
		Path: "stock-adjusts", Name: "stock_adjust", Table: "stock_adjust", ItemTable: "stock_adjust_item", FK: "adjust_id",
		NoCol: "adjust_no", Prefix: "BY",
		HCols:       []string{"warehouse_id", "adjust_type", "check_id", "reason", "remark"},
		ICols:       []string{"product_id", "batch_no", "qty", "unit_cost"},
		Req:         []string{"warehouse_id:仓库", "adjust_type:类型(1报损 2报溢)"},
		Sel:         ", w.name AS warehouse_name, ck.check_no AS check_no",
		Joins:       "LEFT JOIN warehouse w ON w.id=d.warehouse_id LEFT JOIN stock_check ck ON ck.id=d.check_id",
		Filters:     []string{"warehouse_id", "adjust_type", "check_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			if t := toInt(h["adjust_type"]); t != 1 && t != 2 {
				return bad("类型只能是 1(报损)或 2(报溢)")
			}
			total := 0.0
			for n, it := range items {
				it["qty"], it["unit_cost"] = r4(num(it["qty"])), r4(num(it["unit_cost"]))
				if num(it["qty"]) <= 0 {
					return bad("第 %d 行数量必须大于 0", n+1)
				}
				total += r2(num(it["qty"]) * num(it["unit_cost"]))
			}
			h["total_amount"] = r2(total)
			return nil
		},
		OnAudit: func(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
			if err := guardPeriod(c.tx, today()); err != nil {
				return err
			}
			wh, no, typ := toInt(h["warehouse_id"]), str(h["adjust_no"]), toInt(h["adjust_type"])
			biz := "GAIN"
			if typ == 1 {
				biz = "LOSS"
			}
			if toInt(h["check_id"]) > 0 {
				biz = "CHECK_ADJ"
			}
			total := 0.0
			for _, it := range items {
				pid, qty, cost := toInt(it["product_id"]), num(it["qty"]), num(it["unit_cost"])
				p, err := getProduct(c.tx, pid)
				if err != nil {
					return err
				}
				batch, err := normBatch(p, str(it["batch_no"]), true)
				if err != nil {
					return err
				}
				mv := Move{WH: wh, Product: pid, Batch: batch, Qty: qty, Type: biz, BizID: id, BizNo: no}
				if typ == 1 {
					c2, err := stockOut(c, mv)
					if err != nil {
						return err
					}
					if cost <= 0 {
						cost = c2
					}
				} else {
					if cost <= 0 {
						cost = scalarF(c.tx, "SELECT avg_cost FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?", wh, pid, batch)
					}
					if cost <= 0 {
						cost = num(p["cost_price"])
					}
					mv.Cost = cost
					if err := stockIn(c, mv); err != nil {
						return err
					}
				}
				if _, err := c.tx.Exec("UPDATE stock_adjust_item SET batch_no=?, unit_cost=? WHERE id=?", batch, r4(cost), toInt(it["id"])); err != nil {
					return err
				}
				total += r2(qty * cost)
			}
			_, err := c.tx.Exec("UPDATE stock_adjust SET total_amount=? WHERE id=?", r2(total), id)
			return err
		},
	}
}

func registerInventory(mux *http.ServeMux) {
	stockTransfer.register(mux)
	stockCheck.register(mux)
	stockAdjust.register(mux)
}
