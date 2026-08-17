# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0031`
- 项目名称：陶瓷釉料留样追踪服务
- 项目说明：管理釉料配方版本、生产批次、留样瓶、多温区试烧、复核结论和待办摘要的 Go 服务

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0031:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0031:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0031:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 陶瓷釉料留样追踪服务

本服务提供釉料配方版本、生产批次、留样瓶、试烧记录和放行结论的管理能力，支持标准库 HTTP JSON API 与线程安全内存存储，无需外部依赖。

## 功能概述

- 创建并发布釉料配方版本，支持多配方、多版本管理
- 创建生产批次并关联已发布的配方版本
- 为批次添加多个编码不重复的留样瓶
- 登记多温区试烧记录，校验温区与留样归属
- 提交复核（需全部必需温区均有合格记录）
- 发布放行结论（通过/拒绝）并支持撤回（历史保留）
- 按批次查询完整放行结论历史
- 查询当前各配方有效版本（最新已发布）
- 查询待处理批次摘要（按配方、批次时间、缺失温区）

## 核心业务规则

1. 批次只能引用创建时已发布的配方版本。
2. 试烧记录必须匹配留样瓶所属批次，且温区必须属于该配方版本的必需温区集合。
3. 只有全部必需温区均存在至少一条合格试烧记录后，批次才能提交复核。
4. 配方新版本发布后，旧批次仍引用原版本进行复核，不受新版本影响。
5. 撤回放行结论不会删除历史记录，结论标记为非活跃，批次回到待提交复核状态。
6. 待办摘要包含从已创建到已提交复核的所有未完成批次，按配方名称、批次创建时间和批次 ID 稳定排序，并计算尚未满足的必需温区。

## 环境要求

- Go 1.21+（本仓库 go.mod 语言版本为 go 1.21）
- 容器构建可使用仓库内已有的 `Dockerfile` 或 `benzhi.Dockerfile`，构建脚本为 `build_docker.sh` 和 `build_benzhi_docker.sh`（已在版本控制中，请勿修改）

## 快速开始

```bash
# 运行服务
cd cmd/server && go run .

# 或从项目根目录
go run ./cmd/server
```

默认监听 `:8080`。

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## API 文档

详细接口说明见 [docs/api.md](docs/api.md)。

可直接执行的完整业务链调用见 [docs/examples.md](docs/examples.md)。

## 项目结构

```
.
├── cmd/server/          # HTTP 服务入口
├── internal/domain/     # 领域模型与错误定义
├── internal/store/      # 线程安全内存存储
├── internal/service/    # 业务逻辑与规则校验
├── internal/httpapi/    # HTTP JSON 处理器与 DTO
├── docs/                # 中文接口文档
├── go.mod
└── README.md
```

## 容器说明

仓库内已包含 `Dockerfile`、`benzhi.Dockerfile`、`.dockerignore` 及对应的 `build_docker.sh`、`build_benzhi_docker.sh`。构建支持 `linux/amd64` 与 `linux/arm64`，无需网络即可完成构建（Go 依赖仅标准库）。

```bash
./build_docker.sh hwj-gowork-0031:amd64 linux/amd64
./build_docker.sh hwj-gowork-0031:arm64 linux/arm64
docker run --rm --network none hwj-gowork-0031:amd64 go test ./...
```
