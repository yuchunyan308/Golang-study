#!/bin/sh
# 一键启动:自动选择当前系统对应的可执行文件。首次启动写入演示数据(JXC_DEMO=1),不需要可删去。
cd "$(dirname "$0")"
os=$(uname -s | tr 'A-Z' 'a-z'); arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64;; aarch64|arm64) arch=arm64;; esac
bin="dist/jxc-$os-$arch"
[ -x "$bin" ] || { echo "找不到 $bin,请用 go build 自行编译(见 README)"; exit 1; }
export JXC_DEMO=${JXC_DEMO:-1}
exec "$bin" "$@"
