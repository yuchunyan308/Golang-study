package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Row 是通用的一行数据,字段名即数据库列名(snake_case)。
type Row = map[string]any

// ---------------------------------------------------------------- 错误

type APIError struct {
	Status int
	Msg    string
}

func (e *APIError) Error() string { return e.Msg }

func newErr(status int, f string, a ...any) error { return &APIError{status, fmt.Sprintf(f, a...)} }
func bad(f string, a ...any) error                { return newErr(400, f, a...) }
func conflict(f string, a ...any) error           { return newErr(409, f, a...) }
func notFound(f string, a ...any) error           { return newErr(404, f, a...) }

// mapDBErr 把 SQLite 约束错误转成友好的中文提示。
func mapDBErr(err error) error {
	if err == nil {
		return nil
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return err
	}
	msg := err.Error()
	tail := msg
	if i := strings.LastIndex(msg, "failed: "); i >= 0 {
		tail = msg[i+8:]
	}
	switch {
	case strings.Contains(msg, "UNIQUE constraint failed"):
		return conflict("数据重复:%s 的值已存在", tail)
	case strings.Contains(msg, "FOREIGN KEY constraint failed"):
		return conflict("操作失败:该记录已被其他数据引用,或引用的对象不存在(基础资料请改为停用)")
	case strings.Contains(msg, "NOT NULL constraint failed"):
		return bad("必填字段不能为空:%s", tail)
	}
	return err
}

// ---------------------------------------------------------------- HTTP 输出

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	err = mapDBErr(err)
	var ae *APIError
	if errors.As(err, &ae) {
		writeJSON(w, ae.Status, map[string]any{"code": ae.Status, "message": ae.Msg})
		return
	}
	log.Printf("ERROR: %v", err)
	writeJSON(w, 500, map[string]any{"code": 500, "message": "服务器内部错误: " + err.Error()})
}

// H 是返回数据或错误的处理函数,由 handle 统一包装成 {"code":0,"data":...}。
type H func(w http.ResponseWriter, r *http.Request) (any, error)

func handle(h H) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := h(w, r)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"code": 0, "data": data})
	}
}

func readBody(r *http.Request) (Row, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, 8<<20)
	var m Row
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&m); err != nil {
		if err.Error() == "EOF" {
			return Row{}, nil
		}
		return nil, bad("请求体不是合法的 JSON: %v", err)
	}
	if m == nil {
		m = Row{}
	}
	return m, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, bad("无效的 ID")
	}
	return id, nil
}

// ---------------------------------------------------------------- 值转换

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case bool:
		if x {
			return 1
		}
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return 0
}

func toInt(v any) int64 { return int64(math.Round(num(v))) }

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return fmt.Sprint(v)
}

func blank(v any) bool { return v == nil || str(v) == "" }

func r2(x float64) float64 { return fix(math.Round(x*100) / 100) }
func r4(x float64) float64 { return fix(math.Round(x*10000) / 10000) }
func fix(x float64) float64 {
	if x == 0 {
		return 0 // 去掉 -0
	}
	return x
}

const eps = 0.00005

func today() string  { return time.Now().Format("2006-01-02") }
func nowStr() string { return time.Now().Format("2006-01-02 15:04:05") }

func addDays(date string, days int64) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, int(days)).Format("2006-01-02")
}

// pick 取出 m 中属于 cols 的字段;空串变 NULL,布尔变 0/1。
func pick(m Row, cols []string) Row {
	out := Row{}
	for _, c := range cols {
		v, ok := m[c]
		if !ok {
			continue
		}
		out[c] = normVal(v)
	}
	return out
}

func normVal(v any) any {
	switch x := v.(type) {
	case string:
		x = strings.TrimSpace(x)
		if x == "" {
			return nil
		}
		return x
	case bool:
		if x {
			return int64(1)
		}
		return int64(0)
	}
	return v
}

// reqCheck 校验必填字段,规则形如 "supplier_id:供应商"。
func reqCheck(m Row, rules []string) error {
	for _, r := range rules {
		k, label, _ := strings.Cut(r, ":")
		if label == "" {
			label = k
		}
		if blank(m[k]) {
			return bad("%s不能为空", label)
		}
	}
	return nil
}

func toRows(v any) []Row {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]Row, 0, len(arr))
	for _, x := range arr {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func inInts(v int64, list []int) bool {
	for _, x := range list {
		if int64(x) == v {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- 查询辅助

type Q interface {
	Query(q string, args ...any) (*sql.Rows, error)
	QueryRow(q string, args ...any) *sql.Row
	Exec(q string, args ...any) (sql.Result, error)
}

func queryMaps(q Q, s string, args ...any) ([]Row, error) {
	rows, err := q.Query(s, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	out := []Row{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(Row, len(cols))
		for i, c := range cols {
			v := vals[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			m[c] = v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// queryRow 返回第一行,没有数据时返回 nil。
func queryRow(q Q, s string, args ...any) (Row, error) {
	rs, err := queryMaps(q, s, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func scalarF(q Q, s string, args ...any) float64 {
	var v sql.NullFloat64
	if err := q.QueryRow(s, args...).Scan(&v); err != nil {
		return 0
	}
	return v.Float64
}

func scalarI(q Q, s string, args ...any) int64 { return int64(scalarF(q, s, args...)) }

func scalarS(q Q, s string, args ...any) string {
	var v sql.NullString
	if err := q.QueryRow(s, args...).Scan(&v); err != nil {
		return ""
	}
	return v.String
}

// Where 拼接动态查询条件。
type Where struct {
	sb   strings.Builder
	args []any
}

func (w *Where) And(cond string, args ...any) {
	w.sb.WriteString(" AND " + cond)
	w.args = append(w.args, args...)
}

func (w *Where) Like(q string, cols ...string) {
	q = strings.TrimSpace(q)
	if q == "" || len(cols) == 0 {
		return
	}
	parts := make([]string, len(cols))
	args := make([]any, len(cols))
	for i, c := range cols {
		parts[i] = c + " LIKE ?"
		args[i] = "%" + q + "%"
	}
	w.And("("+strings.Join(parts, " OR ")+")", args...)
}

func (w *Where) SQL() string { return w.sb.String() }

func pageOf(r *http.Request) (page, size int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	size, _ = strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 2000 {
		size = 2000
	}
	return
}

// paged 执行分页查询。base 是不含 WHERE 的 SELECT ... FROM ... JOIN ...。
func paged(q Q, base string, w *Where, order string, r *http.Request) (Row, error) {
	return pagedWith(q, base, nil, w, order, r)
}

// pagedWith 与 paged 相同,但 base 自带参数(例如子查询里的占位符)。
func pagedWith(q Q, base string, baseArgs []any, w *Where, order string, r *http.Request) (Row, error) {
	page, size := pageOf(r)
	all := append(append([]any{}, baseArgs...), w.args...)
	total := scalarI(q, "SELECT COUNT(*) FROM ("+base+" WHERE 1=1"+w.SQL()+")", all...)
	args := append(append([]any{}, all...), size, (page-1)*size)
	items, err := queryMaps(q, base+" WHERE 1=1"+w.SQL()+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, err
	}
	return Row{"items": items, "total": total, "page": page, "page_size": size}, nil
}

// ---------------------------------------------------------------- 事务与上下文

type Ctx struct {
	tx  *sql.Tx
	uid int64
	now string
}

func withTx(uid int64, fn func(c *Ctx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	c := &Ctx{tx: tx, uid: uid, now: nowStr()}
	if err := fn(c); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// nextNo 生成单据号:前缀 + yyyymmdd + "-" + 4 位流水号。必须在写事务内调用。
func nextNo(q Q, table, col, prefix string) (string, error) {
	p := prefix + time.Now().Format("20060102") + "-"
	last := scalarS(q, "SELECT MAX("+col+") FROM "+table+" WHERE "+col+" LIKE ?", p+"%")
	seq := 0
	if last != "" {
		seq, _ = strconv.Atoi(strings.TrimPrefix(last, p))
	}
	return fmt.Sprintf("%s%04d", p, seq+1), nil
}

func logOp(q Q, uid int64, docType string, docID int64, action, detail string) {
	if uid == 0 {
		uid = 1
	}
	_, _ = q.Exec(`INSERT INTO operation_log(user_id, doc_type, doc_id, action, detail) VALUES(?,?,?,?,?)`,
		uid, docType, docID, action, detail)
}

// guardPeriod 禁止在已结账期间内新增、修改、审核单据。
func guardPeriod(q Q, date string) error {
	if len(date) < 7 {
		return nil
	}
	p := date[:7]
	if scalarI(q, "SELECT COUNT(*) FROM period_close WHERE period=? AND status=1", p) > 0 {
		return conflict("会计期间 %s 已结账,不能再操作该期间的单据(如需修改请先反结账)", p)
	}
	return nil
}
