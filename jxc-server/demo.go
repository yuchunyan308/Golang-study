package main

// seedDemo 写入演示数据(-demo 参数且数据库为空时执行):基础资料 + 一批已审核的采购/销售单据。
// 全部走正式的业务函数,所以库存、应收应付、流水都是真实可对账的。
func seedDemo() error {
	return withTx(1, func(c *Ctx) error {
		ex := func(q string, a ...any) (int64, error) {
			res, err := c.tx.Exec(q, a...)
			if err != nil {
				return 0, err
			}
			return res.LastInsertId()
		}
		// 仓库
		wh2, err := ex(`INSERT INTO warehouse(code,name,address,manager_id) VALUES('WH02','成品仓','',1)`)
		if err != nil {
			return err
		}
		_ = wh2
		// 分类
		cat := map[string]int64{}
		for _, n := range []string{"饮料", "食品", "日化"} {
			id, err := ex(`INSERT INTO product_category(name, sort) VALUES(?,1)`, n)
			if err != nil {
				return err
			}
			cat[n] = id
		}
		unit := func(n string) int64 { return scalarI(c.tx, "SELECT id FROM unit WHERE name=?", n) }
		type pd struct {
			code, name, spec, cat, unit string
			cost, price, safe           float64
			batch                       int
		}
		prods := []pd{
			{"P001", "矿泉水 550ml", "24瓶/箱", "饮料", "箱", 18, 28, 20, 1},
			{"P002", "橙汁 1L", "12瓶/箱", "饮料", "箱", 42, 66, 10, 1},
			{"P003", "苏打饼干", "400g", "食品", "包", 6.5, 10.9, 50, 0},
			{"P004", "方便面", "5连包", "食品", "包", 9, 14.8, 30, 0},
			{"P005", "洗手液", "500ml", "日化", "瓶", 8, 15.9, 20, 0},
			{"P006", "抽纸", "3层 120抽", "日化", "包", 3.2, 5.9, 100, 0},
		}
		pid := map[string]int64{}
		for _, p := range prods {
			id, err := ex(`INSERT INTO product(code,name,spec,category_id,base_unit_id,cost_price,sale_price,safe_stock,batch_managed) VALUES(?,?,?,?,?,?,?,?,?)`,
				p.code, p.name, p.spec, cat[p.cat], unit(p.unit), p.cost, p.price, p.safe, p.batch)
			if err != nil {
				return err
			}
			pid[p.code] = id
		}
		sup := map[string]int64{}
		for _, s := range [][]string{{"S001", "华润饮品批发"}, {"S002", "康师傅食品经销"}, {"S003", "蓝月亮日化供应"}} {
			id, err := ex(`INSERT INTO supplier(code,name,contact,phone,settle_days) VALUES(?,?,?,?,30)`, s[0], s[1], "联系人", "13800000000")
			if err != nil {
				return err
			}
			sup[s[0]] = id
		}
		cus := map[string]int64{}
		for _, s := range [][]string{{"C001", "好邻居便利店"}, {"C002", "万家超市"}, {"C003", "阳光社区团购"}} {
			id, err := ex(`INSERT INTO customer(code,name,contact,phone,credit_limit,settle_days,salesman_id) VALUES(?,?,?,?,50000,15,1)`, s[0], s[1], "联系人", "13900000000")
			if err != nil {
				return err
			}
			cus[s[0]] = id
		}

		// 采购:下单 → 审核 → 生成入库单 → 审核
		buy := func(supplier string, lines []Row) error {
			ls := make([]any, len(lines))
			for i, l := range lines {
				ls[i] = l
			}
			oid, err := purchaseOrder.Create(c, Row{"supplier_id": sup[supplier], "buyer_id": 1, "items": ls})
			if err != nil {
				return err
			}
			if err := purchaseOrder.Audit(c, oid); err != nil {
				return err
			}
			rid, err := makeReceiptFromOrder(c, oid, 0)
			if err != nil {
				return err
			}
			// 批次商品补批次与效期
			_, items, _ := purchaseReceipt.load(c.tx, rid)
			for _, it := range items {
				if toInt(it["product_batch_managed"]) == 1 {
					exp := "2027-06-30"
					if toInt(it["product_id"]) == pid["P002"] {
						exp = "2026-12-15"
					}
					if _, err := c.tx.Exec("UPDATE purchase_receipt_item SET batch_no=?, expire_date=? WHERE id=?", "B2026-"+str(it["product_code"]), exp, toInt(it["id"])); err != nil {
						return err
					}
				}
			}
			return purchaseReceipt.Audit(c, rid)
		}
		if err := buy("S001", []Row{{"product_id": pid["P001"], "qty": 120, "price": 18}, {"product_id": pid["P002"], "qty": 40, "price": 42}}); err != nil {
			return err
		}
		if err := buy("S002", []Row{{"product_id": pid["P003"], "qty": 300, "price": 6.5}, {"product_id": pid["P004"], "qty": 200, "price": 9}}); err != nil {
			return err
		}
		if err := buy("S003", []Row{{"product_id": pid["P005"], "qty": 80, "price": 8}, {"product_id": pid["P006"], "qty": 400, "price": 3.2}}); err != nil {
			return err
		}

		// 销售:下单 → 审核(预留库存)→ 生成出库单 → 审核
		sell := func(customer string, lines []Row) error {
			ls := make([]any, len(lines))
			for i, l := range lines {
				ls[i] = l
			}
			oid, err := salesOrder.Create(c, Row{"customer_id": cus[customer], "salesman_id": 1, "warehouse_id": 1, "items": ls})
			if err != nil {
				return err
			}
			if err := salesOrder.Audit(c, oid); err != nil {
				return err
			}
			did, err := makeDeliveryFromOrder(c, oid)
			if err != nil {
				return err
			}
			return salesDelivery.Audit(c, did)
		}
		if err := sell("C001", []Row{{"product_id": pid["P001"], "qty": 30, "price": 28}, {"product_id": pid["P003"], "qty": 60, "price": 10.9}}); err != nil {
			return err
		}
		if err := sell("C002", []Row{{"product_id": pid["P002"], "qty": 12, "price": 66}, {"product_id": pid["P006"], "qty": 150, "price": 5.9}}); err != nil {
			return err
		}
		// 留一张已审核、尚未发货的订单,演示库存预留(锁定)
		oid, err := salesOrder.Create(c, Row{"customer_id": cus["C003"], "salesman_id": 1, "warehouse_id": 1,
			"items": []any{Row{"product_id": pid["P004"], "qty": 80, "price": 14.8}, Row{"product_id": pid["P005"], "qty": 20, "price": 15.9, "discount_rate": 0.95}}})
		if err != nil {
			return err
		}
		if err := salesOrder.Audit(c, oid); err != nil {
			return err
		}
		// 留一张待审核的草稿采购订单
		_, err = purchaseOrder.Create(c, Row{"supplier_id": sup["S001"], "buyer_id": 1, "items": []any{Row{"product_id": pid["P001"], "qty": 60, "price": 18}}})
		return err
	})
}
