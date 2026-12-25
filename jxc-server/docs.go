package main

import (
	"net/http"
	"strings"
)

// Doc 描述一种「主表 + 明细」单据,统一提供 新增/修改/删除/提交/驳回/审核/作废。
// 库存、账款的变化只在审核(OnAudit)里发生。
type Doc struct {
	Path, Name, Table, ItemTable, FK, NoCol, Prefix, DateCol string
	PrefixFn                                                 func(h Row) string

	HCols, ICols, Req []string // 主表/明细可写列;必填规则 "列:中文名"
	Sel, Joins        string   // 主表额外 select 列(逗号开头)与 join
	ItemSel, ItemJoin string
	Search, Filters   []string // 关键字搜索列(带别名);等值过滤列(d. 上的列)

	EditStatus  []int // 允许修改/删除的状态,默认 [0]
	AuditFrom   []int // 允许审核的状态,默认 [0,1]
	AuditStatus int   // 审核后的状态
	VoidStatus  int   // 作废后的状态
	VoidFrom    []int // 可直接作废的状态,默认 [0,1]
	VoidExtra   []int // 需要 CanVoid 进一步校验才能作废的状态(如已审核)

	ItemsRequired bool
	Prepare       func(c *Ctx, m Row) error                                // 新增前预处理请求体
	Calc          func(c *Ctx, h Row, items []Row) error                   // 计算金额并校验
	OnAudit       func(c *Ctx, d *Doc, id int64, h Row, items []Row) error // 审核副作用
	OnVoid        func(c *Ctx, d *Doc, id int64, h Row, items []Row) error // 作废副作用
	CanVoid       func(c *Ctx, h Row, items []Row) error                   // VoidExtra 状态下的作废校验
	Extra         func(mux *http.ServeMux, d *Doc)                         // 额外路由
}

func (d *Doc) defaults() {
	if d.EditStatus == nil {
		d.EditStatus = []int{0}
	}
	if d.AuditFrom == nil {
		d.AuditFrom = []int{0, 1}
	}
	if d.VoidFrom == nil {
		d.VoidFrom = []int{0, 1}
	}
}

func (d *Doc) headSQL() string {
	cnt := ""
	if d.ItemTable != "" {
		cnt = ", (SELECT COUNT(*) FROM " + d.ItemTable + " x WHERE x." + d.FK + "=d.id) AS item_count"
	}
	return "SELECT d.*" + d.Sel + cnt + ", cu.real_name AS created_by_name, au.real_name AS audit_by_name FROM " + d.Table + " d " + d.Joins +
		" LEFT JOIN sys_user cu ON cu.id=d.created_by LEFT JOIN sys_user au ON au.id=d.audit_by"
}

func (d *Doc) itemSQL() string {
	return "SELECT i.*, p.code AS product_code, p.name AS product_name, p.spec AS product_spec, p.batch_managed AS product_batch_managed, un.name AS unit_name" +
		d.ItemSel + " FROM " + d.ItemTable + " i LEFT JOIN product p ON p.id=i.product_id LEFT JOIN unit un ON un.id=p.base_unit_id " + d.ItemJoin
}

func (d *Doc) load(q Q, id int64) (Row, []Row, error) {
	head, err := queryRow(q, d.headSQL()+" WHERE d.id=?", id)
	if err != nil {
		return nil, nil, err
	}
	if head == nil {
		return nil, nil, notFound("单据不存在")
	}
	var items []Row
	if d.ItemTable != "" {
		items, err = queryMaps(q, d.itemSQL()+" WHERE i."+d.FK+"=? ORDER BY i.id", id)
		if err != nil {
			return nil, nil, err
		}
	}
	return head, items, nil
}

func (d *Doc) full(q Q, id int64) (Row, error) {
	head, items, err := d.load(q, id)
	if err != nil {
		return nil, err
	}
	if d.ItemTable != "" {
		head["items"] = items
	}
	return head, nil
}

func insertRow(c *Ctx, table string, row Row) (int64, error) {
	cols, args := []string{}, []any{}
	for k, v := range row {
		if v == nil {
			continue // 交给数据库默认值/NULL
		}
		cols = append(cols, k)
		args = append(args, v)
	}
	res, err := c.tx.Exec("INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES("+strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+")", args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *Doc) prep(c *Ctx, h Row, items []Row) error {
	for i, it := range items {
		if blank(it["product_id"]) {
			return bad("第 %d 行未选择商品", i+1)
		}
	}
	if d.Calc != nil {
		return d.Calc(c, h, items)
	}
	return nil
}

func (d *Doc) Create(c *Ctx, m Row) (int64, error) {
	if d.Prepare != nil {
		if err := d.Prepare(c, m); err != nil {
			return 0, err
		}
	}
	if err := reqCheck(m, d.Req); err != nil {
		return 0, err
	}
	h := pick(m, d.HCols)
	var items []Row
	if d.ItemTable != "" {
		for _, it := range toRows(m["items"]) {
			items = append(items, pick(it, d.ICols))
		}
		if d.ItemsRequired && len(items) == 0 {
			return 0, bad("请至少添加一行明细")
		}
	}
	if d.DateCol != "" {
		if blank(h[d.DateCol]) {
			h[d.DateCol] = today()
		}
		if err := guardPeriod(c.tx, str(h[d.DateCol])); err != nil {
			return 0, err
		}
	}
	if err := d.prep(c, h, items); err != nil {
		return 0, err
	}
	prefix := d.Prefix
	if d.PrefixFn != nil {
		prefix = d.PrefixFn(h)
	}
	no, err := nextNo(c.tx, d.Table, d.NoCol, prefix)
	if err != nil {
		return 0, err
	}
	h[d.NoCol], h["status"], h["created_by"] = no, 0, c.uid
	id, err := insertRow(c, d.Table, h)
	if err != nil {
		return 0, err
	}
	for _, it := range items {
		it[d.FK] = id
		if _, err := insertRow(c, d.ItemTable, it); err != nil {
			return 0, err
		}
	}
	logOp(c.tx, c.uid, d.Name, id, "新建", no)
	return id, nil
}

func (d *Doc) Update(c *Ctx, id int64, m Row) error {
	head, cur, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	if !inInts(toInt(head["status"]), d.EditStatus) {
		return conflict("当前状态的单据不能修改(已审核单据请用作废、退货或红冲处理)")
	}
	h := Row{}
	for _, k := range d.HCols {
		if v, ok := m[k]; ok {
			h[k] = normVal(v)
		} else {
			h[k] = head[k]
		}
	}
	if err := reqCheck(h, d.Req); err != nil {
		return err
	}
	var items []Row
	replace := false
	if d.ItemTable != "" {
		if _, ok := m["items"]; ok {
			replace = true
			for _, it := range toRows(m["items"]) {
				items = append(items, pick(it, d.ICols))
			}
			if d.ItemsRequired && len(items) == 0 {
				return bad("请至少添加一行明细")
			}
		} else {
			for _, it := range cur {
				items = append(items, pick(it, d.ICols))
			}
		}
	}
	if d.DateCol != "" {
		if blank(h[d.DateCol]) {
			h[d.DateCol] = today()
		}
		if err := guardPeriod(c.tx, str(h[d.DateCol])); err != nil {
			return err
		}
	}
	if err := d.prep(c, h, items); err != nil {
		return err
	}
	sets, args := []string{}, []any{}
	for k, v := range h {
		sets = append(sets, k+"=?")
		args = append(args, v)
	}
	sets = append(sets, "updated_at=datetime('now','localtime')")
	args = append(args, id)
	if _, err := c.tx.Exec("UPDATE "+d.Table+" SET "+strings.Join(sets, ",")+" WHERE id=?", args...); err != nil {
		return err
	}
	if replace {
		if _, err := c.tx.Exec("DELETE FROM "+d.ItemTable+" WHERE "+d.FK+"=?", id); err != nil {
			return err
		}
		for _, it := range items {
			it[d.FK] = id
			if _, err := insertRow(c, d.ItemTable, it); err != nil {
				return err
			}
		}
	}
	logOp(c.tx, c.uid, d.Name, id, "修改", str(head[d.NoCol]))
	return nil
}

func (d *Doc) Delete(c *Ctx, id int64) error {
	head, _, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	if !inInts(toInt(head["status"]), d.EditStatus) {
		return conflict("只有草稿状态的单据可以删除,已提交的单据请先驳回或作废")
	}
	if d.ItemTable != "" {
		if _, err := c.tx.Exec("DELETE FROM "+d.ItemTable+" WHERE "+d.FK+"=?", id); err != nil {
			return err
		}
	}
	if _, err := c.tx.Exec("DELETE FROM "+d.Table+" WHERE id=?", id); err != nil {
		return err
	}
	logOp(c.tx, c.uid, d.Name, id, "删除", str(head[d.NoCol]))
	return nil
}

func (d *Doc) setStatus(c *Ctx, id int64, st int, action, no string) error {
	if _, err := c.tx.Exec("UPDATE "+d.Table+" SET status=?, updated_at=datetime('now','localtime') WHERE id=?", st, id); err != nil {
		return err
	}
	logOp(c.tx, c.uid, d.Name, id, action, no)
	return nil
}

func (d *Doc) Submit(c *Ctx, id int64) error {
	head, items, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	if !inInts(toInt(head["status"]), d.EditStatus) {
		return conflict("只有草稿状态的单据可以提交")
	}
	if d.ItemsRequired && len(items) == 0 {
		return bad("请至少添加一行明细后再提交")
	}
	return d.setStatus(c, id, 1, "提交", str(head[d.NoCol]))
}

func (d *Doc) Reject(c *Ctx, id int64) error {
	head, _, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	if toInt(head["status"]) != 1 {
		return conflict("只有待审核的单据可以驳回")
	}
	return d.setStatus(c, id, d.EditStatus[0], "驳回", str(head[d.NoCol]))
}

func (d *Doc) Audit(c *Ctx, id int64) error {
	head, items, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	if !inInts(toInt(head["status"]), d.AuditFrom) {
		return conflict("当前状态的单据不能审核(可能已审核或已作废)")
	}
	if d.ItemsRequired && len(items) == 0 {
		return bad("单据没有明细,不能审核")
	}
	if d.DateCol != "" {
		if err := guardPeriod(c.tx, str(head[d.DateCol])); err != nil {
			return err
		}
	}
	if d.OnAudit != nil {
		if err := d.OnAudit(c, d, id, head, items); err != nil {
			return err
		}
	}
	if _, err := c.tx.Exec("UPDATE "+d.Table+" SET status=?, audit_by=?, audit_time=?, updated_at=datetime('now','localtime') WHERE id=?",
		d.AuditStatus, c.uid, c.now, id); err != nil {
		return err
	}
	logOp(c.tx, c.uid, d.Name, id, "审核", str(head[d.NoCol]))
	return nil
}

func (d *Doc) Void(c *Ctx, id int64) error {
	head, items, err := d.load(c.tx, id)
	if err != nil {
		return err
	}
	st := toInt(head["status"])
	switch {
	case inInts(st, d.VoidFrom):
	case inInts(st, d.VoidExtra) && d.CanVoid != nil:
		if err := d.CanVoid(c, head, items); err != nil {
			return err
		}
	default:
		return conflict("当前状态的单据不能作废(已审核的单据请通过退货、红冲等方式处理)")
	}
	if d.DateCol != "" {
		if err := guardPeriod(c.tx, str(head[d.DateCol])); err != nil {
			return err
		}
	}
	if d.OnVoid != nil {
		if err := d.OnVoid(c, d, id, head, items); err != nil {
			return err
		}
	}
	return d.setStatus(c, id, d.VoidStatus, "作废", str(head[d.NoCol]))
}

// ---------------------------------------------------------------- HTTP

func (d *Doc) list(w http.ResponseWriter, r *http.Request) (any, error) {
	qv := r.URL.Query()
	wh := &Where{}
	wh.Like(qv.Get("q"), append([]string{"d." + d.NoCol}, d.Search...)...)
	if v := qv.Get("status"); v != "" {
		wh.And("d.status=?", v)
	}
	dc := "d." + d.DateCol
	if d.DateCol == "" {
		dc = "date(d.created_at)"
	}
	if v := qv.Get("date_from"); v != "" {
		wh.And(dc+">=?", v)
	}
	if v := qv.Get("date_to"); v != "" {
		wh.And(dc+"<=?", v)
	}
	for _, f := range d.Filters {
		if v := qv.Get(f); v != "" {
			wh.And("d."+f+"=?", v)
		}
	}
	if v := qv.Get("product_id"); v != "" && d.ItemTable != "" {
		wh.And("EXISTS (SELECT 1 FROM "+d.ItemTable+" y WHERE y."+d.FK+"=d.id AND y.product_id=?)", v)
	}
	return paged(db, d.headSQL(), wh, "d.id DESC", r)
}

// act 把「带事务的动作」包装成 HTTP 处理函数,完成后返回最新的单据详情。
func (d *Doc) act(fn func(c *Ctx, id int64) error) H {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		if err := withTx(uidOf(r), func(c *Ctx) error { return fn(c, id) }); err != nil {
			return nil, err
		}
		return d.full(db, id)
	}
}

func (d *Doc) register(mux *http.ServeMux) {
	d.defaults()
	p := "/api/" + d.Path
	mux.HandleFunc("GET "+p, handle(d.list))
	mux.HandleFunc("GET "+p+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return d.full(db, id)
	}))
	mux.HandleFunc("POST "+p, handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		var id int64
		if err := withTx(uidOf(r), func(c *Ctx) (e error) { id, e = d.Create(c, m); return }); err != nil {
			return nil, err
		}
		return d.full(db, id)
	}))
	mux.HandleFunc("PUT "+p+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		if err := withTx(uidOf(r), func(c *Ctx) error { return d.Update(c, id, m) }); err != nil {
			return nil, err
		}
		return d.full(db, id)
	}))
	mux.HandleFunc("DELETE "+p+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return "ok", withTx(uidOf(r), func(c *Ctx) error { return d.Delete(c, id) })
	}))
	mux.HandleFunc("POST "+p+"/{id}/submit", handle(d.act(d.Submit)))
	mux.HandleFunc("POST "+p+"/{id}/reject", handle(d.act(d.Reject)))
	mux.HandleFunc("POST "+p+"/{id}/audit", handle(d.act(d.Audit)))
	mux.HandleFunc("POST "+p+"/{id}/void", handle(d.act(d.Void)))
	if d.Extra != nil {
		d.Extra(mux, d)
	}
}

// ---------------------------------------------------------------- 明细计算

// calcLines 计算每行金额并汇总。金额 = 数量 × 单价 × 折扣率;税额按含税价反算。
func calcLines(items []Row, discount bool) (total, tax float64, err error) {
	for n, it := range items {
		qty, price := r4(num(it["qty"])), r4(num(it["price"]))
		if qty <= 0 {
			return 0, 0, bad("第 %d 行数量必须大于 0", n+1)
		}
		if price < 0 {
			return 0, 0, bad("第 %d 行单价不能为负数", n+1)
		}
		disc := 1.0
		if discount {
			disc = num(it["discount_rate"])
			if disc <= 0 {
				disc = 1
			}
			if disc > 1 {
				return 0, 0, bad("第 %d 行折扣率不能大于 1(1 表示不打折,0.9 表示九折)", n+1)
			}
			it["discount_rate"] = disc
		}
		rate := 0.0
		if _, ok := it["tax_rate"]; ok {
			rate = num(it["tax_rate"])
			if rate < 0 {
				rate = 0
			}
			it["tax_rate"] = rate
		}
		amt := r2(qty * price * disc)
		it["qty"], it["price"], it["amount"] = qty, price, amt
		total += amt
		tax += r2(amt * rate / (100 + rate))
	}
	return r2(total), r2(tax), nil
}

func defaultWarehouse(q Q) int64 {
	return scalarI(q, "SELECT id FROM warehouse WHERE status=1 ORDER BY id LIMIT 1")
}
