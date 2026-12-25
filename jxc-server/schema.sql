-- 进销存系统 SQLite 建表脚本(由 MySQL 设计转换)
-- 日期 TEXT 'YYYY-MM-DD',时间 TEXT 'YYYY-MM-DD HH:MM:SS',金额/数量 REAL(应用层按 2/4 位小数舍入)
PRAGMA foreign_keys = ON;

-- 用户
CREATE TABLE sys_user (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  username TEXT NOT NULL,  -- 登录名
  real_name TEXT NOT NULL,  -- 姓名
  dept TEXT,  -- 部门
  phone TEXT,  -- 手机
  password_hash TEXT,  -- 密码哈希 salt$hash
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1启用 0停用
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (username)
);

-- 仓库
CREATE TABLE warehouse (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  code TEXT NOT NULL,  -- 仓库编码
  name TEXT NOT NULL,  -- 仓库名称
  address TEXT,  -- 地址
  manager_id INTEGER,  -- 仓库负责人
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1启用 0停用
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (code),
  FOREIGN KEY (manager_id) REFERENCES sys_user(id)
);
CREATE INDEX idx_warehouse_manager_id ON warehouse(manager_id);

-- 商品分类
CREATE TABLE product_category (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  parent_id INTEGER,  -- 上级分类
  name TEXT NOT NULL,  -- 分类名称
  sort INTEGER NOT NULL DEFAULT 0,  -- 排序
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  FOREIGN KEY (parent_id) REFERENCES product_category(id)
);
CREATE INDEX idx_product_category_parent_id ON product_category(parent_id);

-- 计量单位
CREATE TABLE unit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  name TEXT NOT NULL,  -- 单位名称
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (name)
);

-- 商品
CREATE TABLE product (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  code TEXT NOT NULL,  -- 商品编码
  name TEXT NOT NULL,  -- 商品名称
  spec TEXT,  -- 规格型号
  category_id INTEGER NOT NULL,  -- 分类
  base_unit_id INTEGER NOT NULL,  -- 基本单位
  barcode TEXT,  -- 条码
  cost_price REAL NOT NULL DEFAULT 0.0000,  -- 参考成本价
  sale_price REAL NOT NULL DEFAULT 0.0000,  -- 标准售价
  batch_managed INTEGER NOT NULL DEFAULT 0,  -- 是否批次/效期管理 1是
  safe_stock REAL NOT NULL DEFAULT 0.0000,  -- 安全库存
  max_stock REAL NOT NULL DEFAULT 0.0000,  -- 库存上限
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1启用 0停用
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (code),
  FOREIGN KEY (category_id) REFERENCES product_category(id),
  FOREIGN KEY (base_unit_id) REFERENCES unit(id)
);
CREATE INDEX idx_product_category_id ON product(category_id);
CREATE INDEX idx_product_base_unit_id ON product(base_unit_id);
CREATE INDEX idx_product_name ON product(name);

-- 商品辅助单位
CREATE TABLE product_unit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  product_id INTEGER NOT NULL,  -- 商品
  unit_id INTEGER NOT NULL,  -- 辅助单位
  ratio REAL NOT NULL DEFAULT 1.000000,  -- 换算率 1辅助单位=ratio基本单位
  is_purchase INTEGER NOT NULL DEFAULT 0,  -- 可用于采购
  is_sale INTEGER NOT NULL DEFAULT 0,  -- 可用于销售
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (product_id, unit_id),
  FOREIGN KEY (product_id) REFERENCES product(id),
  FOREIGN KEY (unit_id) REFERENCES unit(id)
);
CREATE INDEX idx_product_unit_product_id ON product_unit(product_id);
CREATE INDEX idx_product_unit_unit_id ON product_unit(unit_id);

-- 供应商
CREATE TABLE supplier (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  code TEXT NOT NULL,  -- 供应商编码
  name TEXT NOT NULL,  -- 供应商名称
  contact TEXT,  -- 联系人
  phone TEXT,  -- 电话
  address TEXT,  -- 地址
  tax_no TEXT,  -- 税号
  bank_account TEXT,  -- 银行账号
  settle_days INTEGER NOT NULL DEFAULT 0,  -- 账期(天)
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1启用 0停用
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (code)
);

-- 客户
CREATE TABLE customer (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  code TEXT NOT NULL,  -- 客户编码
  name TEXT NOT NULL,  -- 客户名称
  contact TEXT,  -- 联系人
  phone TEXT,  -- 电话
  address TEXT,  -- 地址
  tax_no TEXT,  -- 税号
  credit_limit REAL NOT NULL DEFAULT 0.00,  -- 信用额度
  settle_days INTEGER NOT NULL DEFAULT 0,  -- 账期(天)
  price_level TEXT,  -- 价格等级
  salesman_id INTEGER,  -- 归属业务员
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1启用 0停用
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (code),
  FOREIGN KEY (salesman_id) REFERENCES sys_user(id)
);
CREATE INDEX idx_customer_salesman_id ON customer(salesman_id);

-- 采购订单
CREATE TABLE purchase_order (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  order_no TEXT NOT NULL,  -- 订单号
  supplier_id INTEGER NOT NULL,  -- 供应商
  order_date TEXT NOT NULL,  -- 下单日期
  expect_date TEXT,  -- 期望到货日
  buyer_id INTEGER,  -- 采购员
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 含税总额
  tax_amount REAL NOT NULL DEFAULT 0.00,  -- 税额
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核 3部分到货 4已完成 5已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (order_no),
  FOREIGN KEY (supplier_id) REFERENCES supplier(id),
  FOREIGN KEY (buyer_id) REFERENCES sys_user(id)
);
CREATE INDEX idx_purchase_order_supplier_id ON purchase_order(supplier_id);
CREATE INDEX idx_purchase_order_buyer_id ON purchase_order(buyer_id);

-- 采购订单明细
CREATE TABLE purchase_order_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  order_id INTEGER NOT NULL,  -- 订单
  product_id INTEGER NOT NULL,  -- 商品
  qty REAL NOT NULL DEFAULT 0.0000,  -- 订购数量(基本单位)
  price REAL NOT NULL DEFAULT 0.0000,  -- 单价
  tax_rate REAL NOT NULL DEFAULT 0.00,  -- 税率%
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  received_qty REAL NOT NULL DEFAULT 0.0000,  -- 已收数量
  FOREIGN KEY (order_id) REFERENCES purchase_order(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_purchase_order_item_order_id ON purchase_order_item(order_id);
CREATE INDEX idx_purchase_order_item_product_id ON purchase_order_item(product_id);

-- 采购入库单
CREATE TABLE purchase_receipt (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  receipt_no TEXT NOT NULL,  -- 入库单号
  order_id INTEGER,  -- 来源订单
  supplier_id INTEGER NOT NULL,  -- 供应商
  warehouse_id INTEGER NOT NULL,  -- 入库仓库
  receipt_date TEXT NOT NULL,  -- 入库日期
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 总金额
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核(已入库) 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (receipt_no),
  FOREIGN KEY (order_id) REFERENCES purchase_order(id),
  FOREIGN KEY (supplier_id) REFERENCES supplier(id),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_purchase_receipt_order_id ON purchase_receipt(order_id);
CREATE INDEX idx_purchase_receipt_supplier_id ON purchase_receipt(supplier_id);
CREATE INDEX idx_purchase_receipt_warehouse_id ON purchase_receipt(warehouse_id);

-- 采购入库明细
CREATE TABLE purchase_receipt_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  receipt_id INTEGER NOT NULL,  -- 入库单
  order_item_id INTEGER,  -- 订单明细
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  produce_date TEXT,  -- 生产日期
  expire_date TEXT,  -- 到期日
  qty REAL NOT NULL DEFAULT 0.0000,  -- 入库数量
  price REAL NOT NULL DEFAULT 0.0000,  -- 入库单价
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  FOREIGN KEY (receipt_id) REFERENCES purchase_receipt(id),
  FOREIGN KEY (order_item_id) REFERENCES purchase_order_item(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_purchase_receipt_item_receipt_id ON purchase_receipt_item(receipt_id);
CREATE INDEX idx_purchase_receipt_item_order_item_id ON purchase_receipt_item(order_item_id);
CREATE INDEX idx_purchase_receipt_item_product_id ON purchase_receipt_item(product_id);

-- 采购退货单
CREATE TABLE purchase_return (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  return_no TEXT NOT NULL,  -- 退货单号
  receipt_id INTEGER,  -- 原入库单
  supplier_id INTEGER NOT NULL,  -- 供应商
  warehouse_id INTEGER NOT NULL,  -- 出库仓库
  return_date TEXT NOT NULL,  -- 退货日期
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 退货金额
  reason TEXT,  -- 退货原因
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核(已出库) 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (return_no),
  FOREIGN KEY (receipt_id) REFERENCES purchase_receipt(id),
  FOREIGN KEY (supplier_id) REFERENCES supplier(id),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_purchase_return_receipt_id ON purchase_return(receipt_id);
CREATE INDEX idx_purchase_return_supplier_id ON purchase_return(supplier_id);
CREATE INDEX idx_purchase_return_warehouse_id ON purchase_return(warehouse_id);

-- 采购退货明细
CREATE TABLE purchase_return_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  return_id INTEGER NOT NULL,  -- 退货单
  receipt_item_id INTEGER,  -- 原入库明细
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  qty REAL NOT NULL DEFAULT 0.0000,  -- 退货数量
  price REAL NOT NULL DEFAULT 0.0000,  -- 单价
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  FOREIGN KEY (return_id) REFERENCES purchase_return(id),
  FOREIGN KEY (receipt_item_id) REFERENCES purchase_receipt_item(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_purchase_return_item_return_id ON purchase_return_item(return_id);
CREATE INDEX idx_purchase_return_item_receipt_item_id ON purchase_return_item(receipt_item_id);
CREATE INDEX idx_purchase_return_item_product_id ON purchase_return_item(product_id);

-- 销售订单
CREATE TABLE sales_order (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  order_no TEXT NOT NULL,  -- 订单号
  quote_no TEXT,  -- 来源报价单号(可选)
  customer_id INTEGER NOT NULL,  -- 客户
  order_date TEXT NOT NULL,  -- 下单日期
  delivery_date TEXT,  -- 要求交期
  salesman_id INTEGER,  -- 业务员
  warehouse_id INTEGER,  -- 发货仓库(审核时按此仓预留库存)
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 含税总额
  tax_amount REAL NOT NULL DEFAULT 0.00,  -- 税额
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核 3部分发货 4已完成 5已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (order_no),
  FOREIGN KEY (customer_id) REFERENCES customer(id),
  FOREIGN KEY (salesman_id) REFERENCES sys_user(id),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_sales_order_customer_id ON sales_order(customer_id);
CREATE INDEX idx_sales_order_salesman_id ON sales_order(salesman_id);
CREATE INDEX idx_sales_order_warehouse_id ON sales_order(warehouse_id);

-- 销售订单明细
CREATE TABLE sales_order_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  order_id INTEGER NOT NULL,  -- 订单
  product_id INTEGER NOT NULL,  -- 商品
  qty REAL NOT NULL DEFAULT 0.0000,  -- 订购数量(基本单位)
  price REAL NOT NULL DEFAULT 0.0000,  -- 单价
  discount_rate REAL NOT NULL DEFAULT 1.0000,  -- 折扣率
  tax_rate REAL NOT NULL DEFAULT 0.00,  -- 税率%
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  locked_qty REAL NOT NULL DEFAULT 0.0000,  -- 已锁定库存
  shipped_qty REAL NOT NULL DEFAULT 0.0000,  -- 已发数量
  FOREIGN KEY (order_id) REFERENCES sales_order(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_sales_order_item_order_id ON sales_order_item(order_id);
CREATE INDEX idx_sales_order_item_product_id ON sales_order_item(product_id);

-- 销售出库单
CREATE TABLE sales_delivery (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  delivery_no TEXT NOT NULL,  -- 出库单号
  order_id INTEGER,  -- 来源订单
  customer_id INTEGER NOT NULL,  -- 客户
  warehouse_id INTEGER NOT NULL,  -- 出库仓库
  delivery_date TEXT NOT NULL,  -- 出库日期
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 销售金额
  total_cost REAL NOT NULL DEFAULT 0.00,  -- 成本金额
  logistics_no TEXT,  -- 物流单号
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核(已出库) 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (delivery_no),
  FOREIGN KEY (order_id) REFERENCES sales_order(id),
  FOREIGN KEY (customer_id) REFERENCES customer(id),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_sales_delivery_order_id ON sales_delivery(order_id);
CREATE INDEX idx_sales_delivery_customer_id ON sales_delivery(customer_id);
CREATE INDEX idx_sales_delivery_warehouse_id ON sales_delivery(warehouse_id);

-- 销售出库明细
CREATE TABLE sales_delivery_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  delivery_id INTEGER NOT NULL,  -- 出库单
  order_item_id INTEGER,  -- 订单明细
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  qty REAL NOT NULL DEFAULT 0.0000,  -- 出库数量
  price REAL NOT NULL DEFAULT 0.0000,  -- 销售单价
  cost_price REAL NOT NULL DEFAULT 0.0000,  -- 成本单价
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  FOREIGN KEY (delivery_id) REFERENCES sales_delivery(id),
  FOREIGN KEY (order_item_id) REFERENCES sales_order_item(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_sales_delivery_item_delivery_id ON sales_delivery_item(delivery_id);
CREATE INDEX idx_sales_delivery_item_order_item_id ON sales_delivery_item(order_item_id);
CREATE INDEX idx_sales_delivery_item_product_id ON sales_delivery_item(product_id);

-- 销售退货单
CREATE TABLE sales_return (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  return_no TEXT NOT NULL,  -- 退货单号
  delivery_id INTEGER,  -- 原出库单
  customer_id INTEGER NOT NULL,  -- 客户
  warehouse_id INTEGER NOT NULL,  -- 入库仓库
  return_date TEXT NOT NULL,  -- 退货日期
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 退货金额
  reason TEXT,  -- 退货原因
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核(已入库) 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (return_no),
  FOREIGN KEY (delivery_id) REFERENCES sales_delivery(id),
  FOREIGN KEY (customer_id) REFERENCES customer(id),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_sales_return_delivery_id ON sales_return(delivery_id);
CREATE INDEX idx_sales_return_customer_id ON sales_return(customer_id);
CREATE INDEX idx_sales_return_warehouse_id ON sales_return(warehouse_id);

-- 销售退货明细
CREATE TABLE sales_return_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  return_id INTEGER NOT NULL,  -- 退货单
  delivery_item_id INTEGER,  -- 原出库明细
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  qty REAL NOT NULL DEFAULT 0.0000,  -- 退货数量
  price REAL NOT NULL DEFAULT 0.0000,  -- 单价
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  resellable INTEGER NOT NULL DEFAULT 1,  -- 是否可再售 1是 0转报损
  FOREIGN KEY (return_id) REFERENCES sales_return(id),
  FOREIGN KEY (delivery_item_id) REFERENCES sales_delivery_item(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_sales_return_item_return_id ON sales_return_item(return_id);
CREATE INDEX idx_sales_return_item_delivery_item_id ON sales_return_item(delivery_item_id);
CREATE INDEX idx_sales_return_item_product_id ON sales_return_item(product_id);

-- 库存余额
CREATE TABLE stock_balance (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  warehouse_id INTEGER NOT NULL,  -- 仓库
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT NOT NULL DEFAULT '',  -- 批次号(无批次为空串)
  qty REAL NOT NULL DEFAULT 0.0000,  -- 现存数量
  locked_qty REAL NOT NULL DEFAULT 0.0000,  -- 已锁定数量
  in_transit_qty REAL NOT NULL DEFAULT 0.0000,  -- 在途数量
  avg_cost REAL NOT NULL DEFAULT 0.0000,  -- 加权平均成本
  expire_date TEXT,  -- 到期日
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (warehouse_id, product_id, batch_no),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_stock_balance_warehouse_id ON stock_balance(warehouse_id);
CREATE INDEX idx_stock_balance_product_id ON stock_balance(product_id);

-- 库存流水
CREATE TABLE stock_ledger (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  warehouse_id INTEGER NOT NULL,  -- 仓库
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT NOT NULL DEFAULT '',  -- 批次号
  biz_type TEXT NOT NULL,  -- 业务类型 PURCHASE_IN/PURCHASE_RETURN/SALES_OUT/SALES_RETURN/TRANSFER_OUT/TRANSFER_IN/CHECK_ADJ/LOSS/GAIN
  biz_id INTEGER NOT NULL,  -- 来源单据ID
  biz_no TEXT NOT NULL,  -- 来源单据号
  direction INTEGER NOT NULL,  -- 方向 1入库 -1出库
  qty REAL NOT NULL DEFAULT 0.0000,  -- 变动数量
  unit_cost REAL NOT NULL DEFAULT 0.0000,  -- 单位成本
  amount REAL NOT NULL DEFAULT 0.00,  -- 变动金额
  balance_qty REAL NOT NULL DEFAULT 0.0000,  -- 变动后结存
  biz_time TEXT NOT NULL,  -- 业务时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_stock_ledger_warehouse_id ON stock_ledger(warehouse_id);
CREATE INDEX idx_stock_ledger_product_id ON stock_ledger(product_id);
CREATE INDEX idx_ledger_prod_wh_time ON stock_ledger(product_id, warehouse_id, biz_time);
CREATE INDEX idx_ledger_biz ON stock_ledger(biz_type, biz_id);

-- 调拨单
CREATE TABLE stock_transfer (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  transfer_no TEXT NOT NULL,  -- 调拨单号
  from_warehouse_id INTEGER NOT NULL,  -- 调出仓库
  to_warehouse_id INTEGER NOT NULL,  -- 调入仓库
  transfer_date TEXT NOT NULL,  -- 调拨日期
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已调出(在途) 3已调入 4已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (transfer_no),
  FOREIGN KEY (from_warehouse_id) REFERENCES warehouse(id),
  FOREIGN KEY (to_warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_stock_transfer_from_warehouse_id ON stock_transfer(from_warehouse_id);
CREATE INDEX idx_stock_transfer_to_warehouse_id ON stock_transfer(to_warehouse_id);

-- 调拨明细
CREATE TABLE stock_transfer_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  transfer_id INTEGER NOT NULL,  -- 调拨单
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  qty REAL NOT NULL DEFAULT 0.0000,  -- 调拨数量
  FOREIGN KEY (transfer_id) REFERENCES stock_transfer(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_stock_transfer_item_transfer_id ON stock_transfer_item(transfer_id);
CREATE INDEX idx_stock_transfer_item_product_id ON stock_transfer_item(product_id);

-- 盘点单
CREATE TABLE stock_check (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  check_no TEXT NOT NULL,  -- 盘点单号
  warehouse_id INTEGER NOT NULL,  -- 盘点仓库
  check_date TEXT NOT NULL,  -- 盘点日期
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0盘点中 1待审核 2已审核(已调账) 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (check_no),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
);
CREATE INDEX idx_stock_check_warehouse_id ON stock_check(warehouse_id);

-- 盘点明细
CREATE TABLE stock_check_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  check_id INTEGER NOT NULL,  -- 盘点单
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  book_qty REAL NOT NULL DEFAULT 0.0000,  -- 账面数量
  actual_qty REAL NOT NULL DEFAULT 0.0000,  -- 实盘数量
  diff_qty REAL NOT NULL DEFAULT 0.0000,  -- 差异数量
  unit_cost REAL NOT NULL DEFAULT 0.0000,  -- 单位成本
  FOREIGN KEY (check_id) REFERENCES stock_check(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_stock_check_item_check_id ON stock_check_item(check_id);
CREATE INDEX idx_stock_check_item_product_id ON stock_check_item(product_id);

-- 报损报溢单
CREATE TABLE stock_adjust (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  adjust_no TEXT NOT NULL,  -- 单号
  warehouse_id INTEGER NOT NULL,  -- 仓库
  adjust_type INTEGER NOT NULL DEFAULT 1,  -- 类型 1报损 2报溢
  check_id INTEGER,  -- 来源盘点单
  reason TEXT,  -- 原因
  total_amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (adjust_no),
  FOREIGN KEY (warehouse_id) REFERENCES warehouse(id),
  FOREIGN KEY (check_id) REFERENCES stock_check(id)
);
CREATE INDEX idx_stock_adjust_warehouse_id ON stock_adjust(warehouse_id);
CREATE INDEX idx_stock_adjust_check_id ON stock_adjust(check_id);

-- 报损报溢明细
CREATE TABLE stock_adjust_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  adjust_id INTEGER NOT NULL,  -- 报损报溢单
  product_id INTEGER NOT NULL,  -- 商品
  batch_no TEXT,  -- 批次号
  qty REAL NOT NULL DEFAULT 0.0000,  -- 数量
  unit_cost REAL NOT NULL DEFAULT 0.0000,  -- 单位成本
  FOREIGN KEY (adjust_id) REFERENCES stock_adjust(id),
  FOREIGN KEY (product_id) REFERENCES product(id)
);
CREATE INDEX idx_stock_adjust_item_adjust_id ON stock_adjust_item(adjust_id);
CREATE INDEX idx_stock_adjust_item_product_id ON stock_adjust_item(product_id);

-- 应付账款
CREATE TABLE payable (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  supplier_id INTEGER NOT NULL,  -- 供应商
  source_type TEXT NOT NULL,  -- 来源类型 PURCHASE_RECEIPT/PURCHASE_RETURN
  source_id INTEGER NOT NULL,  -- 来源单据ID
  source_no TEXT NOT NULL,  -- 来源单据号
  amount REAL NOT NULL DEFAULT 0.00,  -- 应付金额(退货为负)
  paid_amount REAL NOT NULL DEFAULT 0.00,  -- 已付金额
  due_date TEXT,  -- 到期日
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0未付 1部分 2已清
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  FOREIGN KEY (supplier_id) REFERENCES supplier(id)
);
CREATE INDEX idx_payable_supplier_id ON payable(supplier_id);
CREATE INDEX idx_payable_supplier ON payable(supplier_id, status);

-- 应收账款
CREATE TABLE receivable (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  customer_id INTEGER NOT NULL,  -- 客户
  source_type TEXT NOT NULL,  -- 来源类型 SALES_DELIVERY/SALES_RETURN
  source_id INTEGER NOT NULL,  -- 来源单据ID
  source_no TEXT NOT NULL,  -- 来源单据号
  amount REAL NOT NULL DEFAULT 0.00,  -- 应收金额(退货为负)
  received_amount REAL NOT NULL DEFAULT 0.00,  -- 已收金额
  due_date TEXT,  -- 到期日
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0未收 1部分 2已清
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  FOREIGN KEY (customer_id) REFERENCES customer(id)
);
CREATE INDEX idx_receivable_customer_id ON receivable(customer_id);
CREATE INDEX idx_receivable_customer ON receivable(customer_id, status);

-- 收付款单
CREATE TABLE payment (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  payment_no TEXT NOT NULL,  -- 单号
  direction INTEGER NOT NULL DEFAULT 1,  -- 方向 1收款 2付款
  customer_id INTEGER,  -- 客户(收款时)
  supplier_id INTEGER,  -- 供应商(付款时)
  amount REAL NOT NULL DEFAULT 0.00,  -- 金额
  method TEXT NOT NULL,  -- 结算方式 现金/转账/微信/支付宝/承兑
  pay_date TEXT NOT NULL,  -- 收付款日期
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0草稿 1待审核 2已审核 3已作废
  remark TEXT,  -- 备注
  created_by INTEGER,  -- 制单人ID
  audit_by INTEGER,  -- 审核人ID
  audit_time TEXT,  -- 审核时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (payment_no),
  FOREIGN KEY (customer_id) REFERENCES customer(id),
  FOREIGN KEY (supplier_id) REFERENCES supplier(id)
);
CREATE INDEX idx_payment_customer_id ON payment(customer_id);
CREATE INDEX idx_payment_supplier_id ON payment(supplier_id);

-- 核销记录
CREATE TABLE settlement (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  payment_id INTEGER NOT NULL,  -- 收付款单
  payable_id INTEGER,  -- 核销的应付
  receivable_id INTEGER,  -- 核销的应收
  amount REAL NOT NULL DEFAULT 0.00,  -- 本次核销金额
  settle_date TEXT NOT NULL,  -- 核销日期
  FOREIGN KEY (payment_id) REFERENCES payment(id),
  FOREIGN KEY (payable_id) REFERENCES payable(id),
  FOREIGN KEY (receivable_id) REFERENCES receivable(id)
);
CREATE INDEX idx_settlement_payment_id ON settlement(payment_id);
CREATE INDEX idx_settlement_payable_id ON settlement(payable_id);
CREATE INDEX idx_settlement_receivable_id ON settlement(receivable_id);

-- 发票
CREATE TABLE invoice (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  invoice_no TEXT NOT NULL,  -- 发票号
  direction INTEGER NOT NULL DEFAULT 1,  -- 方向 1销项 2进项
  customer_id INTEGER,  -- 客户(销项)
  supplier_id INTEGER,  -- 供应商(进项)
  source_no TEXT,  -- 关联单据号
  amount REAL NOT NULL DEFAULT 0.00,  -- 价税合计
  tax_amount REAL NOT NULL DEFAULT 0.00,  -- 税额
  invoice_date TEXT NOT NULL,  -- 开票日期
  status INTEGER NOT NULL DEFAULT 1,  -- 状态 1正常 2作废红冲
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (invoice_no),
  FOREIGN KEY (customer_id) REFERENCES customer(id),
  FOREIGN KEY (supplier_id) REFERENCES supplier(id)
);
CREATE INDEX idx_invoice_customer_id ON invoice(customer_id);
CREATE INDEX idx_invoice_supplier_id ON invoice(supplier_id);

-- 会计期间结账
CREATE TABLE period_close (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  period TEXT NOT NULL,  -- 期间 YYYY-MM
  status INTEGER NOT NULL DEFAULT 0,  -- 状态 0未结账 1已结账
  closed_by INTEGER,  -- 结账人
  closed_at TEXT,  -- 结账时间
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 更新时间
  UNIQUE (period),
  FOREIGN KEY (closed_by) REFERENCES sys_user(id)
);
CREATE INDEX idx_period_close_closed_by ON period_close(closed_by);

-- 操作日志
CREATE TABLE operation_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,  -- 主键
  user_id INTEGER NOT NULL,  -- 操作人
  doc_type TEXT NOT NULL,  -- 单据类型
  doc_id INTEGER NOT NULL,  -- 单据ID
  action TEXT NOT NULL,  -- 动作 新建/审核/反审/作废/红冲
  detail TEXT,  -- 详情
  created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),  -- 创建时间
  FOREIGN KEY (user_id) REFERENCES sys_user(id)
);
CREATE INDEX idx_operation_log_user_id ON operation_log(user_id);
CREATE INDEX idx_log_doc ON operation_log(doc_type, doc_id);
