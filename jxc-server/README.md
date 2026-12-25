# 进销存管理系统(Go + SQLite + 单文件 HTML)

后端:Go 单二进制,纯 Go SQLite 驱动(无需 CGO、无需安装数据库),内置前端页面,已开启跨域(CORS)。
前端:`web/index.html`,原生 JS 单文件,无任何第三方依赖,已嵌入二进制,也可单独用浏览器打开。

## 快速启动
- Linux / macOS:`./start.sh`
- Windows:双击 `start.bat`
- 然后浏览器访问 http://localhost:8080 ,账号 `admin` / 密码 `admin123`(请登录后修改)

首次启动默认写入一套演示数据(采购、销售、库存、应收应付)。不想要演示数据:`JXC_DEMO=0 ./start.sh`,或直接运行 `dist/` 下的可执行文件(不带 JXC_DEMO)。

## 参数 / 环境变量
| 参数 | 环境变量 | 默认 | 说明 |
|---|---|---|---|
| -addr | JXC_ADDR | :8080 | 监听地址 |
| -db | JXC_DB | data/jxc.db | SQLite 文件(不存在则自动创建并建表) |
| -cors | JXC_CORS | * | 允许跨域来源,逗号分隔 |
| -demo | JXC_DEMO=1 | 关 | 数据库为空时写入演示数据 |

## 前后端分离使用
`web/index.html` 可放在任意静态服务器,或直接双击打开;登录页「服务器设置」里填写后端地址(如 http://192.168.1.10:8080)即可。

## 功能
- 基础资料:商品(批次/保质期、多单位)、分类、单位、供应商、客户、仓库、用户
- 采购:订单 → 入库 → 退货;销售:订单(审核锁库存)→ 发货(按先到期先出自动分批)→ 退货
- 库存:余额、流水、调拨(含在途)、盘点(自动生成报损/报溢)、报损报溢
- 财务:应收/应付自动生成,收付款单核销(自动/手工/撤销)、发票、期末结账与反结账(含账账核对)
- 报表:收发存汇总、销售/采购汇总(含毛利)、账龄、临期批次、工作台看板;列表可导出 CSV
- 单据流程:草稿 → 提交 → 审核(库存、账款、成本仅在审核时生效)/驳回/作废;移动加权平均成本;信用额度与逾期欠款控制

## 接口
统一前缀 `/api`,除 `POST /api/login`、`GET /api/health` 外需 `Authorization: Bearer <token>`。
成功 `{"code":0,"data":...}`,失败 `{"code":N,"message":"..."}` 且 HTTP 状态码一致。
列表支持 `page` `page_size` `q` `status` `date_from` `date_to` 等筛选,返回 `{items,total}`。
单据通用:`GET/POST /api/{purchase-orders|purchase-receipts|purchase-returns|sales-orders|sales-deliveries|sales-returns|stock-transfers|stock-checks|stock-adjusts|payments}`,
`GET/PUT/DELETE /{id}`,`POST /{id}/submit|reject|audit|void`。详见 `tests/api_test.py`(82 项端到端检查)。
运行测试:先用空库启动服务,再 `python3 tests/api_test.py http://127.0.0.1:8080`。

## 从源码编译
需要 Go ≥ 1.24:`CGO_ENABLED=0 go build -ldflags "-s -w" -o jxc .`
(go.mod 中对 golang.org/x/sys 做了 replace 到 GitHub 镜像;如网络可直连 proxy.golang.org 可删除该 replace。)

## 与原设计的差异及局限
- 在数据库设计基础上增加:`sys_user.password_hash`、`sales_order.warehouse_id`(订单审核按仓库锁库存)。
- 金额使用浮点并按分四舍五入,生产环境高精度场景建议改用整数分。
- 密码为加盐迭代 SHA-256,会话保存在内存(重启需重新登录),属演示级安全;无角色/权限控制。
- 建议部署时将 `-cors` 限定为实际前端来源,并置于 HTTPS 反向代理之后。

## 目录
`*.go` 后端源码 · `schema.sql` 建表脚本(内嵌) · `web/index.html` 前端 · `dist/` 各平台可执行文件 · `docs/` 表结构 SQL(MySQL/SQLite) · `tests/` 测试 · `fe/` 前端分片源码及 build.sh
