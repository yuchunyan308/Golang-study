package main

import (
	"net/http"
	"sort"
	"time"
)

func dateRange(r *http.Request) (from, to string) {
	qv := r.URL.Query()
	from, to = qv.Get("date_from"), qv.Get("date_to")
	if to == "" {
		to = today()
	}
	if from == "" {
		from = time.Now().Format("2006-01") + "-01"
	}
	return
}

func registerReports(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/reports/stock-summary", handle(reportStockSummary))
	mux.HandleFunc("GET /api/reports/sales", handle(func(w http.ResponseWriter, r *http.Request) (any, error) { return tradeReport(r, true) }))
	mux.HandleFunc("GET /api/reports/purchases", handle(func(w http.ResponseWriter, r *http.Request) (any, error) { return tradeReport(r, false) }))
	mux.HandleFunc("GET /api/reports/aging", handle(reportAging))
	mux.HandleFunc("GET /api/reports/expiring", handle(reportExpiring))
	mux.HandleFunc("GET /api/dashboard", handle(dashboard))
}

// 收发存汇总:期初、本期收入、本期发出、期末(数量与金额),数据来自库存流水。
func reportStockSummary(w http.ResponseWriter, r *http.Request) (any, error) {
	qv := r.URL.Query()
	from, to := dateRange(r)
	f, t := from+" 00:00:00", to+" 23:59:59"
	sqlStr := `SELECT p.id AS product_id, p.code, p.name, p.spec, un.name AS unit_name,
		COALESCE(SUM(CASE WHEN l.biz_time < ? THEN l.direction*l.qty END),0) AS opening_qty,
		COALESCE(SUM(CASE WHEN l.biz_time < ? THEN l.direction*l.amount END),0) AS opening_amount,
		COALESCE(SUM(CASE WHEN l.biz_time >= ? AND l.biz_time <= ? AND l.direction=1 THEN l.qty END),0) AS in_qty,
		COALESCE(SUM(CASE WHEN l.biz_time >= ? AND l.biz_time <= ? AND l.direction=1 THEN l.amount END),0) AS in_amount,
		COALESCE(SUM(CASE WHEN l.biz_time >= ? AND l.biz_time <= ? AND l.direction=-1 THEN l.qty END),0) AS out_qty,
		COALESCE(SUM(CASE WHEN l.biz_time >= ? AND l.biz_time <= ? AND l.direction=-1 THEN l.amount END),0) AS out_amount
		FROM stock_ledger l JOIN product p ON p.id=l.product_id LEFT JOIN unit un ON un.id=p.base_unit_id
		WHERE l.biz_time <= ?`
	args := []any{f, f, f, t, f, t, f, t, f, t, t}
	if v := qv.Get("warehouse_id"); v != "" {
		sqlStr += " AND l.warehouse_id=?"
		args = append(args, v)
	}
	if v := qv.Get("category_id"); v != "" {
		sqlStr += " AND p.category_id=?"
		args = append(args, v)
	}
	if v := qv.Get("q"); v != "" {
		sqlStr += " AND (p.code LIKE ? OR p.name LIKE ?)"
		args = append(args, "%"+v+"%", "%"+v+"%")
	}
	rows, err := queryMaps(db, sqlStr+" GROUP BY p.id ORDER BY p.code", args...)
	if err != nil {
		return nil, err
	}
	out := []Row{}
	tot := Row{"opening_amount": 0.0, "in_amount": 0.0, "out_amount": 0.0, "closing_amount": 0.0}
	add := func(k string, v float64) { tot[k] = r2(num(tot[k]) + v) }
	for _, x := range rows {
		oq, oa, iq, ia, xq, xa := num(x["opening_qty"]), num(x["opening_amount"]), num(x["in_qty"]), num(x["in_amount"]), num(x["out_qty"]), num(x["out_amount"])
		if r4(oq) == 0 && r4(iq) == 0 && r4(xq) == 0 {
			continue
		}
		cq, ca := r4(oq+iq-xq), r2(oa+ia-xa)
		x["opening_qty"], x["in_qty"], x["out_qty"] = r4(oq), r4(iq), r4(xq)
		x["opening_amount"], x["in_amount"], x["out_amount"] = r2(oa), r2(ia), r2(xa)
		x["closing_qty"], x["closing_amount"] = cq, ca
		if avg := (oa + ca) / 2; avg > 0 {
			x["turnover"] = r2(xa / avg) // 期间周转次数 = 发出金额 / 平均库存金额
		} else {
			x["turnover"] = 0.0
		}
		add("opening_amount", oa)
		add("in_amount", ia)
		add("out_amount", xa)
		add("closing_amount", ca)
		out = append(out, x)
	}
	return Row{"date_from": from, "date_to": to, "items": out, "totals": tot}, nil
}

type grpDef struct{ k, code, name, join string }

func groupDef(group string, doc, item, dateCol, partner, partnerTable string) (grpDef, error) {
	switch group {
	case "", "product":
		return grpDef{item + ".product_id", "p.code", "p.name", "JOIN product p ON p.id=" + item + ".product_id"}, nil
	case "customer", "supplier":
		return grpDef{doc + "." + partner, "pt.code", "pt.name", "JOIN " + partnerTable + " pt ON pt.id=" + doc + "." + partner}, nil
	case "day":
		return grpDef{doc + "." + dateCol, doc + "." + dateCol, "''", ""}, nil
	case "month":
		return grpDef{"substr(" + doc + "." + dateCol + ",1,7)", "substr(" + doc + "." + dateCol + ",1,7)", "''", ""}, nil
	}
	return grpDef{}, bad("group 只能是 product/customer(supplier)/day/month")
}

// tradeReport 销售/采购汇总,按商品、往来单位、日、月分组;已扣除退货。销售额外给出成本与毛利。
func tradeReport(r *http.Request, sales bool) (any, error) {
	qv := r.URL.Query()
	from, to := dateRange(r)
	group := qv.Get("group")
	var (
		doc, item, dateCol, partner, ptable string
		rdoc, ritem, rdate                  string
		docTbl, itemTbl, retTbl, retItemTbl string
		costExpr, retCostExpr, retCostJoin  string
		fkDoc, fkRet                        string
	)
	if sales {
		doc, item, dateCol, partner, ptable = "d", "i", "delivery_date", "customer_id", "customer"
		docTbl, itemTbl, fkDoc = "sales_delivery", "sales_delivery_item", "delivery_id"
		retTbl, retItemTbl, fkRet = "sales_return", "sales_return_item", "return_id"
		rdoc, ritem, rdate = "d", "i", "return_date"
		costExpr = "SUM(i.qty*i.cost_price)"
		retCostExpr = "SUM(i.qty*COALESCE(o.cost_price,0))"
		retCostJoin = "LEFT JOIN sales_delivery_item o ON o.id=i.delivery_item_id"
	} else {
		doc, item, dateCol, partner, ptable = "d", "i", "receipt_date", "supplier_id", "supplier"
		docTbl, itemTbl, fkDoc = "purchase_receipt", "purchase_receipt_item", "receipt_id"
		retTbl, retItemTbl, fkRet = "purchase_return", "purchase_return_item", "return_id"
		rdoc, ritem, rdate = "d", "i", "return_date"
		costExpr, retCostExpr = "0", "0"
	}
	if sales && group == "supplier" || !sales && group == "customer" {
		return nil, bad("该报表不支持此分组")
	}
	g, err := groupDef(group, doc, item, dateCol, partner, ptable)
	if err != nil {
		return nil, err
	}
	gr, _ := groupDef(group, rdoc, ritem, rdate, partner, ptable)

	extra, args := "", []any{from, to}
	if v := qv.Get("product_id"); v != "" {
		extra += " AND i.product_id=?"
		args = append(args, v)
	}
	if v := qv.Get(partner); v != "" {
		extra += " AND d." + partner + "=?"
		args = append(args, v)
	}
	main, err := queryMaps(db, "SELECT "+g.k+" AS k, "+g.code+" AS code, "+g.name+" AS name, SUM(i.qty) AS qty, SUM(i.amount) AS amount, "+costExpr+" AS cost FROM "+
		itemTbl+" i JOIN "+docTbl+" d ON d.id=i."+fkDoc+" AND d.status=2 "+g.join+" WHERE d."+dateCol+">=? AND d."+dateCol+"<=?"+extra+" GROUP BY 1", args...)
	if err != nil {
		return nil, err
	}
	rets, err := queryMaps(db, "SELECT "+gr.k+" AS k, SUM(i.qty) AS qty, SUM(i.amount) AS amount, "+retCostExpr+" AS cost FROM "+
		retItemTbl+" i JOIN "+retTbl+" d ON d.id=i."+fkRet+" AND d.status=2 "+retCostJoin+" "+gr.join+" WHERE d."+rdate+">=? AND d."+rdate+"<=?"+extra+" GROUP BY 1", args...)
	if err != nil {
		return nil, err
	}
	retBy := map[string]Row{}
	for _, x := range rets {
		retBy[str(x["k"])] = x
	}
	// 只有退货没有发货的分组也要显示:先把主表键放进去,再补上只有退货的键
	seen := map[string]bool{}
	items := []Row{}
	var tq, ta, tc float64
	emit := func(k, code, name string, q, a, c float64) {
		rt := retBy[k]
		nq, na, nc := q-num(rt["qty"]), a-num(rt["amount"]), c-num(rt["cost"])
		row := Row{"key": k, "code": code, "name": name, "qty": r4(q), "amount": r2(a), "return_qty": r4(num(rt["qty"])), "return_amount": r2(num(rt["amount"])),
			"net_qty": r4(nq), "net_amount": r2(na)}
		if sales {
			row["net_cost"], row["profit"] = r2(nc), r2(na-nc)
			if na != 0 {
				row["margin"] = r4((na - nc) / na)
			} else {
				row["margin"] = 0.0
			}
		}
		items = append(items, row)
		tq, ta, tc = tq+nq, ta+na, tc+nc
	}
	for _, x := range main {
		k := str(x["k"])
		seen[k] = true
		emit(k, str(x["code"]), str(x["name"]), num(x["qty"]), num(x["amount"]), num(x["cost"]))
	}
	for k := range retBy {
		if !seen[k] {
			emit(k, k, "", 0, 0, 0)
		}
	}
	if group == "day" || group == "month" {
		sort.Slice(items, func(i, j int) bool { return str(items[i]["key"]) < str(items[j]["key"]) })
	} else {
		sort.Slice(items, func(i, j int) bool { return num(items[i]["net_amount"]) > num(items[j]["net_amount"]) })
	}
	tot := Row{"net_qty": r4(tq), "net_amount": r2(ta)}
	if sales {
		tot["net_cost"], tot["profit"] = r2(tc), r2(ta-tc)
	}
	return Row{"date_from": from, "date_to": to, "group": group, "items": items, "totals": tot}, nil
}

// 账龄分析:按往来单位汇总未结金额,按逾期天数分段。
func reportAging(w http.ResponseWriter, r *http.Request) (any, error) {
	a := acctAR
	if r.URL.Query().Get("type") == "payable" {
		a = acctAP
	}
	rem := "(t.amount-t." + a.paidCol + ")"
	days := "CAST(julianday(date('now','localtime')) - julianday(t.due_date) AS INTEGER)"
	notDue := "(t.due_date IS NULL OR t.due_date>=date('now','localtime'))"
	sumIf := func(cond string) string { return "ROUND(SUM(CASE WHEN " + cond + " THEN " + rem + " ELSE 0 END),2)" }
	rows, err := queryMaps(db, "SELECT pt.id AS partner_id, pt.code, pt.name, "+
		sumIf(notDue)+" AS not_due, "+
		sumIf("NOT "+notDue+" AND "+days+" BETWEEN 1 AND 30")+" AS d1_30, "+
		sumIf("NOT "+notDue+" AND "+days+" BETWEEN 31 AND 60")+" AS d31_60, "+
		sumIf("NOT "+notDue+" AND "+days+" BETWEEN 61 AND 90")+" AS d61_90, "+
		sumIf("NOT "+notDue+" AND "+days+" > 90")+" AS d90_plus, ROUND(SUM("+rem+"),2) AS total "+
		"FROM "+a.table+" t JOIN "+a.partnerTable+" pt ON pt.id=t."+a.partnerCol+" WHERE t.status<2 GROUP BY pt.id HAVING ABS(SUM("+rem+"))>0.004 ORDER BY total DESC")
	if err != nil {
		return nil, err
	}
	tot := Row{}
	for _, k := range []string{"not_due", "d1_30", "d31_60", "d61_90", "d90_plus", "total"} {
		s := 0.0
		for _, x := range rows {
			s += num(x[k])
		}
		tot[k] = r2(s)
	}
	return Row{"type": a.table, "items": rows, "totals": tot}, nil
}

// 临期/过期批次。
func reportExpiring(w http.ResponseWriter, r *http.Request) (any, error) {
	days := toInt(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 30
	}
	rows, err := queryMaps(db, `SELECT sb.warehouse_id, w.name AS warehouse_name, sb.product_id, p.code AS product_code, p.name AS product_name,
		sb.batch_no, sb.qty, sb.expire_date, CAST(julianday(sb.expire_date)-julianday(date('now','localtime')) AS INTEGER) AS days_left
		FROM stock_balance sb JOIN product p ON p.id=sb.product_id JOIN warehouse w ON w.id=sb.warehouse_id
		WHERE sb.qty>0 AND sb.expire_date IS NOT NULL AND sb.expire_date<>'' AND sb.expire_date<=date('now','localtime',?)
		ORDER BY sb.expire_date`, "+"+str(days)+" day")
	return Row{"days": days, "items": rows}, err
}

func dashboard(w http.ResponseWriter, r *http.Request) (any, error) {
	now := time.Now()
	m0, t0 := now.Format("2006-01")+"-01", today()
	net := func(from, to string) (sales, cost, purchase float64) {
		sales = scalarF(db, "SELECT COALESCE(SUM(total_amount),0) FROM sales_delivery WHERE status=2 AND delivery_date>=? AND delivery_date<=?", from, to) -
			scalarF(db, "SELECT COALESCE(SUM(total_amount),0) FROM sales_return WHERE status=2 AND return_date>=? AND return_date<=?", from, to)
		cost = scalarF(db, "SELECT COALESCE(SUM(total_cost),0) FROM sales_delivery WHERE status=2 AND delivery_date>=? AND delivery_date<=?", from, to) -
			scalarF(db, `SELECT COALESCE(SUM(i.qty*COALESCE(o.cost_price,0)),0) FROM sales_return_item i JOIN sales_return d ON d.id=i.return_id AND d.status=2
				LEFT JOIN sales_delivery_item o ON o.id=i.delivery_item_id WHERE d.return_date>=? AND d.return_date<=?`, from, to)
		purchase = scalarF(db, "SELECT COALESCE(SUM(total_amount),0) FROM purchase_receipt WHERE status=2 AND receipt_date>=? AND receipt_date<=?", from, to) -
			scalarF(db, "SELECT COALESCE(SUM(total_amount),0) FROM purchase_return WHERE status=2 AND return_date>=? AND return_date<=?", from, to)
		return
	}
	ms, mc, mp := net(m0, t0)
	ts, _, tp := net(t0, t0)

	out := Row{}
	out["counts"] = Row{
		"products":   scalarI(db, "SELECT COUNT(*) FROM product WHERE status=1"),
		"suppliers":  scalarI(db, "SELECT COUNT(*) FROM supplier WHERE status=1"),
		"customers":  scalarI(db, "SELECT COUNT(*) FROM customer WHERE status=1"),
		"warehouses": scalarI(db, "SELECT COUNT(*) FROM warehouse WHERE status=1"),
	}
	out["stock"] = Row{
		"qty":   r4(scalarF(db, "SELECT COALESCE(SUM(qty),0) FROM stock_balance")),
		"value": r2(scalarF(db, "SELECT COALESCE(SUM(qty*avg_cost),0) FROM stock_balance")),
		"low_count": scalarI(db, `SELECT COUNT(*) FROM (SELECT p.id FROM product p LEFT JOIN stock_balance sb ON sb.product_id=p.id
			WHERE p.status=1 AND p.safe_stock>0 GROUP BY p.id HAVING COALESCE(SUM(sb.qty),0) < p.safe_stock)`),
		"expiring_count": scalarI(db, `SELECT COUNT(*) FROM stock_balance WHERE qty>0 AND expire_date IS NOT NULL AND expire_date<>'' AND expire_date<=date('now','localtime','+30 day')`),
	}
	out["month"] = Row{"sales": r2(ms), "purchase": r2(mp), "profit": r2(ms - mc)}
	out["today"] = Row{"sales": r2(ts), "purchase": r2(tp)}
	out["finance"] = Row{
		"receivable":         r2(scalarF(db, "SELECT COALESCE(SUM(amount-received_amount),0) FROM receivable WHERE status<2")),
		"payable":            r2(scalarF(db, "SELECT COALESCE(SUM(amount-paid_amount),0) FROM payable WHERE status<2")),
		"receivable_overdue": r2(scalarF(db, "SELECT COALESCE(SUM(amount-received_amount),0) FROM receivable WHERE status<2 AND due_date IS NOT NULL AND due_date<date('now','localtime')")),
		"payable_overdue":    r2(scalarF(db, "SELECT COALESCE(SUM(amount-paid_amount),0) FROM payable WHERE status<2 AND due_date IS NOT NULL AND due_date<date('now','localtime')")),
	}
	pend := Row{}
	for k, tb := range map[string]string{"purchase_orders": "purchase_order", "purchase_receipts": "purchase_receipt", "purchase_returns": "purchase_return",
		"sales_orders": "sales_order", "sales_deliveries": "sales_delivery", "sales_returns": "sales_return", "stock_transfers": "stock_transfer",
		"stock_checks": "stock_check", "stock_adjusts": "stock_adjust", "payments": "payment"} {
		pend[k] = scalarI(db, "SELECT COUNT(*) FROM "+tb+" WHERE status=1")
	}
	out["pending_audit"] = pend

	// 近 14 天出库/入库金额
	start := now.AddDate(0, 0, -13).Format("2006-01-02")
	sm, pm := map[string]float64{}, map[string]float64{}
	rows, _ := queryMaps(db, "SELECT delivery_date AS d, SUM(total_amount) AS v FROM sales_delivery WHERE status=2 AND delivery_date>=? GROUP BY 1", start)
	for _, x := range rows {
		sm[str(x["d"])] = num(x["v"])
	}
	rows, _ = queryMaps(db, "SELECT receipt_date AS d, SUM(total_amount) AS v FROM purchase_receipt WHERE status=2 AND receipt_date>=? GROUP BY 1", start)
	for _, x := range rows {
		pm[str(x["d"])] = num(x["v"])
	}
	trend := []Row{}
	for i := 13; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		trend = append(trend, Row{"date": d, "sales": r2(sm[d]), "purchase": r2(pm[d])})
	}
	out["trend"] = trend
	out["top_products"], _ = queryMaps(db, `SELECT p.id, p.code, p.name, ROUND(SUM(i.qty),4) AS qty, ROUND(SUM(i.amount),2) AS amount
		FROM sales_delivery_item i JOIN sales_delivery d ON d.id=i.delivery_id AND d.status=2 JOIN product p ON p.id=i.product_id
		WHERE d.delivery_date>=date('now','localtime','-30 day') GROUP BY p.id ORDER BY SUM(i.amount) DESC LIMIT 5`)
	out["low_items"], _ = queryMaps(db, `SELECT p.id, p.code, p.name, p.safe_stock, ROUND(COALESCE(SUM(sb.qty),0),4) AS qty FROM product p LEFT JOIN stock_balance sb ON sb.product_id=p.id
		WHERE p.status=1 AND p.safe_stock>0 GROUP BY p.id HAVING COALESCE(SUM(sb.qty),0) < p.safe_stock ORDER BY (COALESCE(SUM(sb.qty),0)/p.safe_stock) LIMIT 6`)
	out["recent_logs"], _ = queryMaps(db, `SELECT o.*, u.real_name AS user_name FROM operation_log o LEFT JOIN sys_user u ON u.id=o.user_id ORDER BY o.id DESC LIMIT 8`)
	return out, nil
}
