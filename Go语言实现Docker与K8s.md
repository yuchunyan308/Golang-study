# Go 能实现哪些 Docker / K8s 相关的东西

Docker 和 Kubernetes 本身就是用 Go 写的,所以 Go 在这个领域有原生优势。下面分三层来看:已经用 Go 实现的现成项目、你自己能用 Go 开发的东西、以及入门路线。

## 一、已经用 Go 实现的核心项目

**容器层(Docker 系)**

| 项目 | 作用 |
|---|---|
| Docker Engine (dockerd) / docker CLI | Docker 守护进程与命令行 |
| containerd | 工业级容器运行时,Docker 和 K8s 都在用 |
| runc | 按 OCI 规范真正创建容器的底层工具 |
| BuildKit | 新一代镜像构建引擎 |
| Docker Compose v2 | 多容器编排,已用 Go 重写 |
| Podman / Buildah / Skopeo | 无守护进程的容器、构建和镜像搬运工具 |
| Harbor / Distribution | 镜像仓库 |

**K8s 本体**

- 控制面:kube-apiserver、kube-scheduler、kube-controller-manager
- 节点组件:kubelet、kube-proxy
- 命令行与部署:kubectl、kubeadm
- 存储与 DNS:etcd(分布式键值存储)、CoreDNS

**K8s 生态**

- 包管理与配置:Helm、Kustomize
- 本地集群:minikube、kind、k3s(轻量发行版)
- GitOps 与 CI/CD:Argo CD、Flux、Tekton
- 网络:Cilium(配合 eBPF)、Calico、Flannel、CNI 插件集
- 网关与服务网格:Traefik、Istio / Linkerd 的控制面
- 监控:Prometheus、Grafana Loki
- 其他:cert-manager、Velero(备份)、KEDA(事件驱动扩缩容)、Knative(Serverless)、OPA Gatekeeper(策略)、Rancher

## 二、你可以用 Go 自己开发的东西

### 1. 用代码操控 Docker(Docker SDK)
可以通过 `github.com/docker/docker/client` 实现:
- 拉取镜像、创建/启动/停止/删除容器
- 读取容器日志、`exec` 进容器执行命令
- 监听 Docker 事件(容器启停告警)
- 构建镜像、管理网络和数据卷

```go
cli, _ := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
containers, _ := cli.ContainerList(ctx, container.ListOptions{})
for _, c := range containers {
    fmt.Println(c.ID[:12], c.Image, c.Status)
}
```

典型应用有:自建容器管理面板(类似 Portainer)、自动部署工具、容器巡检/清理脚本、测试里临时拉起数据库(testcontainers-go)。

### 2. 自己写一个迷你容器运行时
Go 能直接调用 Linux 系统调用,所以可以手写"mini-docker":
- 用 `Cloneflags`(`CLONE_NEWPID`、`CLONE_NEWNS`、`CLONE_NEWUTS`、`CLONE_NEWNET` 等)做 namespace 隔离
- 用 cgroups 限制 CPU / 内存
- 用 `chroot` / `pivot_root` 切换根文件系统
- 实现 `run`、`ps`、`exec`、`logs` 等命令

这是理解 Docker 原理的最好练习,网上有不少"containers from scratch"系列教程。

### 3. 镜像与仓库相关工具
- 用 `go-containerregistry` 读写镜像、做镜像同步/搬运(参考 crane、ko)
- 自建轻量镜像仓库或仓库代理/缓存
- 镜像扫描、镜像瘦身分析、批量打标签工具

### 4. 用 client-go 操作 K8s
`client-go` 是官方客户端库,可以:
- 增删改查 Pod、Deployment、Service、ConfigMap 等一切资源
- 用 **Informer / Watch** 机制监听资源变化
- 在集群内(InCluster)或集群外(kubeconfig)运行

```go
config, _ := clientcmd.BuildConfigFromFlags("", kubeconfigPath)
clientset, _ := kubernetes.NewForConfig(config)
pods, _ := clientset.CoreV1().Pods("default").List(ctx, metav1.ListOptions{})
for _, p := range pods.Items {
    fmt.Println(p.Name, p.Status.Phase)
}
```

### 5. Operator / Controller(最有价值的方向)
用 kubebuilder、Operator SDK 和 controller-runtime 定义 **CRD(自定义资源)** 并编写控制器,把运维知识代码化,例如:
- 数据库 Operator(自动建主从、备份、故障切换)
- 中间件 Operator(Redis、Kafka、MySQL)
- 应用发布 Operator(灰度、蓝绿、定时任务编排)

### 6. 扩展 K8s 自身
- **Admission Webhook**:创建资源时校验或自动修改(强制打标签、注入 sidecar、拒绝 `latest` 镜像)
- **自定义调度器 / Scheduler Framework 插件**:按自己的规则调度 Pod(GPU、拓扑、成本)
- **Aggregated API Server**:扩展自己的 API
- **CNI 插件**:自定义容器网络
- **CSI 驱动**:对接自家存储
- **CRI 实现**:自定义运行时接口
- **Device Plugin**:向 K8s 暴露 GPU、FPGA、串口等特殊硬件

### 7. 命令行与运维工具
- 用 cobra 写 kubectl 插件(通过 krew 分发)
- 集群巡检、资源浪费分析、证书到期检查、批量重启/清理
- 多集群管理工具、日志聚合查看器

### 8. 监控与可观测性
- 用 `prometheus/client_golang` 写自定义 exporter(把业务指标、设备数据暴露给 Prometheus)
- 日志采集器、事件告警转发(K8s Event → 钉钉/飞书/邮件)
- 链路追踪埋点(OpenTelemetry Go SDK)

### 9. 网关与流量组件
- Ingress Controller、API 网关、反向代理
- Service Mesh 控制面或数据面扩展
- 自定义负载均衡与限流组件

### 10. 云原生应用本身
- 微服务、HTTP/gRPC 服务,静态编译(`CGO_ENABLED=0`)后可放进 `scratch` / `distroless` 镜像,体积常常只有 10~20MB
- 实现健康检查(`/healthz`)、优雅退出(处理 `SIGTERM`)、读取 ConfigMap / Secret
- 作为 Sidecar、Init Container、CronJob 任务

## 三、为什么 Go 特别适合

- **单文件静态二进制**:没有运行时依赖,镜像极小,启动快
- **并发模型好**:goroutine + channel 天然适合处理大量 watch、连接和事件
- **跨平台交叉编译**:一条命令编出 Linux / ARM 版本
- **官方库全**:Docker SDK、client-go、controller-runtime 都是一等公民
- **生态一致**:读源码、抄最佳实践都很方便,因为核心项目全是 Go

## 四、建议的练习路线

1. 用 Docker SDK 写一个"列出并重启容器"的小工具
2. 用 client-go 写一个"列出所有 Pod 并监听变化"的程序
3. 写一个简单的 mini-docker(namespace + cgroups + chroot)
4. 写一个自定义 Prometheus exporter 并部署进 K8s
5. 用 kubebuilder 写第一个 Operator(比如"自动管理 Nginx 副本")
6. 写一个 Admission Webhook,拒绝使用 `latest` 标签的镜像
