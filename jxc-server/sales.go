package main

import (
	"math"
	"net/http"
)

var salesOrder, salesDelivery, salesReturn *Doc

func init() {
	salesOrder = &Doc{
		Path: "sales-orders", Name: "sales_order", Table: "sales_order", ItemTable: "sales_order_item", FK: "order_id",
		NoCol: "order_no", Prefix: "SO", DateCol: "order_date",
		HCols:   []string{"quote_no", "customer_id", "order_date", "delivery_date", "salesman_id", "warehouse_id", "remark"},
		ICols:   []string{"product_id", "qty", "price", "discount_rate", "tax_rate"},
		Req:     []string{"customer_id:客户"},
		Sel:     ", c.name AS customer_name, c.code AS customer_code, u.real_name AS salesman_name, w.name AS warehouse_name",
		Joins:   "LEFT JOIN customer c ON c.id=d.customer_id LEFT JOIN sys_user u ON u.id=d.salesman_id LEFT JOIN warehouse w ON w.id=d.warehouse_id",
		ItemSel: ", ROUND(i.qty-i.shipped_qty,4) AS remaining_qty",
		Search:  []string{"c.name", "c.code"}, Filters: []string{"customer_id", "salesman_id", "warehouse_id"},
		AuditStatus: 2, VoidStatus: 5, VoidExtra: []int{2}, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, tax, err := calcLines(items, true)
			h["total_amount"], h["tax_amount"] = total, tax
			return err
		},
		OnAudit: auditSalesOrder,
		CanVoid: func(c *Ctx, h Row, items []Row) error {
			for _, it := range items {
				if num(it["shipped_qty"]) > 0 {
					return conflict("订单已有出库记录,不能作废;如不再发货请使用「结束订单」")
				}
			}
			return nil
		},
		OnVoid: func(c *Ctx, d *Doc, id int64, h Row, items []Row) error { return releaseOrderLocks(c, id) },
		Extra: func(mux *http.ServeMux, d *Doc) {
			mux.HandleFunc("POST /api/sales-orders/{id}/close", handle(d.act(func(c *Ctx, id int64) error {
				h, _, err := d.load(c.tx, id)
				if err != nil {
					return err
				}
				if st := toInt(h["status"]); st != 2 && st != 3 {
					return conflict("只有已审核或部分发货的订单可以结束")
				}
				if err := releaseOrderLocks(c, id); err != nil {
					return err
				}
				return d.setStatus(c, id, 4, "结束订单", str(h["order_no"]))
			})))
			mux.HandleFunc("POST /api/sales-orders/{id}/make-delivery", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
				id, err := pathID(r)
				if err != nil {
					return nil, err
				}
				var did int64
				err = withTx(uidOf(r), func(c *Ctx) (e error) { did, e = makeDeliveryFromOrder(c, id); return })
				if err != nil {
					return nil, err
				}
				return salesDelivery.full(db, did)
			}))
		},
	}

	salesDelivery = &Doc{
		Path: "sales-deliveries", Name: "sales_delivery", Table: "sales_delivery", ItemTable: "sales_delivery_item", FK: "delivery_id",
		NoCol: "delivery_no", Prefix: "CK", DateCol: "delivery_date",
		HCols: []string{"order_id", "customer_id", "warehouse_id", "delivery_date", "logistics_no", "remark"},
		ICols: []string{"order_item_id", "product_id", "batch_no", "qty", "price"},
		Req:   []string{"customer_id:客户", "warehouse_id:出库仓库"},
		Sel:   ", c.name AS customer_name, w.name AS warehouse_name, so.order_no AS order_no",
		Joins: "LEFT JOIN customer c ON c.id=d.customer_id LEFT JOIN warehouse w ON w.id=d.warehouse_id LEFT JOIN sales_order so ON so.id=d.order_id",
		ItemSel: `, (SELECT COALESCE(SUM(ri.qty),0) FROM sales_return_item ri JOIN sales_return r ON r.id=ri.return_id
			WHERE ri.delivery_item_id=i.id AND r.status=2) AS returned_qty`,
		Search: []string{"c.name", "c.code", "so.order_no"}, Filters: []string{"customer_id", "warehouse_id", "order_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, _, err := calcLines(items, false)
			if err != nil {
				return err
			}
			h["total_amount"] = total
			if oid := toInt(h["order_id"]); oid > 0 {
				o, err := queryRow(c.tx, "SELECT customer_id FROM sales_order WHERE id=?", oid)
				if err != nil {
					return err
				}
				if o == nil {
					return bad("来源销售订单不存在")
				}
				if toInt(o["customer_id"]) != toInt(h["customer_id"]) {
					return bad("出库单的客户与销售订单不一致")
				}
			}
			return nil
		},
		OnAudit: auditDelivery,
	}

	salesReturn = &Doc{
		Path: "sales-returns", Name: "sales_return", Table: "sales_return", ItemTable: "sales_return_item", FK: "return_id",
		NoCol: "return_no", Prefix: "XT", DateCol: "return_date",
		HCols:  []string{"delivery_id", "customer_id", "warehouse_id", "return_date", "reason", "remark"},
		ICols:  []string{"delivery_item_id", "product_id", "batch_no", "qty", "price", "resellable"},
		Req:    []string{"customer_id:客户", "warehouse_id:退回仓库"},
		Sel:    ", c.name AS customer_name, w.name AS warehouse_name, sd.delivery_no AS delivery_no",
		Joins:  "LEFT JOIN customer c ON c.id=d.customer_id LEFT JOIN warehouse w ON w.id=d.warehouse_id LEFT JOIN sales_delivery sd ON sd.id=d.delivery_id",
		Search: []string{"c.name", "c.code", "sd.delivery_no"}, Filters: []string{"customer_id", "warehouse_id", "delivery_id"},
		AuditStatus: 2, VoidStatus: 3, ItemsRequired: true,
		Calc: func(c *Ctx, h Row, items []Row) error {
			total, _, err := calcLines(items, false)
			h["total_amount"] = total
			return err
		},
		OnAudit: auditSalesReturn,
		Extra: func(mux *http.ServeMux, d *Doc) {
			mux.HandleFunc("POST /api/sales-deliveries/{id}/make-return", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
				id, err := pathID(r)
				if err != nil {
					return nil, err
				}
				var rid int64
				err = withTx(uidOf(r), func(c *Ctx) (e error) { rid, e = makeReturnFromDelivery(c, id); return })
				if err != nil {
					return nil, err
				}
				return salesReturn.full(db, rid)
			}))
		},
	}
}

func registerSales(mux *http.ServeMux) {
	salesOrder.register(mux)
	salesDelivery.register(mux)
	salesReturn.register(mux)
}

// checkCredit 信用控制:信用额度为 0 表示不控制。已占用 = 未收应收 + 已审核订单未发货金额。
func checkCredit(c *Ctx, customerID int64, orderTotal float64, excludeOrder int64) error {
	cust, err := queryRow(c.tx, "SELECT name, credit_limit FROM customer WHERE id=?", customerID)
	if err != nil {
		return err
	}
	if cust == nil {
		return bad("客户不存在")
	}
	limit := num(cust["credit_limit"])
	if limit <= 0 {
		return nil
	}
	if n := scalarI(c.tx, `SELECT COUNT(*) FROM receivable WHERE customer_id=? AND status<2 AND due_date IS NOT NULL AND due_date<? AND amount-received_amount>0.005`, customerID, today()); n > 0 {
		return conflict("客户【%s】有 %d 笔逾期未收款项,请先催收后再下单", str(cust["name"]), n)
	}
	ar := scalarF(c.tx, "SELECT COALESCE(SUM(amount-received_amount),0) FROM receivable WHERE customer_id=? AND status<2", customerID)
	open := scalarF(c.tx, `SELECT COALESCE(SUM((i.qty-i.shipped_qty)*i.price*i.discount_rate),0) FROM sales_order_item i
		JOIN sales_order o ON o.id=i.order_id WHERE o.customer_id=? AND o.status IN (2,3) AND o.id<>?`, customerID, excludeOrder)
	if r2(ar+open+orderTotal) > r2(limit) {
		return conflict("超过客户【%s】的信用额度:额度 %.2f,已占用 %.2f(应收 %.2f + 未发货订单 %.2f),本单 %.2f",
			str(cust["name"]), limit, ar+open, ar, open, orderTotal)
	}
	return nil
}

// auditSalesOrder 销售订单审核:信用校验 → 按发货仓库预留库存。
func auditSalesOrder(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
	wh := toInt(h["warehouse_id"])
	if wh == 0 {
		return bad("请先在订单上选择发货仓库(审核时将按该仓库预留库存)")
	}
	if err := checkCredit(c, toInt(h["customer_id"]), num(h["total_amount"]), id); err != nil {
		return err
	}
	for _, it := range items {
		pid, qty := toInt(it["product_id"]), num(it["qty"])
		if err := reserve(c, wh, pid, qty); err != nil {
			return err
		}
		if _, err := c.tx.Exec("UPDATE sales_order_item SET locked_qty=? WHERE id=?", r4(qty), toInt(it["id"])); err != nil {
			return err
		}
	}
	return nil
}

func releaseOrderLocks(c *Ctx, orderID int64) error {
	wh := scalarI(c.tx, "SELECT COALESCE(warehouse_id,0) FROM sales_order WHERE id=?", orderID)
	rows, err := queryMaps(c.tx, "SELECT id, product_id, locked_qty FROM sales_order_item WHERE order_id=? AND locked_qty>0", orderID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := release(c, wh, toInt(r["product_id"]), num(r["locked_qty"]), ""); err != nil {
			return err
		}
		if _, err := c.tx.Exec("UPDATE sales_order_item SET locked_qty=0 WHERE id=?", toInt(r["id"])); err != nil {
			return err
		}
	}
	return nil
}

// auditDelivery 销售出库审核:释放订单预留 → 库存减少并取成本 → 回写订单已发数量 → 生成应收账款。
func auditDelivery(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
	wh, cust, orderID := toInt(h["warehouse_id"]), toInt(h["customer_id"]), toInt(h["order_id"])
	no := str(h["delivery_no"])
	var orderWH int64
	if orderID > 0 {
		o, err := queryRow(c.tx, "SELECT status, warehouse_id, customer_id FROM sales_order WHERE id=?", orderID)
		if err != nil {
			return err
		}
		if o == nil {
			return bad("来源销售订单不存在")
		}
		if st := toInt(o["status"]); st != 2 && st != 3 {
			return conflict("来源销售订单未审核或已结束,不能出库")
		}
		if toInt(o["customer_id"]) != cust {
			return bad("出库单的客户与销售订单不一致")
		}
		orderWH = toInt(o["warehouse_id"])
	}

	// 1. 订单明细校验,先释放预留(预留量属于该订单,出库时应可被本单使用)
	need, prefer := map[int64]float64{}, map[int64]string{}
	for _, it := range items {
		if oi := toInt(it["order_item_id"]); oi > 0 {
			need[oi] += num(it["qty"])
			if prefer[oi] == "" {
				prefer[oi] = str(it["batch_no"])
			}
		}
	}
	for oi, q := range need {
		row, err := queryRow(c.tx, "SELECT order_id, product_id, qty, shipped_qty, locked_qty FROM sales_order_item WHERE id=?", oi)
		if err != nil {
			return err
		}
		if row == nil || toInt(row["order_id"]) != orderID {
			return bad("出库明细与销售订单明细不匹配")
		}
		pid := toInt(row["product_id"])
		if r4(num(row["shipped_qty"])+q) > r4(num(row["qty"])) {
			return conflict("商品【%s】累计出库数量超过订单数量(订单 %v,已出库 %v,本次 %v)",
				scalarS(c.tx, "SELECT name FROM product WHERE id=?", pid), r4(num(row["qty"])), r4(num(row["shipped_qty"])), r4(q))
		}
		rel := math.Min(num(row["locked_qty"]), q)
		if rel > 0 {
			if _, err := release(c, orderWH, pid, rel, prefer[oi]); err != nil {
				return err
			}
		}
		if _, err := c.tx.Exec("UPDATE sales_order_item SET shipped_qty=ROUND(shipped_qty+?,4), locked_qty=ROUND(locked_qty-?,4) WHERE id=?", q, rel, oi); err != nil {
			return err
		}
	}

	// 2. 出库:批次商品未指定批次时按先到期先出自动分配,必要时拆成多行
	totalAmt, totalCost := 0.0, 0.0
	for _, it := range items {
		pid, qty, price := toInt(it["product_id"]), num(it["qty"]), num(it["price"])
		p, err := getProduct(c.tx, pid)
		if err != nil {
			return err
		}
		batch := str(it["batch_no"])
		var segs []seg
		switch {
		case toInt(p["batch_managed"]) != 1:
			segs = []seg{{"", qty}}
		case batch == "":
			if segs, err = allocate(c, wh, pid, qty); err != nil {
				return err
			}
		default:
			segs = []seg{{batch, qty}}
		}
		for i, sg := range segs {
			cost, err := stockOut(c, Move{WH: wh, Product: pid, Batch: sg.batch, Qty: sg.qty, Type: "SALES_OUT", BizID: id, BizNo: no})
			if err != nil {
				return err
			}
			amt := r2(sg.qty * price)
			if i == 0 {
				_, err = c.tx.Exec("UPDATE sales_delivery_item SET batch_no=?, qty=?, cost_price=?, amount=? WHERE id=?", sg.batch, sg.qty, cost, amt, toInt(it["id"]))
			} else {
				_, err = c.tx.Exec(`INSERT INTO sales_delivery_item(delivery_id, order_item_id, product_id, batch_no, qty, price, cost_price, amount) VALUES(?,?,?,?,?,?,?,?)`,
					id, it["order_item_id"], pid, sg.batch, sg.qty, price, cost, amt)
			}
			if err != nil {
				return err
			}
			totalAmt += amt
			totalCost += r2(sg.qty * cost)
		}
	}
	if _, err := c.tx.Exec("UPDATE sales_delivery SET total_amount=?, total_cost=? WHERE id=?", r2(totalAmt), r2(totalCost), id); err != nil {
		return err
	}
	if orderID > 0 {
		if err := refreshOrderProgress(c, "sales_order", "sales_order_item", "order_id", "shipped_qty", orderID); err != nil {
			return err
		}
	}
	due := addDays(str(h["delivery_date"]), scalarI(c.tx, "SELECT settle_days FROM customer WHERE id=?", cust))
	return newReceivable(c, cust, "SALES_DELIVERY", id, no, r2(totalAmt), due)
}

// auditSalesReturn 销售退货审核:可再售的退回库存,不可再售的退回后立即报损;冲减应收。
func auditSalesReturn(c *Ctx, d *Doc, id int64, h Row, items []Row) error {
	wh, cust, deliveryID := toInt(h["warehouse_id"]), toInt(h["customer_id"]), toInt(h["delivery_id"])
	no := str(h["return_no"])
	if deliveryID > 0 && scalarI(c.tx, "SELECT status FROM sales_delivery WHERE id=?", deliveryID) != 2 {
		return conflict("原出库单不存在或未审核,不能退货")
	}
	total := 0.0
	for _, it := range items {
		pid, qty, price := toInt(it["product_id"]), num(it["qty"]), num(it["price"])
		p, err := getProduct(c.tx, pid)
		if err != nil {
			return err
		}
		batch, cost := str(it["batch_no"]), 0.0
		if di := toInt(it["delivery_item_id"]); di > 0 {
			o, err := queryRow(c.tx, "SELECT delivery_id, product_id, qty, batch_no, cost_price FROM sales_delivery_item WHERE id=?", di)
			if err != nil {
				return err
			}
			if o == nil || toInt(o["delivery_id"]) != deliveryID || toInt(o["product_id"]) != pid {
				return bad("退货明细与原出库明细不匹配(商品【%s】)", str(p["name"]))
			}
			returned := scalarF(c.tx, `SELECT COALESCE(SUM(ri.qty),0) FROM sales_return_item ri JOIN sales_return r ON r.id=ri.return_id
				WHERE ri.delivery_item_id=? AND r.status=2 AND r.id<>?`, di, id)
			if r4(returned+qty) > r4(num(o["qty"])) {
				return conflict("商品【%s】累计退货数量超过出库数量(出库 %v,已退 %v,本次 %v)", str(p["name"]), r4(num(o["qty"])), r4(returned), r4(qty))
			}
			if batch == "" {
				batch = str(o["batch_no"])
			}
			cost = num(o["cost_price"])
		}
		if batch, err = normBatch(p, batch, true); err != nil {
			return err
		}
		if cost <= 0 {
			cost = scalarF(c.tx, "SELECT avg_cost FROM stock_balance WHERE warehouse_id=? AND product_id=? AND batch_no=?", wh, pid, batch)
		}
		if cost <= 0 {
			cost = num(p["cost_price"])
		}
		mv := Move{WH: wh, Product: pid, Batch: batch, Qty: qty, Cost: cost, Type: "SALES_RETURN", BizID: id, BizNo: no}
		if err := stockIn(c, mv); err != nil {
			return err
		}
		if toInt(it["resellable"]) == 0 {
			mv.Type = "LOSS"
			if _, err := stockOut(c, mv); err != nil {
				return err
			}
		}
		if batch != str(it["batch_no"]) {
			if _, err := c.tx.Exec("UPDATE sales_return_item SET batch_no=? WHERE id=?", batch, toInt(it["id"])); err != nil {
				return err
			}
		}
		total += r2(qty * price)
	}
	return newReceivable(c, cust, "SALES_RETURN", id, no, -r2(total), str(h["return_date"]))
}

func makeDeliveryFromOrder(c *Ctx, orderID int64) (int64, error) {
	h, items, err := salesOrder.load(c.tx, orderID)
	if err != nil {
		return 0, err
	}
	if st := toInt(h["status"]); st != 2 && st != 3 {
		return 0, conflict("只有已审核或部分发货的订单才能生成出库单")
	}
	var lines []any
	for _, it := range items {
		rem := r4(num(it["qty"]) - num(it["shipped_qty"]))
		if rem > 0 {
			disc := num(it["discount_rate"])
			if disc <= 0 {
				disc = 1
			}
			lines = append(lines, Row{"order_item_id": it["id"], "product_id": it["product_id"], "qty": rem, "price": r4(num(it["price"]) * disc)})
		}
	}
	if len(lines) == 0 {
		return 0, conflict("该订单已全部出库,没有可出库的数量")
	}
	wh := toInt(h["warehouse_id"])
	if wh == 0 {
		wh = defaultWarehouse(c.tx)
	}
	return salesDelivery.Create(c, Row{"order_id": orderID, "customer_id": h["customer_id"], "warehouse_id": wh, "items": lines,
		"remark": "来源销售订单 " + str(h["order_no"])})
}

func makeReturnFromDelivery(c *Ctx, deliveryID int64) (int64, error) {
	h, items, err := salesDelivery.load(c.tx, deliveryID)
	if err != nil {
		return 0, err
	}
	if toInt(h["status"]) != 2 {
		return 0, conflict("只有已审核的出库单才能生成退货单")
	}
	var lines []any
	for _, it := range items {
		rem := r4(num(it["qty"]) - num(it["returned_qty"]))
		if rem > 0 {
			lines = append(lines, Row{"delivery_item_id": it["id"], "product_id": it["product_id"], "batch_no": it["batch_no"], "qty": rem, "price": it["price"], "resellable": 1})
		}
	}
	if len(lines) == 0 {
		return 0, conflict("该出库单已全部退货")
	}
	return salesReturn.Create(c, Row{"delivery_id": deliveryID, "customer_id": h["customer_id"], "warehouse_id": h["warehouse_id"],
		"items": lines, "remark": "来源出库单 " + str(h["delivery_no"])})
}
