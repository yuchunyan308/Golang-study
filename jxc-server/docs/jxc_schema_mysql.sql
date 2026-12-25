-- ============================================================
-- 进销存系统 数据库脚本 (MySQL 8.0, InnoDB, utf8mb4)
-- 共 35 张表 | 数量字段统一为基本单位 | 单据审核后才写库存流水
-- ============================================================
SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ---------------------------------------------------------
-- 基础资料
-- ---------------------------------------------------------
CREATE TABLE `sys_user` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `username` varchar(50) NOT NULL COMMENT '登录名',
  `real_name` varchar(50) NOT NULL COMMENT '姓名',
  `dept` varchar(50) NULL COMMENT '部门',
  `phone` varchar(20) NULL COMMENT '手机',
  `password_hash` varchar(200) NULL COMMENT '密码哈希 salt$hash',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1启用 0停用',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sys_user_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户';

CREATE TABLE `warehouse` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `code` varchar(30) NOT NULL COMMENT '仓库编码',
  `name` varchar(100) NOT NULL COMMENT '仓库名称',
  `address` varchar(255) NULL COMMENT '地址',
  `manager_id` bigint unsigned NULL COMMENT '仓库负责人',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1启用 0停用',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_warehouse_code` (`code`),
  CONSTRAINT `fk_warehouse_manager_id` FOREIGN KEY (`manager_id`) REFERENCES `sys_user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='仓库';

CREATE TABLE `product_category` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `parent_id` bigint unsigned NULL COMMENT '上级分类',
  `name` varchar(100) NOT NULL COMMENT '分类名称',
  `sort` int NOT NULL DEFAULT 0 COMMENT '排序',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_product_category_parent_id` FOREIGN KEY (`parent_id`) REFERENCES `product_category` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='商品分类';

CREATE TABLE `unit` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `name` varchar(20) NOT NULL COMMENT '单位名称',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_unit_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='计量单位';

CREATE TABLE `product` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `code` varchar(50) NOT NULL COMMENT '商品编码',
  `name` varchar(200) NOT NULL COMMENT '商品名称',
  `spec` varchar(100) NULL COMMENT '规格型号',
  `category_id` bigint unsigned NOT NULL COMMENT '分类',
  `base_unit_id` bigint unsigned NOT NULL COMMENT '基本单位',
  `barcode` varchar(50) NULL COMMENT '条码',
  `cost_price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '参考成本价',
  `sale_price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '标准售价',
  `batch_managed` tinyint NOT NULL DEFAULT 0 COMMENT '是否批次/效期管理 1是',
  `safe_stock` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '安全库存',
  `max_stock` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '库存上限',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1启用 0停用',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_product_code` (`code`),
  KEY `idx_product_name` (`name`),
  CONSTRAINT `fk_product_category_id` FOREIGN KEY (`category_id`) REFERENCES `product_category` (`id`),
  CONSTRAINT `fk_product_base_unit_id` FOREIGN KEY (`base_unit_id`) REFERENCES `unit` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='商品';

CREATE TABLE `product_unit` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `unit_id` bigint unsigned NOT NULL COMMENT '辅助单位',
  `ratio` decimal(18,6) NOT NULL DEFAULT 1.000000 COMMENT '换算率 1辅助单位=ratio基本单位',
  `is_purchase` tinyint NOT NULL DEFAULT 0 COMMENT '可用于采购',
  `is_sale` tinyint NOT NULL DEFAULT 0 COMMENT '可用于销售',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_product_unit` (`product_id`, `unit_id`),
  CONSTRAINT `fk_product_unit_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`),
  CONSTRAINT `fk_product_unit_unit_id` FOREIGN KEY (`unit_id`) REFERENCES `unit` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='商品辅助单位';

CREATE TABLE `supplier` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `code` varchar(30) NOT NULL COMMENT '供应商编码',
  `name` varchar(200) NOT NULL COMMENT '供应商名称',
  `contact` varchar(50) NULL COMMENT '联系人',
  `phone` varchar(30) NULL COMMENT '电话',
  `address` varchar(255) NULL COMMENT '地址',
  `tax_no` varchar(50) NULL COMMENT '税号',
  `bank_account` varchar(100) NULL COMMENT '银行账号',
  `settle_days` int NOT NULL DEFAULT 0 COMMENT '账期(天)',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1启用 0停用',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_supplier_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='供应商';

CREATE TABLE `customer` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `code` varchar(30) NOT NULL COMMENT '客户编码',
  `name` varchar(200) NOT NULL COMMENT '客户名称',
  `contact` varchar(50) NULL COMMENT '联系人',
  `phone` varchar(30) NULL COMMENT '电话',
  `address` varchar(255) NULL COMMENT '地址',
  `tax_no` varchar(50) NULL COMMENT '税号',
  `credit_limit` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '信用额度',
  `settle_days` int NOT NULL DEFAULT 0 COMMENT '账期(天)',
  `price_level` varchar(20) NULL COMMENT '价格等级',
  `salesman_id` bigint unsigned NULL COMMENT '归属业务员',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1启用 0停用',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_customer_code` (`code`),
  CONSTRAINT `fk_customer_salesman_id` FOREIGN KEY (`salesman_id`) REFERENCES `sys_user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='客户';

-- ---------------------------------------------------------
-- 采购
-- ---------------------------------------------------------
CREATE TABLE `purchase_order` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_no` varchar(32) NOT NULL COMMENT '订单号',
  `supplier_id` bigint unsigned NOT NULL COMMENT '供应商',
  `order_date` date NOT NULL COMMENT '下单日期',
  `expect_date` date NULL COMMENT '期望到货日',
  `buyer_id` bigint unsigned NULL COMMENT '采购员',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '含税总额',
  `tax_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '税额',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核 3部分到货 4已完成 5已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_purchase_order_order_no` (`order_no`),
  CONSTRAINT `fk_purchase_order_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`),
  CONSTRAINT `fk_purchase_order_buyer_id` FOREIGN KEY (`buyer_id`) REFERENCES `sys_user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购订单';

CREATE TABLE `purchase_order_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_id` bigint unsigned NOT NULL COMMENT '订单',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '订购数量(基本单位)',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单价',
  `tax_rate` decimal(5,2) NOT NULL DEFAULT 0.00 COMMENT '税率%',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  `received_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '已收数量',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_purchase_order_item_order_id` FOREIGN KEY (`order_id`) REFERENCES `purchase_order` (`id`),
  CONSTRAINT `fk_purchase_order_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购订单明细';

CREATE TABLE `purchase_receipt` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `receipt_no` varchar(32) NOT NULL COMMENT '入库单号',
  `order_id` bigint unsigned NULL COMMENT '来源订单',
  `supplier_id` bigint unsigned NOT NULL COMMENT '供应商',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '入库仓库',
  `receipt_date` date NOT NULL COMMENT '入库日期',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '总金额',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核(已入库) 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_purchase_receipt_receipt_no` (`receipt_no`),
  CONSTRAINT `fk_purchase_receipt_order_id` FOREIGN KEY (`order_id`) REFERENCES `purchase_order` (`id`),
  CONSTRAINT `fk_purchase_receipt_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`),
  CONSTRAINT `fk_purchase_receipt_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购入库单';

CREATE TABLE `purchase_receipt_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `receipt_id` bigint unsigned NOT NULL COMMENT '入库单',
  `order_item_id` bigint unsigned NULL COMMENT '订单明细',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `produce_date` date NULL COMMENT '生产日期',
  `expire_date` date NULL COMMENT '到期日',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '入库数量',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '入库单价',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_purchase_receipt_item_receipt_id` FOREIGN KEY (`receipt_id`) REFERENCES `purchase_receipt` (`id`),
  CONSTRAINT `fk_purchase_receipt_item_order_item_id` FOREIGN KEY (`order_item_id`) REFERENCES `purchase_order_item` (`id`),
  CONSTRAINT `fk_purchase_receipt_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购入库明细';

CREATE TABLE `purchase_return` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `return_no` varchar(32) NOT NULL COMMENT '退货单号',
  `receipt_id` bigint unsigned NULL COMMENT '原入库单',
  `supplier_id` bigint unsigned NOT NULL COMMENT '供应商',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '出库仓库',
  `return_date` date NOT NULL COMMENT '退货日期',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '退货金额',
  `reason` varchar(255) NULL COMMENT '退货原因',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核(已出库) 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_purchase_return_return_no` (`return_no`),
  CONSTRAINT `fk_purchase_return_receipt_id` FOREIGN KEY (`receipt_id`) REFERENCES `purchase_receipt` (`id`),
  CONSTRAINT `fk_purchase_return_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`),
  CONSTRAINT `fk_purchase_return_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购退货单';

CREATE TABLE `purchase_return_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `return_id` bigint unsigned NOT NULL COMMENT '退货单',
  `receipt_item_id` bigint unsigned NULL COMMENT '原入库明细',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '退货数量',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单价',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_purchase_return_item_return_id` FOREIGN KEY (`return_id`) REFERENCES `purchase_return` (`id`),
  CONSTRAINT `fk_purchase_return_item_receipt_item_id` FOREIGN KEY (`receipt_item_id`) REFERENCES `purchase_receipt_item` (`id`),
  CONSTRAINT `fk_purchase_return_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采购退货明细';

-- ---------------------------------------------------------
-- 销售
-- ---------------------------------------------------------
CREATE TABLE `sales_order` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_no` varchar(32) NOT NULL COMMENT '订单号',
  `quote_no` varchar(32) NULL COMMENT '来源报价单号(可选)',
  `customer_id` bigint unsigned NOT NULL COMMENT '客户',
  `order_date` date NOT NULL COMMENT '下单日期',
  `delivery_date` date NULL COMMENT '要求交期',
  `salesman_id` bigint unsigned NULL COMMENT '业务员',
  `warehouse_id` bigint unsigned NULL COMMENT '发货仓库(审核时按此仓预留库存)',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '含税总额',
  `tax_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '税额',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核 3部分发货 4已完成 5已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sales_order_order_no` (`order_no`),
  CONSTRAINT `fk_sales_order_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`),
  CONSTRAINT `fk_sales_order_salesman_id` FOREIGN KEY (`salesman_id`) REFERENCES `sys_user` (`id`),
  CONSTRAINT `fk_sales_order_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售订单';

CREATE TABLE `sales_order_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_id` bigint unsigned NOT NULL COMMENT '订单',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '订购数量(基本单位)',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单价',
  `discount_rate` decimal(5,4) NOT NULL DEFAULT 1.0000 COMMENT '折扣率',
  `tax_rate` decimal(5,2) NOT NULL DEFAULT 0.00 COMMENT '税率%',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  `locked_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '已锁定库存',
  `shipped_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '已发数量',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_sales_order_item_order_id` FOREIGN KEY (`order_id`) REFERENCES `sales_order` (`id`),
  CONSTRAINT `fk_sales_order_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售订单明细';

CREATE TABLE `sales_delivery` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `delivery_no` varchar(32) NOT NULL COMMENT '出库单号',
  `order_id` bigint unsigned NULL COMMENT '来源订单',
  `customer_id` bigint unsigned NOT NULL COMMENT '客户',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '出库仓库',
  `delivery_date` date NOT NULL COMMENT '出库日期',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '销售金额',
  `total_cost` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '成本金额',
  `logistics_no` varchar(50) NULL COMMENT '物流单号',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核(已出库) 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sales_delivery_delivery_no` (`delivery_no`),
  CONSTRAINT `fk_sales_delivery_order_id` FOREIGN KEY (`order_id`) REFERENCES `sales_order` (`id`),
  CONSTRAINT `fk_sales_delivery_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`),
  CONSTRAINT `fk_sales_delivery_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售出库单';

CREATE TABLE `sales_delivery_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `delivery_id` bigint unsigned NOT NULL COMMENT '出库单',
  `order_item_id` bigint unsigned NULL COMMENT '订单明细',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '出库数量',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '销售单价',
  `cost_price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '成本单价',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_sales_delivery_item_delivery_id` FOREIGN KEY (`delivery_id`) REFERENCES `sales_delivery` (`id`),
  CONSTRAINT `fk_sales_delivery_item_order_item_id` FOREIGN KEY (`order_item_id`) REFERENCES `sales_order_item` (`id`),
  CONSTRAINT `fk_sales_delivery_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售出库明细';

CREATE TABLE `sales_return` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `return_no` varchar(32) NOT NULL COMMENT '退货单号',
  `delivery_id` bigint unsigned NULL COMMENT '原出库单',
  `customer_id` bigint unsigned NOT NULL COMMENT '客户',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '入库仓库',
  `return_date` date NOT NULL COMMENT '退货日期',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '退货金额',
  `reason` varchar(255) NULL COMMENT '退货原因',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核(已入库) 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sales_return_return_no` (`return_no`),
  CONSTRAINT `fk_sales_return_delivery_id` FOREIGN KEY (`delivery_id`) REFERENCES `sales_delivery` (`id`),
  CONSTRAINT `fk_sales_return_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`),
  CONSTRAINT `fk_sales_return_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售退货单';

CREATE TABLE `sales_return_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `return_id` bigint unsigned NOT NULL COMMENT '退货单',
  `delivery_item_id` bigint unsigned NULL COMMENT '原出库明细',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '退货数量',
  `price` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单价',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  `resellable` tinyint NOT NULL DEFAULT 1 COMMENT '是否可再售 1是 0转报损',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_sales_return_item_return_id` FOREIGN KEY (`return_id`) REFERENCES `sales_return` (`id`),
  CONSTRAINT `fk_sales_return_item_delivery_item_id` FOREIGN KEY (`delivery_item_id`) REFERENCES `sales_delivery_item` (`id`),
  CONSTRAINT `fk_sales_return_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='销售退货明细';

-- ---------------------------------------------------------
-- 库存
-- ---------------------------------------------------------
CREATE TABLE `stock_balance` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '仓库',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NOT NULL DEFAULT '' COMMENT '批次号(无批次为空串)',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '现存数量',
  `locked_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '已锁定数量',
  `in_transit_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '在途数量',
  `avg_cost` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '加权平均成本',
  `expire_date` date NULL COMMENT '到期日',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_stock_wh_prod_batch` (`warehouse_id`, `product_id`, `batch_no`),
  CONSTRAINT `fk_stock_balance_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`),
  CONSTRAINT `fk_stock_balance_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='库存余额';

CREATE TABLE `stock_ledger` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '仓库',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NOT NULL DEFAULT '' COMMENT '批次号',
  `biz_type` varchar(30) NOT NULL COMMENT '业务类型 PURCHASE_IN/PURCHASE_RETURN/SALES_OUT/SALES_RETURN/TRANSFER_OUT/TRANSFER_IN/CHECK_ADJ/LOSS/GAIN',
  `biz_id` bigint unsigned NOT NULL COMMENT '来源单据ID',
  `biz_no` varchar(32) NOT NULL COMMENT '来源单据号',
  `direction` tinyint NOT NULL COMMENT '方向 1入库 -1出库',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '变动数量',
  `unit_cost` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单位成本',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '变动金额',
  `balance_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '变动后结存',
  `biz_time` datetime NOT NULL COMMENT '业务时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_ledger_prod_wh_time` (`product_id`, `warehouse_id`, `biz_time`),
  KEY `idx_ledger_biz` (`biz_type`, `biz_id`),
  CONSTRAINT `fk_stock_ledger_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`),
  CONSTRAINT `fk_stock_ledger_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='库存流水';

CREATE TABLE `stock_transfer` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `transfer_no` varchar(32) NOT NULL COMMENT '调拨单号',
  `from_warehouse_id` bigint unsigned NOT NULL COMMENT '调出仓库',
  `to_warehouse_id` bigint unsigned NOT NULL COMMENT '调入仓库',
  `transfer_date` date NOT NULL COMMENT '调拨日期',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已调出(在途) 3已调入 4已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_stock_transfer_transfer_no` (`transfer_no`),
  CONSTRAINT `fk_stock_transfer_from_warehouse_id` FOREIGN KEY (`from_warehouse_id`) REFERENCES `warehouse` (`id`),
  CONSTRAINT `fk_stock_transfer_to_warehouse_id` FOREIGN KEY (`to_warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='调拨单';

CREATE TABLE `stock_transfer_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `transfer_id` bigint unsigned NOT NULL COMMENT '调拨单',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '调拨数量',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_stock_transfer_item_transfer_id` FOREIGN KEY (`transfer_id`) REFERENCES `stock_transfer` (`id`),
  CONSTRAINT `fk_stock_transfer_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='调拨明细';

CREATE TABLE `stock_check` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `check_no` varchar(32) NOT NULL COMMENT '盘点单号',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '盘点仓库',
  `check_date` date NOT NULL COMMENT '盘点日期',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0盘点中 1待审核 2已审核(已调账) 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_stock_check_check_no` (`check_no`),
  CONSTRAINT `fk_stock_check_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='盘点单';

CREATE TABLE `stock_check_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `check_id` bigint unsigned NOT NULL COMMENT '盘点单',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `book_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '账面数量',
  `actual_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '实盘数量',
  `diff_qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '差异数量',
  `unit_cost` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单位成本',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_stock_check_item_check_id` FOREIGN KEY (`check_id`) REFERENCES `stock_check` (`id`),
  CONSTRAINT `fk_stock_check_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='盘点明细';

CREATE TABLE `stock_adjust` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `adjust_no` varchar(32) NOT NULL COMMENT '单号',
  `warehouse_id` bigint unsigned NOT NULL COMMENT '仓库',
  `adjust_type` tinyint NOT NULL DEFAULT 1 COMMENT '类型 1报损 2报溢',
  `check_id` bigint unsigned NULL COMMENT '来源盘点单',
  `reason` varchar(255) NULL COMMENT '原因',
  `total_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_stock_adjust_adjust_no` (`adjust_no`),
  CONSTRAINT `fk_stock_adjust_warehouse_id` FOREIGN KEY (`warehouse_id`) REFERENCES `warehouse` (`id`),
  CONSTRAINT `fk_stock_adjust_check_id` FOREIGN KEY (`check_id`) REFERENCES `stock_check` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='报损报溢单';

CREATE TABLE `stock_adjust_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `adjust_id` bigint unsigned NOT NULL COMMENT '报损报溢单',
  `product_id` bigint unsigned NOT NULL COMMENT '商品',
  `batch_no` varchar(50) NULL COMMENT '批次号',
  `qty` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '数量',
  `unit_cost` decimal(18,4) NOT NULL DEFAULT 0.0000 COMMENT '单位成本',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_stock_adjust_item_adjust_id` FOREIGN KEY (`adjust_id`) REFERENCES `stock_adjust` (`id`),
  CONSTRAINT `fk_stock_adjust_item_product_id` FOREIGN KEY (`product_id`) REFERENCES `product` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='报损报溢明细';

-- ---------------------------------------------------------
-- 财务
-- ---------------------------------------------------------
CREATE TABLE `payable` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `supplier_id` bigint unsigned NOT NULL COMMENT '供应商',
  `source_type` varchar(30) NOT NULL COMMENT '来源类型 PURCHASE_RECEIPT/PURCHASE_RETURN',
  `source_id` bigint unsigned NOT NULL COMMENT '来源单据ID',
  `source_no` varchar(32) NOT NULL COMMENT '来源单据号',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '应付金额(退货为负)',
  `paid_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '已付金额',
  `due_date` date NULL COMMENT '到期日',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0未付 1部分 2已清',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_payable_supplier` (`supplier_id`, `status`),
  CONSTRAINT `fk_payable_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='应付账款';

CREATE TABLE `receivable` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `customer_id` bigint unsigned NOT NULL COMMENT '客户',
  `source_type` varchar(30) NOT NULL COMMENT '来源类型 SALES_DELIVERY/SALES_RETURN',
  `source_id` bigint unsigned NOT NULL COMMENT '来源单据ID',
  `source_no` varchar(32) NOT NULL COMMENT '来源单据号',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '应收金额(退货为负)',
  `received_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '已收金额',
  `due_date` date NULL COMMENT '到期日',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0未收 1部分 2已清',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_receivable_customer` (`customer_id`, `status`),
  CONSTRAINT `fk_receivable_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='应收账款';

CREATE TABLE `payment` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `payment_no` varchar(32) NOT NULL COMMENT '单号',
  `direction` tinyint NOT NULL DEFAULT 1 COMMENT '方向 1收款 2付款',
  `customer_id` bigint unsigned NULL COMMENT '客户(收款时)',
  `supplier_id` bigint unsigned NULL COMMENT '供应商(付款时)',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '金额',
  `method` varchar(20) NOT NULL COMMENT '结算方式 现金/转账/微信/支付宝/承兑',
  `pay_date` date NOT NULL COMMENT '收付款日期',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0草稿 1待审核 2已审核 3已作废',
  `remark` varchar(255) NULL COMMENT '备注',
  `created_by` bigint unsigned NULL COMMENT '制单人ID',
  `audit_by` bigint unsigned NULL COMMENT '审核人ID',
  `audit_time` datetime NULL COMMENT '审核时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_payment_payment_no` (`payment_no`),
  CONSTRAINT `fk_payment_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`),
  CONSTRAINT `fk_payment_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='收付款单';

CREATE TABLE `settlement` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `payment_id` bigint unsigned NOT NULL COMMENT '收付款单',
  `payable_id` bigint unsigned NULL COMMENT '核销的应付',
  `receivable_id` bigint unsigned NULL COMMENT '核销的应收',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '本次核销金额',
  `settle_date` date NOT NULL COMMENT '核销日期',
  PRIMARY KEY (`id`),
  CONSTRAINT `fk_settlement_payment_id` FOREIGN KEY (`payment_id`) REFERENCES `payment` (`id`),
  CONSTRAINT `fk_settlement_payable_id` FOREIGN KEY (`payable_id`) REFERENCES `payable` (`id`),
  CONSTRAINT `fk_settlement_receivable_id` FOREIGN KEY (`receivable_id`) REFERENCES `receivable` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='核销记录';

CREATE TABLE `invoice` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `invoice_no` varchar(50) NOT NULL COMMENT '发票号',
  `direction` tinyint NOT NULL DEFAULT 1 COMMENT '方向 1销项 2进项',
  `customer_id` bigint unsigned NULL COMMENT '客户(销项)',
  `supplier_id` bigint unsigned NULL COMMENT '供应商(进项)',
  `source_no` varchar(32) NULL COMMENT '关联单据号',
  `amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '价税合计',
  `tax_amount` decimal(18,2) NOT NULL DEFAULT 0.00 COMMENT '税额',
  `invoice_date` date NOT NULL COMMENT '开票日期',
  `status` tinyint NOT NULL DEFAULT 1 COMMENT '状态 1正常 2作废红冲',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_invoice_invoice_no` (`invoice_no`),
  CONSTRAINT `fk_invoice_customer_id` FOREIGN KEY (`customer_id`) REFERENCES `customer` (`id`),
  CONSTRAINT `fk_invoice_supplier_id` FOREIGN KEY (`supplier_id`) REFERENCES `supplier` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='发票';

CREATE TABLE `period_close` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `period` char(7) NOT NULL COMMENT '期间 YYYY-MM',
  `status` tinyint NOT NULL DEFAULT 0 COMMENT '状态 0未结账 1已结账',
  `closed_by` bigint unsigned NULL COMMENT '结账人',
  `closed_at` datetime NULL COMMENT '结账时间',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_period_close_period` (`period`),
  CONSTRAINT `fk_period_close_closed_by` FOREIGN KEY (`closed_by`) REFERENCES `sys_user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='会计期间结账';

-- ---------------------------------------------------------
-- 系统
-- ---------------------------------------------------------
CREATE TABLE `operation_log` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id` bigint unsigned NOT NULL COMMENT '操作人',
  `doc_type` varchar(30) NOT NULL COMMENT '单据类型',
  `doc_id` bigint unsigned NOT NULL COMMENT '单据ID',
  `action` varchar(20) NOT NULL COMMENT '动作 新建/审核/反审/作废/红冲',
  `detail` text NULL COMMENT '详情',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_log_doc` (`doc_type`, `doc_id`),
  CONSTRAINT `fk_operation_log_user_id` FOREIGN KEY (`user_id`) REFERENCES `sys_user` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='操作日志';

SET FOREIGN_KEY_CHECKS = 1;
