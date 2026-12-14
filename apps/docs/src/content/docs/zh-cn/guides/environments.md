---
title: 环境、命名空间与配额
description: 复用不可变环境，按命名空间组织工作负载，并查看配额与准入信号。
---

Environment 是不可变、可复用的执行源：解析好的 OCI 镜像引用，Run 和 Sandbox 可以共享它而不必重复解析镜像。命名空间组织资源，配额限制各命名空间可准入的用量。

镜像封装开发工具和 Agent 程序。仓库的 [Agent 工作负载镜像](https://github.com/cofy-x/axern/tree/main/images/agents)共享 Go/Node/Python 工具链，并分别派生 Claude Code 和 Codex 层。项目文件、任务、模型配置和凭据由调用方在运行时提供。

## 创建和复用 Environment

```bash
axern environment create --image-ref docker.io/library/python:3.12-slim
axern environment list
axern environment get <environment-id>
axern environment delete <environment-id>
```

环境必须提供一个明确的 `--image-ref`。私有仓库使用按 ID 引用的已存凭据：

```bash
axern environment create \
  --image-ref registry.example.com/team/base:1.0 \
  --registry-credential-id <secret-id>
```

环境是不可变的——镜像变更意味着创建新环境。Run 准入时会把规范化 source 与已解析运行时输入冻结到 Run。删除可复用 Environment 会将其从后续查询和准入中物理移除，但不会改变或破坏已经准入的 Run。

把环境 ID 传给任意工作负载，避免重复解析 source：

```bash
axern run --environment <environment-id> -- python -c 'print("ok")'
```

SDK 构造 Sandbox 时接受同样的 `environment_id` source，避免为每个评测样本重复解析同一 source。

## 命名空间

命名空间隔离资源并限定角色绑定范围：

```bash
axern namespace list
axern namespace create team-a
axern namespace get team-a
axern namespace delete team-a
```

工作负载命令默认使用 `default` 命名空间，可用 `--namespace` 指定。删除命名空间前，所有 Run 都必须到达终态，所有 Allocation 都要完成释放。还需撤销角色绑定，并删除保留的 Workspace、Environment 和 Secret。命名空间内的访问遵循 [身份与命名空间访问](/zh-cn/guides/authorization/)中的角色模型。

## 配额与准入

命名空间配额涵盖 CPU、内存、临时存储，以及 [Workspace](/zh-cn/guides/workspaces/) 保留的字节数和 inode 数。可以用以下命令查看剩余容量和近期准入失败记录。

```bash
axern quota get --namespace default
axern quota events --namespace default
```

`quota get` 报告配置的配额、当前用量和准入信号；`quota events` 列出最近的准入决策。平台工具用 `quota list --pressure` 找出受限的命名空间，用 `quota set`/`quota unset` 调整配置的限额。

底层的 request/limit 模型、准入阶段和诊断码见 [运行时与资源](/zh-cn/architecture/resources/)，以及仓库的 [资源模型](https://github.com/cofy-x/axern/blob/main/docs/architecture/resource-model.md)。
