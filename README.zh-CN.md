<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="Axern — 面向 AI agent 的自托管执行平台：Environment → Run → Allocation → runsc sandbox">
</p>

<p align="center">
  <a href="https://github.com/cofy-x/axern/actions/workflows/ci.yml"><img src="https://github.com/cofy-x/axern/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="许可证：Apache-2.0"></a>
</p>

<p align="center">
  <a href="https://axern.cofy-x.space/zh-cn/">文档</a> ·
  <a href="https://axern.cofy-x.space/zh-cn/getting-started/">快速开始</a> ·
  <a href="https://axern.cofy-x.space/zh-cn/sdk/">SDK</a> ·
  <a href="./README.md">English</a>
</p>

Axern 是一个开源的自托管执行平台。你可以通过 CLI 或 Go、Python、TypeScript SDK 启动 Run、查看进程和文件并取回结果。Linux 节点使用 gVisor（`runsc`）隔离任务。

> **项目状态：** Axern 处于 pre-1.0 阶段。Ubuntu 24.04 的[原生预览包](./deploy/standalone/INSTALL.md#published-native-previews)包含 CLI、服务、gVisor 和 systemd 安装程序。持久 Workspace 需要启用项目配额的独立 XFS 挂载。[冷升级流程](./deploy/standalone/INSTALL.md#qualify-an-experimental-archive-transition)列出了已验收的 amd64 预览版本组合。运维人员也可以在排空任务、隔离旧主机后[从冷备恢复到替换主机](./deploy/standalone/INSTALL.md#qualify-a-replacement-node)。Docker Compose 用于本地开发。Allocation 本地文件随执行清理，封存输出在清理开始 15 分钟后过期。
>
> 本文档为中文译文，内容以 [英文版](./README.md) 为准。

## 执行与文件

[Environment](./docs/product/domain-model.md#environment) 定义 Run 的执行输入。每个 Run 都有独立的 Allocation，SDK 通过 Sandbox 访问这次执行。即使使用同一批文件，新的 Run 也会获得新的 Allocation。

| 需求 | 当前用法 |
| --- | --- |
| 共用工具或只读输入 | 使用 OCI 镜像或额外挂载的只读镜像。 |
| 仅供本次执行使用的文件 | 写入 Allocation 的私有文件系统。需要导出的文件须在启动前声明，并在过期前下载。 |
| 跨 Run 继续编辑文件 | 在绑定的 Node 上挂载实验性 [Workspace](./docs/architecture/storage-architecture.md#managed-workspaces)。上一次挂载释放后，新写入者才能接手。 |

[Agent 工作负载镜像](./images/agents/README.md)复用基础系统和开发工具链，再分别加入官方 Claude Code 或 Codex 程序。通过 `make agent-images` 在本地构建；模型凭据、提供方选择、任务和会话策略由调用方在运行时配置。

<p align="center">
  <img src="./apps/docs/public/terminal/axern.svg" width="760" alt="当前 axern CLI 命令：原生服务、开发、Workspace 和执行">
</p>

## 快速开始

Linux 单机 serving 按[安装指南](./deploy/standalone/INSTALL.md)下载、验签并安装原生预览包，通过 `axern server start`、`status`、`logs` 和 `stop` 管理。API Context 选择远程执行服务，不改变 `server` 管理的当前主机。

CLI、服务和 SDK 必须来自同一个配套 Release 或源码版本。Linux 或 macOS Linux VM 中的源码开发需要 Go 1.27.4、Make 和 Docker Compose v2：

```bash
make quickstart-source
make axern-cli-build
./bin/axern context list
```

`quickstart-source` 构建当前服务镜像并验证 Compose 开发栈。打包的 Compose 生命周期命令为 `axern dev up|status|logs|down`，与原生 serving 分开，并保留已有机器本地数据和 Context 身份；发布版开发 bundle 需要对应的已发布服务镜像。详见 [CLI 契约](./apps/cli/README.md)。

[Workspace 指南](./apps/docs/src/content/docs/zh-cn/guides/workspaces.md)说明如何在新 Run 中继续使用保留文件。不选择 Workspace 时仍可使用临时执行。Agent 程序、任务和会话恢复由上层调用方负责。

合并前在本地运行 `make verify-changed` 和受影响的 Linux 检查。大范围变更用 `make verify-full`，发行候选用 `make verify-release`。GitHub CI 和完整回归可按需手动运行，详见[验证层级](./docs/verification/local-full-verification.md)。

## 可以构建什么

- **Agent 沙箱：** 在 runsc 隔离边界后执行 agent 生成的代码，同时保留进程、文件、终端和输出 API。
- **并行 Agent 任务：** 通过独立 Run 执行编码、研究、评测或数据处理任务，并显式记录输入、输出和生命周期证据。
- **SDK 驱动执行：** 通过正式发布的 SDK 创建 Run、操作其 Allocation、封存有限的声明输出、将成功执行后的可写 rootfs 发布为可复用 Environment，并使用公共资源身份恢复查询。

## 架构

```mermaid
flowchart LR
    Client["CLI 与 SDK 客户端"] --> Gateway["gatewayd\n公共控制与数据边缘"]
    Gateway --> Control["controld\n持久化意图与放置"]
    Gateway --> Tunnel["tunneld\n反向 TCP 中继"]
    Gateway --> Node["axnoded\n沙箱执行"]
    Control --> Node
    Node --> Egress["egressd\n可信出站策略执行"]
    Node --> Image["imagemgr\nOCI 镜像挂载"]
    Node --> Runtime["runsc 沙箱"]
```

`gatewayd` 是公共控制流量和 Allocation 范围数据面流量的统一外部网关；`controld` 和 PostgreSQL 保持产品状态权威，节点服务负责宿主机本地执行、镜像、网络和 Allocation 私有的临时可写存储。Run 可以声明有限的文件或 tar 归档，由节点在 runtime 清理前封存；调用方必须在返回的输出过期时间前下载并持久发布这些字节，该截止时间为清理开始 15 分钟后。成功的有限 Run 还可以独立地把完整可写 rootfs 发布为内容寻址 OCI 镜像和普通可复用 Environment。两条路径都不会创建持久 Workspace 或通用对象存储。详细契约见[存储架构](./docs/architecture/storage-architecture.md)、[运行时架构](./docs/architecture/runtime-architecture.md)和[资源模型](./docs/architecture/resource-model.md)。

公共客户端提供 Go、Python 和 TypeScript 版本，位于 [`sdk/`](./sdk/README.md)。共享的传输契约定义在 [`sdk/proto`](./sdk/proto/README.md)。

## Kubernetes 安装

按照 [Kubernetes 安装指南](./apps/docs/src/content/docs/zh-cn/getting-started/kubernetes.md) 初始化签发材料、提供经过验证的节点内存预留值、绑定明确的 Node 身份、安装控制面，并在节点准入后等待运行时就绪。SSH 是可选能力，使用 Principal Credential。不要用裸 Helm install 跳过身份和准入步骤。

每个 Axern Release 都应视为配套的 CLI、SDK、Chart 和运行时版本。升级前请阅读对应的[发布说明](./docs/releases/)，并仅在发布完成后使用正式产物；源码版本号不代表产物已经可用。终端录制展示当前源码的 CLI 帮助，不是已部署工作负载或性能测量。

## 部署

- [Linux 原生安装](./deploy/standalone/INSTALL.md)提供实验性的单机 systemd 部署路径；[运行时包说明](./deploy/standalone/README.md)记录构建和验收边界。
- [Docker Compose 和 kind](./deploy/local/README.md) 是仓库自持的本地基准环境。
- [Axern Helm chart](./deploy/helm/axern/README.md) 是云中立的，接受运维方自持的镜像仓库、证书、存储类和密钥。
- 云厂商账号准备、集群创建、凭据和区域发布自动化有意放在本仓库之外。

Axern 不声称默认的本地或示例部署对不可信多租户环境是安全的。生产使用前请审阅认证、TLS、网络策略、运行时隔离、镜像信任、密钥存储、资源限制和持久存储。报告漏洞请遵循 [SECURITY.md](./SECURITY.md)。

## 参与贡献

欢迎贡献。请阅读 [CONTRIBUTING.md](./CONTRIBUTING.md)，遵循[行为准则](./CODE_OF_CONDUCT.md)，并在[开发者来源证书（DCO）](./DCO)下签署每个 commit。项目决策遵循[治理模型](./GOVERNANCE.md)。

## 许可证

Copyright 2026 cofy-x.

基于 [Apache License, Version 2.0](./LICENSE) 授权。
