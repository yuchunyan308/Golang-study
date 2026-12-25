package main

import (
	"fmt"
	"net/http"
	"regexp"
	"time"
)

var periodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func periodArg(r *http.Request) (string, error) {
	p := r.PathValue("period")
	if !periodRe.MatchString(p) {
		return "", bad("期间格式应为 YYYY-MM")
	}
	return p, nil
}

// checkPeriod 结账前检查:未审核单据 + 账账核对(库存余额↔流水、账款↔核销、锁定量、在途量)。
func checkPeriod(q Q, period string) (Row, error) {
	defs := []struct{ table, label, dateExpr string }{
		{"purchase_order", "采购订单", "order_date"}, {"purchase_receipt", "采购入库单", "receipt_date"},
		{"purchase_return", "采购退货单", "return_date"}, {"sales_order", "销售订单", "order_date"},
		{"sales_delivery", "销售出库单", "delivery_date"}, {"sales_return", "销售退货单", "return_date"},
		{"stock_transfer", "调拨单", "transfer_date"}, {"stock_check", "盘点单", "check_date"},
		{"payment", "收付款单", "pay_date"}, {"stock_adjust", "报损报溢单", "created_at"},
	}
	pending := []Row{}
	for _, d := range defs {
		n := scalarI(q, "SELECT COUNT(*) FROM "+d.table+" WHERE status IN (0,1) AND substr("+d.dateExpr+",1,7)=?", period)
		if n > 0 {
			pending = append(pending, Row{"table": d.table, "label": d.label, "count": n})
		}
	}

	issues := []string{}
	rows, err := queryMaps(q, `SELECT p.name AS product, w.name AS warehouse, sb.batch_no, sb.qty, COALESCE(l.s,0) AS ledger_qty
		FROM stock_balance sb JOIN product p ON p.id=sb.product_id JOIN warehouse w ON w.id=sb.warehouse_id
		LEFT JOIN (SELECT warehouse_id, product_id, batch_no, SUM(direction*qty) AS s FROM stock_ledger GROUP BY 1,2,3) l
		  ON l.warehouse_id=sb.warehouse_id AND l.product_id=sb.product_id AND l.batch_no=sb.batch_no
		WHERE ABS(sb.qty-COALESCE(l.s,0))>0.0001 LIMIT 20`)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		issues = append(issues, fmt.Sprintf("库存与流水不一致:商品【%s】仓库【%s】%s 余额 %v ≠ 流水合计 %v", str(r["product"]), str(r["warehouse"]), batchLabel(str(r["batch_no"])), r4(num(r["qty"])), r4(num(r["ledger_qty"]))))
	}
	rows, err = queryMaps(q, `SELECT p.name AS product, w.name AS warehouse, l.batch_no, l.s FROM
		(SELECT warehouse_id, product_id, batch_no, SUM(direction*qty) AS s FROM stock_ledger GROUP BY 1,2,3) l
		JOIN product p ON p.id=l.product_id JOIN warehouse w ON w.id=l.warehouse_id
		LEFT JOIN stock_balance sb ON sb.warehouse_id=l.warehouse_id AND sb.product_id=l.product_id AND sb.batch_no=l.batch_no
		WHERE sb.id IS NULL AND ABS(l.s)>0.0001 LIMIT 20`)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		issues = append(issues, fmt.Sprintf("流水有结存但缺少余额记录:商品【%s】仓库【%s】 %v", str(r["product"]), str(r["warehouse"]), r4(num(r["s"]))))
	}
	for _, a := range []acct{acctAP, acctAR} {
		rs, err := queryMaps(q, `SELECT t.source_no, t.`+a.paidCol+` AS paid, COALESCE(s.s,0) AS settled FROM `+a.table+` t
			LEFT JOIN (SELECT `+a.settleCol+` AS rid, SUM(amount) AS s FROM settlement WHERE `+a.settleCol+` IS NOT NULL GROUP BY 1) s ON s.rid=t.id
			WHERE ABS(t.`+a.paidCol+`-COALESCE(s.s,0))>0.005 LIMIT 20`)
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			issues = append(issues, fmt.Sprintf("%s账款与核销记录不一致:%s 已结 %v ≠ 核销合计 %v", a.label, str(r["source_no"]), r2(num(r["paid"])), r2(num(r["settled"]))))
		}
	}
	lockBal := scalarF(q, "SELECT COALESCE(SUM(locked_qty),0) FROM stock_balance")
	lockOrd := scalarF(q, "SELECT COALESCE(SUM(i.locked_qty),0) FROM sales_order_item i JOIN sales_order o ON o.id=i.order_id WHERE o.status IN (2,3)")
	if r4(lockBal) != r4(lockOrd) {
		issues = append(issues, fmt.Sprintf("库存锁定量(%v)与未发货订单预留量(%v)不一致", r4(lockBal), r4(lockOrd)))
	}
	tr := scalarF(q, "SELECT COALESCE(SUM(in_transit_qty),0) FROM stock_balance")
	tr2 := scalarF(q, "SELECT COALESCE(SUM(i.qty),0) FROM stock_transfer_item i JOIN stock_transfer t ON t.id=i.transfer_id WHERE t.status=2")
	if r4(tr) != r4(tr2) {
		issues = append(issues, fmt.Sprintf("在途库存(%v)与在途调拨单数量(%v)不一致", r4(tr), r4(tr2)))
	}

	closed := scalarI(q, "SELECT COUNT(*) FROM period_close WHERE period=? AND status=1", period) > 0
	return Row{"period": period, "closed": closed, "ok": len(pending) == 0 && len(issues) == 0, "pending": pending, "issues": issues}, nil
}

func registerPeriods(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/periods", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		cur := time.Now().Format("2006-01")
		first := scalarS(db, "SELECT MIN(substr(biz_time,1,7)) FROM stock_ledger")
		if c := scalarS(db, "SELECT MIN(period) FROM period_close"); c != "" && (first == "" || c < first) {
			first = c
		}
		if first == "" || first > cur {
			first = cur
		}
		t, _ := time.Parse("2006-01", first)
		end, _ := time.Parse("2006-01", cur)
		closed, err := queryMaps(db, `SELECT pc.period, pc.status, pc.closed_at, u.real_name AS closed_by_name FROM period_close pc LEFT JOIN sys_user u ON u.id=pc.closed_by`)
		if err != nil {
			return nil, err
		}
		byP := map[string]Row{}
		for _, c := range closed {
			byP[str(c["period"])] = c
		}
		out := []Row{}
		for !t.After(end) {
			p := t.Format("2006-01")
			row := Row{"period": p, "status": 0, "closed_at": nil, "closed_by_name": nil}
			if c, ok := byP[p]; ok {
				row = c
			}
			out = append([]Row{row}, out...)
			t = t.AddDate(0, 1, 0)
		}
		return out, nil
	}))

	mux.HandleFunc("GET /api/periods/{period}/check", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		p, err := periodArg(r)
		if err != nil {
			return nil, err
		}
		return checkPeriod(db, p)
	}))

	mux.HandleFunc("POST /api/periods/{period}/close", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		p, err := periodArg(r)
		if err != nil {
			return nil, err
		}
		if p > time.Now().Format("2006-01") {
			return nil, bad("不能结账未来的期间")
		}
		err = withTx(uidOf(r), func(c *Ctx) error {
			res, err := checkPeriod(c.tx, p)
			if err != nil {
				return err
			}
			if res["closed"] == true {
				return conflict("期间 %s 已经结账", p)
			}
			if res["ok"] != true {
				return conflict("期间 %s 未通过结账检查:%d 类单据未审核,%d 项账账不一致(见 /periods/%s/check)", p, len(res["pending"].([]Row)), len(res["issues"].([]string)), p)
			}
			if _, err := c.tx.Exec(`INSERT INTO period_close(period, status, closed_by, closed_at) VALUES(?,1,?,?)
				ON CONFLICT(period) DO UPDATE SET status=1, closed_by=excluded.closed_by, closed_at=excluded.closed_at, updated_at=datetime('now','localtime')`, p, c.uid, c.now); err != nil {
				return err
			}
			logOp(c.tx, c.uid, "period_close", 0, "结账", p)
			return nil
		})
		if err != nil {
			return nil, err
		}
		return checkPeriod(db, p)
	}))

	mux.HandleFunc("POST /api/periods/{period}/reopen", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		p, err := periodArg(r)
		if err != nil {
			return nil, err
		}
		err = withTx(uidOf(r), func(c *Ctx) error {
			if scalarI(c.tx, "SELECT COUNT(*) FROM period_close WHERE period=? AND status=1", p) == 0 {
				return conflict("期间 %s 未结账", p)
			}
			if scalarI(c.tx, "SELECT COUNT(*) FROM period_close WHERE status=1 AND period>?", p) > 0 {
				return conflict("请先反结账之后的期间")
			}
			if _, err := c.tx.Exec("UPDATE period_close SET status=0, updated_at=datetime('now','localtime') WHERE period=?", p); err != nil {
				return err
			}
			logOp(c.tx, c.uid, "period_close", 0, "反结账", p)
			return nil
		})
		if err != nil {
			return nil, err
		}
		return checkPeriod(db, p)
	}))
}
