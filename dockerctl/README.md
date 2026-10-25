# dockerctl —— 用 Docker SDK 列出并重启容器

一个只依赖官方 Docker SDK（`github.com/docker/docker`）的 Go 命令行小工具：

- `list`：列出容器（默认只列运行中，`-a` 含已停止，可按名称/镜像/状态过滤）
- `restart`：按名称 / ID / ID 前缀重启，或按关键字批量重启，或交互式编号选择
- 重启后会轮询确认容器重新进入 `running` 状态，失败时退出码非 0

## 环境要求

- Go 1.22+
- 本机能访问 Docker（Linux 需有 `/var/run/docker.sock` 权限，或设置 `DOCKER_HOST`）
- **首次运行需要联网**下载依赖（`go mod tidy` 会生成 `go.sum`）

## 快速开始

```bash
cd dockerctl
./run.sh                 # 等价于 list（Windows 用 run.bat）
./run.sh list -a         # 含已停止的容器
./run.sh restart web     # 重启名为 web 的容器
```

或者手动：

```bash
go mod tidy
go run . list
go build -o dockerctl .
./dockerctl restart web db
```

## 用法

```
dockerctl [list] [-a] [-f text] [-s state]
dockerctl restart [flags] [container ...]
dockerctl info
```

| 命令 | 说明 |
|---|---|
| `dockerctl` / `dockerctl list` | 列出运行中的容器 |
| `dockerctl list -a -f nginx` | 所有名称或镜像含 `nginx` 的容器 |
| `dockerctl list -s exited` | 仅已退出的容器 |
| `dockerctl restart web db` | 重启两个容器（名称、完整 ID 或唯一 ID 前缀都行） |
| `dockerctl restart web -t 3` | 停止等待 3 秒后再强杀（flag 可放在任意位置） |
| `dockerctl restart -m api -y` | 重启所有名称/镜像含 `api` 的运行中容器，不再确认 |
| `dockerctl restart -m api -a` | 同上，但包含已停止的 |
| `dockerctl restart -i` | 显示编号列表，输入 `1,3-4` 或 `all` 选择 |
| `dockerctl restart web db -n` | 只预览（dry-run），不执行 |
| `dockerctl info` | 显示 Docker 守护进程版本，检查连通性 |

安全设计：

- 任何一个指定的容器解析失败（不存在 / 前缀有歧义）→ **整体中止，一个都不重启**
- 一次重启多个容器时默认询问确认（`-y` 跳过）
- Ctrl+C 会在当前容器处理完后停止，不再重启后面的
- 退出码：`0` 成功，`1` 有失败，`2` 参数错误

## 试玩（可选）

```bash
./scripts/demo.sh up              # 起两个 nginx：demo-web1 / demo-web2
./run.sh list -f demo
./run.sh restart -m demo -y
./scripts/demo.sh down            # 清理
```

## 测试

```bash
make test        # go vet + go test，使用假引擎，不需要 Docker
```

## 跨平台编译

```bash
make build-all   # 产物在 dist/（linux amd64/arm64、macOS arm64、windows amd64）
```

## 代码结构

| 文件 | 内容 |
|---|---|
| `engine.go` | 唯一接触 Docker SDK 的地方：`ContainerList` / `ContainerRestart` / `ContainerInspect` |
| `main.go` | 命令行解析、list / restart 流程、确认与结果汇总 |
| `resolve.go` | 容器引用解析（名称/ID/前缀）、编号选择解析 |
| `format.go` | 表格输出、过滤、排序 |
| `main_test.go` | 用假引擎做的单元测试 |

## 常见问题

- **`permission denied ... docker.sock`**：把用户加入 `docker` 组（`sudo usermod -aG docker $USER` 后重新登录），或用 `sudo`。
- **`Cannot connect to the Docker daemon`**：确认 Docker 已启动，或检查 `DOCKER_HOST`。
- **`go mod tidy` 拉依赖失败**：国内网络可先 `go env -w GOPROXY=https://goproxy.cn,direct`。
- **SDK 版本**：`go.mod` 固定为 `v27.5.1+incompatible`。Docker 官方新版（v28+/v29）的 Go 模块路径和类型有变动，升级时需要同步改 `engine.go`。
