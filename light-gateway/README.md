# Light Gateway (Go 轻量级 API 网关)

## 快速启动

### 方式一：本地 Go 运行
```bash
go mod tidy
go run .
```

### 方式二：Docker Compose 部署
```bash
docker compose up -d --build
```

## 动态热更新配置
修改 `config.yaml` 后执行以下任一命令即可零停机更新路由、限流与熔断策略：
```bash
curl -X POST http://localhost:8080/admin/reload
# 或发送 SIGHUP 信号
docker compose kill -s HUP gateway
```

## 运行压力测试
```bash
go run ./loadtest/k6_or_go_bench.go -url http://127.0.0.1:8080/api/v1/public/ping -c 100 -d 10s
```
