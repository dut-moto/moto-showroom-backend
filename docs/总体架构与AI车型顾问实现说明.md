# 总体架构与 AI 车型顾问实现说明

本文用于项目答辩、代码阅读与模块交接，介绍 MotoShowroom 的系统组成、部署调用关系，以及 AI 车型顾问从提问到返回结果的处理流程。

内容依据 `main` 的 `b288b12fd3ee9c460c66ecc236a805f4843ceb03` 及现有操作手册整理。本文中的流程图是代码职责与部署关系的归纳。

## 1. 项目目标与角色

项目将车型浏览、条件筛选、详情咨询、收藏和活动报名组织为连续的服务流程。游客浏览公开车型和活动；登录用户管理自己的收藏、报名并使用 AI 顾问；运营人员与管理员按权限维护内容、账号及报名信息。

## 2. 整体框架

```mermaid
flowchart LR
    Mini[微信小程序\n原生框架 / TypeScript]
    Browser[运营后台浏览器]
    Entry[1Panel OpenResty\n域名与 TLS 证书]
    Proxy[项目 Nginx\n负载分发与故障切换]
    AppA[Go 实例 A]
    AppB[Go 实例 B]
    DB[(MySQL 8.4\n业务数据与会话)]
    OSS[阿里云私有 OSS\n北京图片存储]
    Model[DeepSeek API]

    Mini -->|HTTPS API| Entry
    Browser -->|HTTPS 页面与 API| Entry
    Entry --> Proxy
    Proxy --> AppA
    Proxy --> AppB
    AppA --> DB
    AppB --> DB
    AppA -->|上传图片 / 生成签名地址| OSS
    AppB -->|上传图片 / 生成签名地址| OSS
    Mini -->|签名 URL 下载图片| OSS
    AppA -->|服务端模型请求| Model
    AppB -->|服务端模型请求| Model

    classDef component fill:#E5F3FC,stroke:#CBD5DF,color:#104F78;
    class Mini,Browser,Entry,Proxy,AppA,AppB,DB,OSS,Model component;
    linkStyle default stroke:#92999E;
```

两个 Go 实例运行同一业务应用，由 Docker Compose 组织。外部 OpenResty 提供 HTTPS，项目 Nginx 接收转发后的 HTTP 请求。管理页面内嵌在 Go 程序中，由 `/admin/` 提供；业务数据通过 GORM 访问 MySQL。

启用 OSS 后，上传接口返回稳定的 `/media/<文件名>` 供业务保存；公开内容接口为托管图片生成临时签名地址，小程序使用完整签名 URL 访问图片。两个 Go 实例通过共享卷中的 `.oss-display-links/` 复用展示图签名。图片对象保存在 OSS，共享卷中的签名缓存保存临时链接。

## 3. 技术分层与职责

| 层次 | 技术 | 主要职责 |
| --- | --- | --- |
| 用户交互 | 原生微信小程序、TypeScript | 页面展示、交互、会话使用与服务调用 |
| 业务服务 | Go、Gin | 路由、身份与权限检查、业务规则和模型请求 |
| 数据访问 | GORM、MySQL | 车型、账号、会话、收藏与报名等结构化数据 |
| 运营管理 | 内嵌 HTML、JavaScript、CSS | 内容维护、活动与报名管理 |
| 部署与资源 | Docker Compose、Nginx、OpenResty、OSS | 服务编排、请求代理、HTTPS 和图片存储访问 |

采用这些技术的设计考虑是让页面交互、业务规则和持久化数据各有明确职责。模型配置和调用位于服务端，客户端通过业务接口获得结果。

## 4. AI 请求的数据契约

登录用户调用 `POST /api/v1/app/advisor/chat`，请求包含以下字段：

| 字段 | 作用 |
| --- | --- |
| `question` | 本轮用户问题 |
| `activeBikeId` | 当前查看或咨询的车型；`0` 表示未指定 |
| `history` | 对话历史，每项包含 `role` 和 `content` |

后端把无效的当前车型 ID 归零。历史只接受 `user` 或 `assistant` 角色，并作为输入数据放入一条用户消息；系统提示词单独传给模型。

## 5. 一次问答的处理流程

```mermaid
flowchart TD
    Question[提交问题、当前车型与对话历史]
    Check[登录校验、输入检查、频率与并发控制]
    Catalog[查询已发布且未删除的车型]
    Prompt[组合问题、历史、当前车型与 catalog]
    Generate[调用 DeepSeek，要求 JSON 输出]
    Validate[检查响应、正文和车型 ID]
    Result[返回 text、bikeIds、activeBikeId]
    Question --> Check --> Catalog --> Prompt --> Generate --> Validate --> Result
```

1. **校验请求。** 问题不能为空，最多 1000 个字符；历史最多 10 条，单条最多 4000 个字符，合计最多 16000 个字符。
2. **读取业务资料。** 从 `bike` 表读取名称、车系、价格和参数，仅选取已发布且未删除的车型。本轮最多 100 款，序列化资料最多 200000 字节。
3. **组织模型输入。** 将资料与问题、历史合并为 JSON 上下文。提示词要求价格从分转换为元、标注平台参考价，并明确说明用户询问但资料缺失的参数。
4. **调用模型。** 使用服务端的 `ADVISOR_ENDPOINT`、`ADVISOR_MODEL`、`ADVISOR_API_KEY`，请求 JSON 对象格式的回答。
5. **检查输出。** 要求上游 HTTP 成功、生成完成、JSON 可解析且正文非空，正文最多 4000 个字符。`bikeIds` 仅保留本轮资料中存在的 ID，去重后最多 3 个；无效的 `activeBikeId` 归零。

返回字段位于统一响应的 `data` 中。小程序可先展示正文，再根据相关 ID 异步加载车型卡片，将咨询结果连接到车型详情。

## 6. 已实现的请求控制与配置

- **模型凭证由后端使用：** 密钥通过运行环境配置，不进入小程序请求参数。
- **用户请求控制：** 每个后端进程内，每用户每分钟最多 6 次尝试，同时处理 1 个请求；频率限制响应带有 `Retry-After: 60`。
- **超时控制：** 顾问处理上下文和上游 HTTP 客户端均设置 25 秒超时。
- **响应读取控制：** 上游响应体最多读取 1 MiB，并检查生成完成状态。
- **独立模型配置：** 小程序顾问使用 `ADVISOR_*`；后台图表解读使用 `ANALYSIS_*`。

## 7. 阅读入口与维护

- [操作手册](MotoShowroom-操作手册.md)：运行配置、OSS 图片链路、接口检查与验收步骤。
- [顾问实现](../internal/api/advisor.go)：输入校验、车型查询、提示词、模型调用和输出清理。
- [顾问测试](../internal/api/advisor_test.go)：模拟模型服务及相关接口测试。
- [OSS 实现](../internal/api/oss.go)：图片上传、签名生成与跨实例链接复用。
- [双实例编排](../compose.proxy.yaml)和[代理配置](../deploy/nginx/motoshowroom.conf)：应用实例、共享卷与请求转发。

当接口字段、限制值、部署入口或图片存储方式变化时，同步更新本文及操作手册。实际运行和测试步骤以操作手册为准。
