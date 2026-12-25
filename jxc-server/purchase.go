package main

import (
	"net/http"
)

var purchaseOrder, purchaseReceipt, purchaseReturn *Doc

func init() {
	purchaseOrder = &Doc{
		Path: "purchase-orders", Name: "purchase_order", Table: "purchase_order", ItemTable: "purchase_order_item", FK: "order_id",
		NoCol: "order_no", Prefix: "PO", DateCol: "order_date",
		HCols:   []string{"supplier_id", "order_date", "expect_date", "buyer_id", "remark"},
		ICols:   []string{"product_id", "qty", "price", "tax_rate"},
		Req:     []string{"supplier_id:供应商"},
		Sel:     ", s.name AS supplier_name, s.code AS supplier_code, b.real_name AS buyer_name",
		Joins:   "LEFT JOIN supplier s ON s.id=d.supplier_id LEFT JOIN sys_user b ON b.id=d.buyer_id",
		ItemSel: ", ROUND(i.qty-i.received_qty,4) AS remaining_qty",
		Search:  []string{"s.name", "s.code"}, Filters: []string{"supplier_id", "buyer_id"},
		AuditStatus: 2, VoidStatus: 5, VoidExtra: []int{2}, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, tax, err := calcLines(items, false)
			h["total_amount"], h["tax_amount"] = total, tax
			return err
		},
		CanVoid: func(c *Ctx, h Row, items []Row) error {
			for _, it := range items {
				if num(it["received_qty"]) > 0 {
					return conflict("订单已有入库记录,不能作废;如不再需要请使用「结束订单」")
				}
			}
			return nil
		},
		Extra: func(mux *http.ServeMux, d *Doc) {
			mux.HandleFunc("POST /api/purchase-orders/{id}/close", handle(d.act(func(c *Ctx, id int64) error {
				h, _, err := d.load(c.tx, id)
				if err != nil {
					return err
				}
				if st := toInt(h["status"]); st != 2 && st != 3 {
					return conflict("只有已审核或部分到货的订单可以结束")
				}
				return d.setStatus(c, id, 4, "结束订单", str(h["order_no"]))
			})))
			// 按订单未入库数量生成采购入库单草稿
			mux.HandleFunc("POST /api/purchase-orders/{id}/make-receipt", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
				id, err := pathID(r)
				if err != nil {
					return nil, err
				}
				body, _ := readBody(r)
				var rid int64
				err = withTx(uidOf(r), func(c *Ctx) (e error) { rid, e = makeReceiptFromOrder(c, id, toInt(body["warehouse_id"])); return })
				if err != nil {
					return nil, err
				}
				return purchaseReceipt.full(db, rid)
			}))
		},
	}

	purchaseReceipt = &Doc{
		Path: "purchase-receipts", Name: "purchase_receipt", Table: "purchase_receipt", ItemTable: "purchase_receipt_item", FK: "receipt_id",
		NoCol: "receipt_no", Prefix: "RK", DateCol: "receipt_date",
		HCols: []string{"order_id", "supplier_id", "warehouse_id", "receipt_date", "remark"},
		ICols: []string{"order_item_id", "product_id", "batch_no", "produce_date", "expire_date", "qty", "price"},
		Req:   []string{"supplier_id:供应商", "warehouse_id:入库仓库"},
		Sel:   ", s.name AS supplier_name, w.name AS warehouse_name, po.order_no AS order_no",
		Joins: "LEFT JOIN supplier s ON s.id=d.supplier_id LEFT JOIN warehouse w ON w.id=d.warehouse_id LEFT JOIN purchase_order po ON po.id=d.order_id",
		ItemSel: `, (SELECT COALESCE(SUM(ri.qty),0) FROM purchase_return_item ri JOIN purchase_return r ON r.id=ri.return_id
			WHERE ri.receipt_item_id=i.id AND r.status=2) AS returned_qty`,
		Search: []string{"s.name", "s.code", "po.order_no"}, Filters: []string{"supplier_id", "warehouse_id", "order_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, _, err := calcLines(items, false)
			if err != nil {
				return err
			}
			h["total_amount"] = total
			if oid := toInt(h["order_id"]); oid > 0 {
				o, err := queryRow(c.tx, "SELECT supplier_id FROM purchase_order WHERE id=?", oid)
				if err != nil {
					return err
				}
				if o == nil {
					return bad("来源采购订单不存在")
				}
				if toInt(o["supplier_id"]) != toInt(h["supplier_id"]) {
					return bad("入库单的供应商与采购订单不一致")
				}
			}
			return nil
		},
		OnAudit: auditReceipt,
	}

	purchaseReturn = &Doc{
		Path: "purchase-returns", Name: "purchase_return", Table: "purchase_return", ItemTable: "purchase_return_item", FK: "return_id",
		NoCol: "return_no", Prefix: "CT", DateCol: "return_date",
		HCols:  []string{"receipt_id", "supplier_id", "warehouse_id", "return_date", "reason", "remark"},
		ICols:  []string{"receipt_item_id", "product_id", "batch_no", "qty", "price"},
		Req:    []string{"supplier_id:供应商", "warehouse_id:出库仓库"},
		Sel:    ", s.name AS supplier_name, w.name AS warehouse_name, r.receipt_no AS receipt_no",
		Joins:  "LEFT JOIN supplier s ON s.id=d.supplier_id LEFT JOIN warehouse w ON w.id=d.warehouse_id LEFT JOIN purchase_receipt r ON r.id=d.receipt_id",
		Search: []string{"s.name", "s.code", "r.receipt_no"}, Filters: []string{"supplier_id", "warehouse_id", "receipt_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, _, err := calcLines(items, false)
			h["total_amount"] = total
			return err
		},
		OnAudit: auditPurchaseReturn,
		Extra: func(mux *http.ServeMux, d *Doc) {
			mux.HandleFunc("POST /api/purchase-receipts/{id}/make-return", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
				id, err := pathID(r)
				if err != nil {
					return nil, err
				}
				var rid int64
				err = withTx(uidOf(r), func(c *Ctx) (e error) { rid, e = makeReturnFromReceipt(c, id); return })
				if err != nil {
					return nil, err
				}
				return purchaseReturn.full(db, rid)
			}))
		},
	}
}

func registerPurchase(mux *http.ServeMux) {
	purchaseOrder.register(mux)
	purchaseReceipt.register(mux)
	purchaseReturn.register(mux)
}

func makeReceiptFromOrder(c *Ctx, orderID, warehouseID int64) (int64, error) {
	h, items, err := purchaseOrder.load(c.tx, orderID)
	if err != nil {
		return 0, err
	}
	if st := toInt(h["status"]); st != 2 && st != 3 {
		return 0, conflict("只有已审核或部分到货的订单才能生成入库单")
	}
	if warehouseID == 0 {
		warehouseID = defaultWarehouse(c.tx)
	}
	var lines []any
	for _, it := range items {
		rem := r4(num(it["qty"]) - num(it["received_qty"]))
		if rem > 0 {
			lines = append(lines, Row{"order_item_id": it["id"], "product_id": it["product_id"], "qty": rem, "price": it["price"]})
		}
	}
	if len(lines) == 0 {
		return 0, conflict("该订单已全部入库,没有可入库的数量")
	}
	return purchaseReceipt.Create(c, Row{"order_id": orderID, "supplier_id": h["supplier_id"], "warehouse_id": warehouseID, "items": lines,
		"remark": "来源采购订单 " + str(h["order_no"])})
}

// auditReceipt 采购入库审核:库存增加 → 回写订单已收数量 → 生成应付账款。
func auditReceipt(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
	wh, supplier, orderID := toInt(h["warehouse_id"]), toInt(h["supplier_id"]), toInt(h["order_id"])
	no := str(h["receipt_no"])
	if orderID > 0 {
		o, err := queryRow(c.tx, "SELECT status FROM purchase_order WHERE id=?", orderID)
		if err != nil {
			return err
		}
		if o == nil {
			return bad("来源采购订单不存在")
		}
		if st := toInt(o["status"]); st != 2 && st != 3 {
			return conflict("来源采购订单未审核或已结束,不能入库")
		}
	}
	total := 0.0
	for _, it := range items {
		pid := toInt(it["product_id"])
		p, err := getProduct(c.tx, pid)
		if err != nil {
			return err
		}
		batch, err := normBatch(p, str(it["batch_no"]), true)
		if err != nil {
			return err
		}
		qty, price := num(it["qty"]), num(it["price"])
		if oi := toInt(it["order_item_id"]); oi > 0 {
			o, err := queryRow(c.tx, "SELECT order_id, product_id, qty, received_qty FROM purchase_order_item WHERE id=?", oi)
			if err != nil {
				return err
			}
			if o == nil || toInt(o["order_id"]) != orderID || toInt(o["product_id"]) != pid {
				return bad("入库明细与采购订单明细不匹配(商品【%s】)", str(p["name"]))
			}
			if r4(num(o["received_qty"])+qty) > r4(num(o["qty"])) {
				return conflict("商品【%s】累计入库数量超过订单数量(订单 %v,已入库 %v,本次 %v)",
					str(p["name"]), r4(num(o["qty"])), r4(num(o["received_qty"])), r4(qty))
			}
			if _, err := c.tx.Exec("UPDATE purchase_order_item SET received_qty=ROUND(received_qty+?,4) WHERE id=?", qty, oi); err != nil {
				return err
			}
		}
		if err := stockIn(c, Move{WH: wh, Product: pid, Batch: batch, Qty: qty, Cost: price, Type: "PURCHASE_IN", BizID: id, BizNo: no, Expire: str(it["expire_date"])}); err != nil {
			return err
		}
		if batch != str(it["batch_no"]) {
			if _, err := c.tx.Exec("UPDATE purchase_receipt_item SET batch_no=? WHERE id=?", batch, toInt(it["id"])); err != nil {
				return err
			}
		}
		total += r2(qty * price)
	}
	if orderID > 0 {
		if err := refreshOrderProgress(c, "purchase_order", "purchase_order_item", "order_id", "received_qty", orderID); err != nil {
			return err
		}
	}
	due := addDays(str(h["receipt_date"]), scalarI(c.tx, "SELECT settle_days FROM supplier WHERE id=?", supplier))
	return newPayable(c, supplier, "PURCHASE_RECEIPT", id, no, r2(total), due)
}

// refreshOrderProgress 按已收/已发数量刷新订单状态:全部完成=4,部分=3,否则保持 2。
func refreshOrderProgress(c *Ctx, table, itemTable, fk, doneCol string, orderID int64) error {
	var all, part int64
	rows, err := queryMaps(c.tx, "SELECT qty, "+doneCol+" AS done FROM "+itemTable+" WHERE "+fk+"=?", orderID)
	if err != nil {
		return err
	}
	all = 1
	for _, r := range rows {
		if r4(num(r["done"])) < r4(num(r["qty"])) {
			all = 0
		}
		if num(r["done"]) > 0 {
			part = 1
		}
	}
	st := 2
	if all == 1 && len(rows) > 0 {
		st = 4
	} else if part == 1 {
		st = 3
	}
	_, err = c.tx.Exec("UPDATE "+table+" SET status=?, updated_at=datetime('now','localtime') WHERE id=? AND status IN (2,3,4)", st, orderID)
	return err
}

// auditPurchaseReturn 采购退货审核:库存减少 → 生成负数应付(冲减应付)。
func auditPurchaseReturn(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
	wh, supplier, receiptID := toInt(h["warehouse_id"]), toInt(h["supplier_id"]), toInt(h["receipt_id"])
	no := str(h["return_no"])
	if receiptID > 0 {
		st := scalarI(c.tx, "SELECT status FROM purchase_receipt WHERE id=?", receiptID)
		if st != 2 {
			return conflict("原入库单不存在或未审核,不能退货")
		}
	}
	total := 0.0
	for _, it := range items {
		pid := toInt(it["product_id"])
		p, err := getProduct(c.tx, pid)
		if err != nil {
			return err
		}
		qty, price := num(it["qty"]), num(it["price"])
		batch := str(it["batch_no"])
		if ri := toInt(it["receipt_item_id"]); ri > 0 {
			o, err := queryRow(c.tx, "SELECT i.receipt_id, i.product_id, i.qty, i.batch_no FROM purchase_receipt_item i WHERE i.id=?", ri)
			if err != nil {
				return err
			}
			if o == nil || toInt(o["receipt_id"]) != receiptID || toInt(o["product_id"]) != pid {
				return bad("退货明细与原入库明细不匹配(商品【%s】)", str(p["name"]))
			}
			returned := scalarF(c.tx, `SELECT COALESCE(SUM(ri.qty),0) FROM purchase_return_item ri JOIN purchase_return r ON r.id=ri.return_id
				WHERE ri.receipt_item_id=? AND r.status=2 AND r.id<>?`, ri, id)
			if r4(returned+qty) > r4(num(o["qty"])) {
				return conflict("商品【%s】累计退货数量超过入库数量(入库 %v,已退 %v,本次 %v)", str(p["name"]), r4(num(o["qty"])), r4(returned), r4(qty))
			}
			if batch == "" {
				batch = str(o["batch_no"])
			}
		}
		batch, err = normBatch(p, batch, true)
		if err != nil {
			return err
		}
		if _, err := stockOut(c, Move{WH: wh, Product: pid, Batch: batch, Qty: qty, Type: "PURCHASE_RETURN", BizID: id, BizNo: no}); err != nil {
			return err
		}
		if batch != str(it["batch_no"]) {
			if _, err := c.tx.Exec("UPDATE purchase_return_item SET batch_no=? WHERE id=?", batch, toInt(it["id"])); err != nil {
				return err
			}
		}
		total += r2(qty * price)
	}
	return newPayable(c, supplier, "PURCHASE_RETURN", id, no, -r2(total), str(h["return_date"]))
}

func makeReturnFromReceipt(c *Ctx, receiptID int64) (int64, error) {
	h, items, err := purchaseReceipt.load(c.tx, receiptID)
	if err != nil {
		return 0, err
	}
	if toInt(h["status"]) != 2 {
		return 0, conflict("只有已审核的入库单才能生成退货单")
	}
	var lines []any
	for _, it := range items {
		rem := r4(num(it["qty"]) - num(it["returned_qty"]))
		if rem > 0 {
			lines = append(lines, Row{"receipt_item_id": it["id"], "product_id": it["product_id"], "batch_no": it["batch_no"], "qty": rem, "price": it["price"]})
		}
	}
	if len(lines) == 0 {
		return 0, conflict("该入库单已全部退货")
	}
	return purchaseReturn.Create(c, Row{"receipt_id": receiptID, "supplier_id": h["supplier_id"], "warehouse_id": h["warehouse_id"],
		"items": lines, "remark": "来源入库单 " + str(h["receipt_no"])})
}
