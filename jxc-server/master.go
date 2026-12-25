package main

import (
	"net/http"
	"strings"
)

// Res 描述一个基础资料(主数据)资源,统一提供 列表/详情/新增/修改/删除。
type Res struct {
	Path    string
	Table   string
	Alias   string
	Cols    []string // 允许写入的列
	Req     []string // 新增时必填,格式 "列:中文名"
	Search  []string // 关键字搜索列(带别名)
	Filters []string // 允许按等值过滤的列
	Sel     string   // 额外的 select 列,以逗号开头
	Joins   string
	Order   string
	Hide    []string
	Before  func(c *Ctx, m Row, id int64) error // id=0 表示新增
}

func (rs *Res) baseSQL() string {
	return "SELECT " + rs.Alias + ".*" + rs.Sel + " FROM " + rs.Table + " " + rs.Alias + " " + rs.Joins
}

func (rs *Res) strip(rows ...Row) {
	for _, r := range rows {
		for _, h := range rs.Hide {
			delete(r, h)
		}
	}
}

func (rs *Res) get(q Q, id int64) (Row, error) {
	row, err := queryRow(q, rs.baseSQL()+" WHERE "+rs.Alias+".id=?", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("记录不存在")
	}
	rs.strip(row)
	return row, nil
}

func (rs *Res) list(w http.ResponseWriter, r *http.Request) (any, error) {
	qv := r.URL.Query()
	wh := &Where{}
	wh.Like(qv.Get("q"), rs.Search...)
	for _, f := range rs.Filters {
		if v := qv.Get(f); v != "" {
			wh.And(rs.Alias+"."+f+"=?", v)
		}
	}
	order := rs.Order
	if order == "" {
		order = rs.Alias + ".id DESC"
	}
	res, err := paged(db, rs.baseSQL(), wh, order, r)
	if err != nil {
		return nil, err
	}
	rs.strip(res["items"].([]Row)...)
	return res, nil
}

func (rs *Res) register(mux *http.ServeMux) {
	p := "/api/" + rs.Path
	mux.HandleFunc("GET "+p, handle(rs.list))
	mux.HandleFunc("GET "+p+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return rs.get(db, id)
	}))
	mux.HandleFunc("POST "+p, handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		var id int64
		err = withTx(uidOf(r), func(c *Ctx) error {
			if err := reqCheck(m, rs.Req); err != nil {
				return err
			}
			if rs.Before != nil {
				if err := rs.Before(c, m, 0); err != nil {
					return err
				}
			}
			vals := pick(m, rs.Cols)
			cols, args := []string{}, []any{}
			for k, v := range vals {
				cols = append(cols, k)
				args = append(args, v)
			}
			if len(cols) == 0 {
				return bad("没有可保存的字段")
			}
			res, err := c.tx.Exec("INSERT INTO "+rs.Table+"("+strings.Join(cols, ",")+") VALUES("+strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+")", args...)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
			logOp(c.tx, c.uid, rs.Table, id, "新增", "")
			return nil
		})
		if err != nil {
			return nil, err
		}
		return rs.get(db, id)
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
		err = withTx(uidOf(r), func(c *Ctx) error {
			if scalarI(c.tx, "SELECT COUNT(*) FROM "+rs.Table+" WHERE id=?", id) == 0 {
				return notFound("记录不存在")
			}
			// 修改时,必填字段只要出现就不能为空
			for _, rule := range rs.Req {
				k, label, _ := strings.Cut(rule, ":")
				if v, ok := m[k]; ok && blank(v) {
					return bad("%s不能为空", label)
				}
			}
			if rs.Before != nil {
				if err := rs.Before(c, m, id); err != nil {
					return err
				}
			}
			vals := pick(m, rs.Cols)
			if len(vals) == 0 {
				return bad("没有可更新的字段")
			}
			sets, args := []string{}, []any{}
			for k, v := range vals {
				sets = append(sets, k+"=?")
				args = append(args, v)
			}
			sets = append(sets, "updated_at=datetime('now','localtime')")
			args = append(args, id)
			if _, err := c.tx.Exec("UPDATE "+rs.Table+" SET "+strings.Join(sets, ",")+" WHERE id=?", args...); err != nil {
				return err
			}
			logOp(c.tx, c.uid, rs.Table, id, "修改", "")
			return nil
		})
		if err != nil {
			return nil, err
		}
		return rs.get(db, id)
	}))
	mux.HandleFunc("DELETE "+p+"/{id}", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		err = withTx(uidOf(r), func(c *Ctx) error {
			if rs.Table == "sys_user" && (id == 1 || id == c.uid) {
				return bad("不能删除管理员或当前登录用户")
			}
			res, err := c.tx.Exec("DELETE FROM "+rs.Table+" WHERE id=?", id)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return notFound("记录不存在")
			}
			logOp(c.tx, c.uid, rs.Table, id, "删除", "")
			return nil
		})
		return "ok", err
	}))
}

func statusFilter() []string { return []string{"status"} }

func registerMaster(mux *http.ServeMux) {
	users := &Res{
		Path: "users", Table: "sys_user", Alias: "t",
		Cols:   []string{"username", "real_name", "dept", "phone", "status", "password_hash"},
		Req:    []string{"username:登录名", "real_name:姓名"},
		Search: []string{"t.username", "t.real_name", "t.dept"}, Filters: statusFilter(),
		Hide: []string{"password_hash"},
		Before: func(c *Ctx, m Row, id int64) error {
			delete(m, "password_hash")
			if pw := str(m["password"]); pw != "" {
				if len(pw) < 6 {
					return bad("密码至少 6 位")
				}
				m["password_hash"] = hashPw(pw)
			} else if id == 0 {
				m["password_hash"] = hashPw("123456")
			}
			if id > 0 && toInt(m["status"]) == 0 && m["status"] != nil && (id == 1 || id == c.uid) {
				return bad("不能停用管理员或当前登录用户")
			}
			if id > 0 && m["status"] != nil && toInt(m["status"]) == 0 {
				dropSessions(id)
			}
			return nil
		},
	}
	users.register(mux)
	mux.HandleFunc("POST /api/users/{id}/reset-password", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		m, _ := readBody(r)
		pw := str(m["password"])
		if pw == "" {
			pw = "123456"
		}
		if len(pw) < 6 {
			return nil, bad("密码至少 6 位")
		}
		res, err := db.Exec(`UPDATE sys_user SET password_hash=?, updated_at=datetime('now','localtime') WHERE id=?`, hashPw(pw), id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, notFound("用户不存在")
		}
		dropSessions(id)
		return Row{"password": pw}, nil
	}))

	(&Res{
		Path: "warehouses", Table: "warehouse", Alias: "t",
		Cols:   []string{"code", "name", "address", "manager_id", "status"},
		Req:    []string{"code:仓库编码", "name:仓库名称"},
		Search: []string{"t.code", "t.name"}, Filters: statusFilter(),
		Sel: ", u.real_name AS manager_name", Joins: "LEFT JOIN sys_user u ON u.id=t.manager_id",
		Order: "t.code",
	}).register(mux)

	(&Res{
		Path: "categories", Table: "product_category", Alias: "t",
		Cols: []string{"parent_id", "name", "sort"},
		Req:  []string{"name:分类名称"}, Search: []string{"t.name"},
		Sel: ", pc.name AS parent_name", Joins: "LEFT JOIN product_category pc ON pc.id=t.parent_id",
		Order: "t.sort, t.id",
		Before: func(c *Ctx, m Row, id int64) error {
			if id > 0 && toInt(m["parent_id"]) == id {
				return bad("上级分类不能是自己")
			}
			return nil
		},
	}).register(mux)

	(&Res{
		Path: "units", Table: "unit", Alias: "t",
		Cols: []string{"name"}, Req: []string{"name:单位名称"}, Search: []string{"t.name"}, Order: "t.id",
	}).register(mux)

	(&Res{
		Path: "products", Table: "product", Alias: "t",
		Cols:   []string{"code", "name", "spec", "category_id", "base_unit_id", "barcode", "cost_price", "sale_price", "batch_managed", "safe_stock", "max_stock", "status"},
		Req:    []string{"code:商品编码", "name:商品名称", "category_id:分类", "base_unit_id:基本单位"},
		Search: []string{"t.code", "t.name", "t.spec", "t.barcode"}, Filters: []string{"status", "category_id", "batch_managed"},
		Sel: `, c.name AS category_name, un.name AS unit_name,
			(SELECT COALESCE(SUM(sb.qty),0) FROM stock_balance sb WHERE sb.product_id=t.id) AS stock_qty`,
		Joins: "LEFT JOIN product_category c ON c.id=t.category_id LEFT JOIN unit un ON un.id=t.base_unit_id",
		Order: "t.code",
		Before: func(c *Ctx, m Row, id int64) error {
			for _, k := range []string{"cost_price", "sale_price", "safe_stock", "max_stock"} {
				if v, ok := m[k]; ok && !blank(v) && num(v) < 0 {
					return bad("%s 不能为负数", k)
				}
			}
			if id > 0 && m["batch_managed"] != nil {
				cur := scalarI(c.tx, "SELECT batch_managed FROM product WHERE id=?", id)
				if cur != toInt(m["batch_managed"]) && scalarF(c.tx, "SELECT COALESCE(SUM(ABS(qty)+ABS(in_transit_qty)),0) FROM stock_balance WHERE product_id=?", id) > 0 {
					return conflict("该商品已有库存,不能修改「批次管理」属性")
				}
			}
			return nil
		},
	}).register(mux)

	(&Res{
		Path: "product-units", Table: "product_unit", Alias: "t",
		Cols: []string{"product_id", "unit_id", "ratio", "is_purchase", "is_sale"},
		Req:  []string{"product_id:商品", "unit_id:单位", "ratio:换算率"}, Filters: []string{"product_id"},
		Sel: ", un.name AS unit_name", Joins: "LEFT JOIN unit un ON un.id=t.unit_id",
		Before: func(c *Ctx, m Row, id int64) error {
			if v, ok := m["ratio"]; ok && num(v) <= 0 {
				return bad("换算率必须大于 0")
			}
			return nil
		},
	}).register(mux)

	(&Res{
		Path: "suppliers", Table: "supplier", Alias: "t",
		Cols:   []string{"code", "name", "contact", "phone", "address", "tax_no", "bank_account", "settle_days", "status"},
		Req:    []string{"code:供应商编码", "name:供应商名称"},
		Search: []string{"t.code", "t.name", "t.contact", "t.phone"}, Filters: statusFilter(),
		Sel:   `, (SELECT COALESCE(SUM(amount-paid_amount),0) FROM payable WHERE supplier_id=t.id) AS payable_balance`,
		Order: "t.code",
	}).register(mux)

	(&Res{
		Path: "customers", Table: "customer", Alias: "t",
		Cols:   []string{"code", "name", "contact", "phone", "address", "tax_no", "credit_limit", "settle_days", "price_level", "salesman_id", "status"},
		Req:    []string{"code:客户编码", "name:客户名称"},
		Search: []string{"t.code", "t.name", "t.contact", "t.phone"}, Filters: statusFilter(),
		Sel: `, u.real_name AS salesman_name,
			(SELECT COALESCE(SUM(amount-received_amount),0) FROM receivable WHERE customer_id=t.id) AS receivable_balance`,
		Joins: "LEFT JOIN sys_user u ON u.id=t.salesman_id",
		Order: "t.code",
	}).register(mux)

	// 下拉选择用的轻量数据
	mux.HandleFunc("GET /api/lookups", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		out := Row{}
		qs := map[string]string{
			"products": `SELECT p.id, p.code, p.name, p.spec, p.base_unit_id, un.name AS unit_name, p.cost_price, p.sale_price,
				p.batch_managed, p.safe_stock, p.status, p.category_id FROM product p LEFT JOIN unit un ON un.id=p.base_unit_id ORDER BY p.code`,
			"suppliers":  `SELECT id, code, name, settle_days, status FROM supplier ORDER BY code`,
			"customers":  `SELECT id, code, name, settle_days, credit_limit, status FROM customer ORDER BY code`,
			"warehouses": `SELECT id, code, name, status FROM warehouse ORDER BY code`,
			"categories": `SELECT id, parent_id, name FROM product_category ORDER BY sort, id`,
			"units":      `SELECT id, name FROM unit ORDER BY id`,
			"users":      `SELECT id, username, real_name, status FROM sys_user ORDER BY id`,
		}
		for k, s := range qs {
			rows, err := queryMaps(db, s)
			if err != nil {
				return nil, err
			}
			out[k] = rows
		}
		return out, nil
	}))
}
