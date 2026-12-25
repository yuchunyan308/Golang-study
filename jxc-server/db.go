package main

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

//go:embed schema.sql
var schemaSQL string

var db *sql.DB

func sqliteDSN(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	abs = filepath.ToSlash(abs)
	esc := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23", " ", "%20")
	prefix := "file:"
	if runtime.GOOS == "windows" {
		prefix = "file:///"
	}
	return prefix + esc.Replace(abs) +
		"?_pragma=busy_timeout(15000)&_pragma=journal_mode(wal)&_pragma=foreign_keys(1)&_pragma=synchronous(normal)&_txlock=immediate"
}

// openDB 打开(必要时创建)数据库并初始化表结构,返回是否为全新库。
func openDB(path string) (fresh bool, err error) {
	if dir := filepath.Dir(path); dir != "." {
		if err = os.MkdirAll(dir, 0o755); err != nil {
			return
		}
	}
	db, err = sql.Open("sqlite3", sqliteDSN(path))
	if err != nil {
		return
	}
	db.SetMaxOpenConns(8)
	if err = db.Ping(); err != nil {
		return
	}
	var n int
	if err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='sys_user'`).Scan(&n); err != nil {
		return
	}
	if n == 0 {
		fresh = true
		if _, err = db.Exec(schemaSQL); err != nil {
			return fresh, fmt.Errorf("初始化表结构失败: %w", err)
		}
		if err = seedBase(); err != nil {
			return fresh, fmt.Errorf("初始化基础数据失败: %w", err)
		}
	}
	return
}

// seedBase 写入最小的初始数据:管理员、常用单位、默认分类、主仓库。
func seedBase() error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO sys_user(username, real_name, dept, password_hash, status) VALUES('admin','系统管理员','管理部',?,1)`, hashPw("admin123")); err != nil {
		return err
	}
	for _, u := range []string{"个", "件", "箱", "包", "瓶", "套", "千克", "米"} {
		if _, err = tx.Exec(`INSERT INTO unit(name) VALUES(?)`, u); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO product_category(name, sort) VALUES('默认分类', 0)`); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO warehouse(code, name, address, manager_id, status) VALUES('WH01','主仓库','',1,1)`); err != nil {
		return err
	}
	return tx.Commit()
}
