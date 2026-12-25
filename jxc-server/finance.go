package main

import (
	"math"
	"net/http"
	"sort"
)

// acct 描述应付/应收两类往来账的差异,核销逻辑共用一套代码。
type acct struct {
	table, paidCol, partnerCol, partnerTable, settleCol, label string
}

var (
	acctAP = acct{"payable", "paid_amount", "supplier_id", "supplier", "payable_id", "应付"}
	acctAR = acct{"receivable", "received_amount", "customer_id", "customer", "receivable_id", "应收"}
)

func newPayable(c *Ctx, supplier int64, srcType string, srcID int64, srcNo string, amount float64, due string) error {
	if r2(amount) == 0 {
		return nil
	}
	_, err := c.tx.Exec(`INSERT INTO payable(supplier_id, source_type, source_id, source_no, amount, due_date) VALUES(?,?,?,?,?,?)`,
		supplier, srcType, srcID, srcNo, r2(amount), nilIfEmpty(due))
	return err
}

func newReceivable(c *Ctx, customer int64, srcType string, srcID int64, srcNo string, amount float64, due string) error {
	if r2(amount) == 0 {
		return nil
	}
	_, err := c.tx.Exec(`INSERT INTO receivable(customer_id, source_type, source_id, source_no, amount, due_date) VALUES(?,?,?,?,?,?)`,
		customer, srcType, srcID, srcNo, r2(amount), nilIfEmpty(due))
	return err
}

func acctStatus(amount, paid float64) int {
	if math.Abs(r2(amount-paid)) < 0.005 {
		return 2
	}
	if math.Abs(paid) > 0.004 {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------- 收付款单

var payment *Doc

func init() {
	payment = &Doc{
		Path: "payments", Name: "payment", Table: "payment", NoCol: "payment_no", DateCol: "pay_date",
		PrefixFn: func(h Row) string {
			if toInt(h["direction"]) == 1 {
				return "SK"
			}
			return "FK"
		},
		HCols: []string{"direction", "customer_id", "supplier_id", "amount", "method", "pay_date", "remark"},
		Req:   []string{"direction:方向(1收款 2付款)", "amount:金额", "method:结算方式"},
		Sel: `, c.name AS customer_name, s.name AS supplier_name,
			(SELECT COALESCE(SUM(amount),0) FROM settlement WHERE payment_id=d.id) AS settled_amount`,
		Joins:  "LEFT JOIN customer c ON c.id=d.customer_id LEFT JOIN supplier s ON s.id=d.supplier_id",
		Search: []string{"c.name", "s.name"}, Filters: []string{"direction", "customer_id", "supplier_id"},
		AuditStatus: 2, VoidStatus: 3, VoidExtra: []int{2},
		Calc: func(c *Ctx, h Row, items []Row) error {
			switch toInt(h["direction"]) {
			case 1:
				if toInt(h["customer_id"]) == 0 {
					return bad("收款单必须选择客户")
				}
				h["supplier_id"] = nil
			case 2:
				if toInt(h["supplier_id"]) == 0 {
					return bad("付款单必须选择供应商")
				}
				h["customer_id"] = nil
			default:
				return bad("方向只能是 1(收款)或 2(付款)")
			}
			h["amount"] = r2(num(h["amount"]))
			if num(h["amount"]) <= 0 {
				return bad("金额必须大于 0")
			}
			return nil
		},
		CanVoid: func(c *Ctx, h Row, items []Row) error {
			if scalarI(c.tx, "SELECT COUNT(*) FROM settlement WHERE payment_id=?", toInt(h["id"])) > 0 {
				return conflict("该收付款单已有核销记录,请先撤销核销再作废")
			}
			return nil
		},
		Extra: func(mux *http.ServeMux, d *Doc) {
			mux.HandleFunc("GET /api/payments/{id}/settlements", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
				id, err := pathID(r)
				if err != nil {
					return nil, err
				}
				return queryMaps(db, `SELECT s.*, COALESCE(pa.source_no, rc.source_no) AS source_no, COALESCE(pa.amount, rc.amount) AS doc_amount
					FROM settlement s LEFT JOIN payable pa ON pa.id=s.payable_id LEFT JOIN receivable rc ON rc.id=s.receivable_id
					WHERE s.payment_id=? ORDER BY s.id`, id)
			}))
		},
	}
}

func registerFinance(mux *http.ServeMux) {
	payment.register(mux)
	// 核销:body {"auto":true} 按到期日先后自动核销;或 {"items":[{"id":应收/应付ID,"amount":金额}]}
	mux.HandleFunc("POST /api/payments/{id}/settle", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		if err := withTx(uidOf(r), func(c *Ctx) error { return settlePayment(c, id, m) }); err != nil {
			return nil, err
		}
		return payment.full(db, id)
	}))
	mux.HandleFunc("DELETE /api/settlements/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return "ok", withTx(uidOf(r), func(c *Ctx) error { return unsettle(c, id) })
	}))
	registerAcct(mux, "payables", acctAP)
	registerAcct(mux, "receivables", acctAR)

	inv := &Res{
		Path: "invoices", Table: "invoice", Alias: "t",
		Cols:   []string{"invoice_no", "direction", "customer_id", "supplier_id", "source_no", "amount", "tax_amount", "invoice_date", "status"},
		Req:    []string{"invoice_no:发票号", "direction:方向(1销项 2进项)", "amount:价税合计", "invoice_date:开票日期"},
		Search: []string{"t.invoice_no", "t.source_no", "c.name", "s.name"}, Filters: []string{"direction", "status", "customer_id", "supplier_id"},
		Sel:   ", c.name AS customer_name, s.name AS supplier_name",
		Joins: "LEFT JOIN customer c ON c.id=t.customer_id LEFT JOIN supplier s ON s.id=t.supplier_id",
		Before: func(c *Ctx, m Row, id int64) error {
			if id == 0 || m["direction"] != nil {
				switch toInt(m["direction"]) {
				case 1:
					if toInt(m["customer_id"]) == 0 {
						return bad("销项发票必须选择客户")
					}
					m["supplier_id"] = nil
				case 2:
					if toInt(m["supplier_id"]) == 0 {
						return bad("进项发票必须选择供应商")
					}
					m["customer_id"] = nil
				default:
					return bad("方向只能是 1(销项)或 2(进项)")
				}
			}
			if d := str(m["invoice_date"]); d != "" {
				return guardPeriod(c.tx, d)
			}
			return nil
		},
	}
	inv.register(mux)
	mux.HandleFunc("POST /api/invoices/{id}/void", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		err = withTx(uidOf(r), func(c *Ctx) error {
			res, err := c.tx.Exec("UPDATE invoice SET status=2, updated_at=datetime('now','localtime') WHERE id=? AND status=1", id)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return conflict("发票不存在或已作废")
			}
			logOp(c.tx, c.uid, "invoice", id, "作废", "")
			return nil
		})
		if err != nil {
			return nil, err
		}
		return inv.get(db, id)
	}))
}

// settlePayment 把已审核的收付款单核销到应收/应付。
// 核销金额带符号:负数账款(退货冲减)用负数核销,会增加收付款单可用额度,从而实现「冲减」。
func settlePayment(c *Ctx, paymentID int64, m Row) error {
	p, err := queryRow(c.tx, "SELECT * FROM payment WHERE id=?", paymentID)
	if err != nil {
		return err
	}
	if p == nil {
		return notFound("收付款单不存在")
	}
	if toInt(p["status"]) != 2 {
		return conflict("收付款单未审核,不能核销")
	}
	if err := guardPeriod(c.tx, today()); err != nil {
		return err
	}
	a, partner := acctAR, toInt(p["customer_id"])
	if toInt(p["direction"]) == 2 {
		a, partner = acctAP, toInt(p["supplier_id"])
	}
	used := scalarF(c.tx, "SELECT COALESCE(SUM(amount),0) FROM settlement WHERE payment_id=?", paymentID)
	capacity := r2(num(p["amount"]) - used)

	type line struct {
		id  int64
		amt float64
	}
	var list []line
	if v, ok := m["auto"]; ok && (v == true || str(v) == "1") {
		rows, err := queryMaps(c.tx, "SELECT id, amount-"+a.paidCol+" AS remaining FROM "+a.table+" WHERE "+a.partnerCol+"=? AND status<2 AND ABS(amount-"+a.paidCol+")>0.004 ORDER BY (amount<0) DESC, (due_date IS NULL), due_date, id", partner)
		if err != nil {
			return err
		}
		cp := capacity
		for _, r := range rows {
			rem := r2(num(r["remaining"]))
			if rem < 0 {
				list = append(list, line{toInt(r["id"]), rem})
				cp = r2(cp - rem)
			} else if cp > 0.004 {
				amt := math.Min(rem, cp)
				list = append(list, line{toInt(r["id"]), r2(amt)})
				cp = r2(cp - amt)
			}
		}
		if len(list) == 0 {
			return bad("没有可核销的%s账款,或本单剩余金额已用完", a.label)
		}
	} else {
		for _, it := range toRows(m["items"]) {
			list = append(list, line{toInt(it["id"]), r2(num(it["amount"]))})
		}
		if len(list) == 0 {
			return bad("请选择要核销的%s账款", a.label)
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].amt < 0 && list[j].amt >= 0 })
	}

	for _, it := range list {
		row, err := queryRow(c.tx, "SELECT id, "+a.partnerCol+" AS partner, amount, "+a.paidCol+" AS paid FROM "+a.table+" WHERE id=?", it.id)
		if err != nil {
			return err
		}
		if row == nil || toInt(row["partner"]) != partner {
			return bad("所选%s账款不存在,或不属于该收付款单的往来单位", a.label)
		}
		rem := r2(num(row["amount"]) - num(row["paid"]))
		if it.amt == 0 {
			return bad("核销金额不能为 0")
		}
		if (it.amt > 0) != (rem > 0) || math.Abs(it.amt) > math.Abs(rem)+0.004 {
			return bad("核销金额 %.2f 超出该笔账款未结金额 %.2f", it.amt, rem)
		}
		capacity = r2(capacity - it.amt)
		if capacity < -0.004 {
			return conflict("核销金额超过收付款单剩余可核销金额")
		}
		if _, err := c.tx.Exec("INSERT INTO settlement(payment_id, "+a.settleCol+", amount, settle_date) VALUES(?,?,?,?)", paymentID, it.id, it.amt, today()); err != nil {
			return err
		}
		np := r2(num(row["paid"]) + it.amt)
		if _, err := c.tx.Exec("UPDATE "+a.table+" SET "+a.paidCol+"=?, status=?, updated_at=datetime('now','localtime') WHERE id=?", np, acctStatus(num(row["amount"]), np), it.id); err != nil {
			return err
		}
	}
	logOp(c.tx, c.uid, "payment", paymentID, "核销", str(p["payment_no"]))
	return nil
}

func unsettle(c *Ctx, id int64) error {
	s, err := queryRow(c.tx, "SELECT * FROM settlement WHERE id=?", id)
	if err != nil {
		return err
	}
	if s == nil {
		return notFound("核销记录不存在")
	}
	if err := guardPeriod(c.tx, today()); err != nil {
		return err
	}
	a, target := acctAR, toInt(s["receivable_id"])
	if toInt(s["payable_id"]) > 0 {
		a, target = acctAP, toInt(s["payable_id"])
	}
	row, err := queryRow(c.tx, "SELECT amount, "+a.paidCol+" AS paid FROM "+a.table+" WHERE id=?", target)
	if err != nil || row == nil {
		return bad("对应的账款不存在")
	}
	np := r2(num(row["paid"]) - num(s["amount"]))
	if _, err := c.tx.Exec("UPDATE "+a.table+" SET "+a.paidCol+"=?, status=?, updated_at=datetime('now','localtime') WHERE id=?", np, acctStatus(num(row["amount"]), np), target); err != nil {
		return err
	}
	if _, err := c.tx.Exec("DELETE FROM settlement WHERE id=?", id); err != nil {
		return err
	}
	logOp(c.tx, c.uid, "payment", toInt(s["payment_id"]), "撤销核销", "")
	return nil
}

// registerAcct 注册应付/应收的列表与详情(只读,账款由业务单据审核产生)。
func registerAcct(mux *http.ServeMux, path string, a acct) {
	overdueExpr := "(CASE WHEN t.status<2 AND t.due_date IS NOT NULL AND t.due_date<date('now','localtime') AND t.amount>t." + a.paidCol + " THEN 1 ELSE 0 END)"
	base := "SELECT t.*, pt.name AS partner_name, pt.code AS partner_code, t." + a.paidCol + " AS settled_amount, ROUND(t.amount-t." + a.paidCol + ",2) AS remaining, " +
		overdueExpr + " AS overdue FROM " + a.table + " t LEFT JOIN " + a.partnerTable + " pt ON pt.id=t." + a.partnerCol
	mux.HandleFunc("GET /api/"+path, handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		qv := r.URL.Query()
		wh := &Where{}
		wh.Like(qv.Get("q"), "t.source_no", "pt.name", "pt.code")
		if v := qv.Get(a.partnerCol); v != "" {
			wh.And("t."+a.partnerCol+"=?", v)
		}
		if v := qv.Get("status"); v != "" {
			wh.And("t.status=?", v)
		}
		if v := qv.Get("source_type"); v != "" {
			wh.And("t.source_type=?", v)
		}
		if qv.Get("open") == "1" {
			wh.And("t.status<2")
		}
		if qv.Get("overdue") == "1" {
			wh.And(overdueExpr + "=1")
		}
		if v := qv.Get("due_from"); v != "" {
			wh.And("t.due_date>=?", v)
		}
		if v := qv.Get("due_to"); v != "" {
			wh.And("t.due_date<=?", v)
		}
		return paged(db, base, wh, "(t.due_date IS NULL), t.due_date, t.id", r)
	}))
	mux.HandleFunc("GET /api/"+path+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		row, err := queryRow(db, base+" WHERE t.id=?", id)
		if err != nil {
			return nil, err
		}
		if row == nil {
			return nil, notFound("记录不存在")
		}
		row["settlements"], err = queryMaps(db, `SELECT s.*, p.payment_no, p.pay_date, p.method FROM settlement s JOIN payment p ON p.id=s.payment_id
			WHERE s.`+a.settleCol+`=? ORDER BY s.id`, id)
		return row, err
	}))
}
