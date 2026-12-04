# MotoShowroom Backend

MotoShowroom 的 Go API。v1.0.1 新增阿里云私有 OSS 图片上传和签名直读。系统支持小程序浏览、账号注册和登录、收藏、活动报名和取消，以及运营后台的内容、车型、活动、权限和图片管理。另提供模拟数据分析、模型解读和 AI 车型顾问接口。技术栈为 Go 1.26、Gin、GORM、MySQL 8.4。

首次使用、小程序联调和完整测试命令见 [MotoShowroom 操作手册](docs/MotoShowroom-操作手册.md)。演示账号与操作流程见手册中的「账号与活动演示」一节。各次功能变更见 [更新日志](CHANGELOG.md)。

## 目录结构

```text
moto-showroom-backend/
├── cmd/
│   └── server/
│       └── main.go                 # 启动 HTTP 服务，加载配置并连接数据库
├── internal/
│   └── api/
│       ├── api.go                  # 注册 API 路由，定义通用响应和分页
│       ├── app_user.go             # 小程序账号注册、登录与会话
│       ├── admin.go                # 后台账号登录、会话与鉴权
│       ├── manage.go               # Banner、资讯、用户和后台账号管理
│       ├── catalog.go              # 首页内容、车型查询与维护
│       ├── favorite.go             # 收藏与取消收藏
│       ├── activity.go             # 活动、报名、取消及名单导出
│       ├── advisor.go              # 小程序 AI 车型顾问
│       ├── analytics.go            # 后台模拟统计与 AI 解读
│       ├── media.go                # 图片校验、上传与本地读取
│       ├── oss.go                  # 私有 OSS 上传与图片签名
│       ├── cos.go                  # 腾讯云 COS 图片存储
│       ├── password.go             # 密码哈希与验证
│       ├── demo.go                 # 补齐演示车型与活动
│       ├── web.go                  # 嵌入后台静态资源并提供 /admin/
│       ├── adminweb/               # 运营后台网页
│       │   ├── index.html          # 页面结构
│       │   ├── app.js              # 管理操作与 API 调用
│       │   └── style.css           # 页面样式
│       ├── advisor_test.go         # AI 顾问接口测试
│       ├── catalog_test.go         # 车型与基础接口测试
│       ├── oss_test.go             # 原图跳转、展示图签名与跨实例缓存测试
│       ├── cos_test.go             # COS 图片存储测试
│       └── features_test.go        # 注册、报名、权限等 MySQL 集成测试
├── db/
│   ├── schema.go                   # 服务启动时补齐旧库结构
│   └── init/                       # 首次初始化 MySQL 数据卷时执行
│       ├── 001_schema.sql          # 基础表和索引
│       ├── 002_demo.sql            # 初始演示数据
│       └── 003_features.sql        # 账号会话、收藏、活动与报名等表
├── deploy/
│   └── nginx/
│       └── motoshowroom.conf        # 本地反向代理和双实例负载均衡
├── docs/
│   ├── MotoShowroom-操作手册.md    # 配置、启动、操作与联调命令
│   ├── MotoShowroom-需求文档-v0.1.md # 项目需求与当前接口契约
│   ├── 图片加载性能对比.md          # 雨云、北京和香港的实测条件及结果
│   ├── benchmarks/                # 雨云与香港对照的逐轮样本
│   └── moto-showroom-roadmap.html  # 版本与开发进度
├── test/
│   └── nginx-failover.sh            # 验证单个 Go 实例停机时的代理可用性
├── .dockerignore                   # Docker 构建上下文范围
├── .env.example                    # 环境变量模板
├── .gitignore                      # Git 忽略规则
├── Dockerfile                      # 构建可运行的 Go 后端镜像
├── compose.yaml                    # 本地 MySQL 容器与数据卷配置
├── compose.proxy.yaml              # Go 双实例和 Nginx 联调配置
├── compose.cloud.yaml              # 云端容器自动重启与 MySQL 版本
├── go.mod                          # Go 模块及依赖版本
├── go.sum                          # Go 依赖校验值
├── CHANGELOG.md                    # 版本变更记录
└── README.md                       # 项目概览与启动指引
```

微信小程序代码位于独立的 `moto-showroom-frontend` 仓库，通过 `/api/v1/app` 调用本仓库的后端。

v1.0 使用共享卷直出托管图片。v1.0.1 增加私有 OSS 图片存储，北京方案在 `feature/oss-images-beijing`，香港备选方案在 `feature/oss-images-hk`。

## 本地启动

需要 Go 1.26 和运行中的 Docker。以下命令从项目根目录执行。

```sh
test -f .env || (umask 077 && cp .env.example .env)
```

编辑 `.env`，替换数据库和管理员密码，确保 `MYSQL_DSN` 中的密码及端口与 Compose 配置一致。首次创建后台管理员时，同时配置用户名和密码。需要拨号联调时填入 `CONTACT_PHONE`。

```sh
docker compose up -d --wait mysql
set -a
source .env
set +a
go run ./cmd/server
```

首次创建数据库卷时会执行 `db/init` 下的建表和演示脚本。演示数据包含两款上架车型、一款草稿、Banner 和新车资讯，图片使用外部占位地址。已有卷会保留数据，启动时配置的管理员用户名已存在时不会覆盖密码。服务默认只监听本机回环地址。真机联调用的 HTTPS 测试域名需单独配置。

```sh
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/api/v1/app/home
curl -fsS 'http://127.0.0.1:8080/api/v1/app/bikes?minPrice=2000000&page=1&pageSize=10'
curl -fsS http://127.0.0.1:8080/api/v1/app/bikes/1
```

要验证 Go 容器和 Nginx 负载均衡，请使用「本地容器化与 Nginx 代理」流程。它通过 `http://127.0.0.1:18081` 提供服务，并使用独立的 MySQL 和图片数据卷。 [操作手册](docs/MotoShowroom-操作手册.md)

## 云端入口

小程序通过 `https://api.mizukiharbor.top/api/v1/app` 调用接口。启用 OSS 后，小程序直接从配置的桶读取带 HTTPS 签名的展示图，原 `/media/` 地址仍可访问。1Panel OpenResty 处理 HTTPS，再将请求转发到宿主机的 `127.0.0.1:18081`。项目 Nginx 将请求分配给两个共享 MySQL 和图片卷的 Go 实例。云端部署、客服配置和公网验收命令见[操作手册](docs/MotoShowroom-操作手册.md)。

## 当前接口

小程序接口前缀是 `/api/v1/app`。后台接口前缀是 `/api/v1/admin`。请求字段、响应、权限和错误码见「7. 当前接口契约」。 [需求文档](docs/MotoShowroom-需求文档-v0.1.md)

| 方法 | 相对路径 | 用途 |
| --- | --- | --- |
| GET | 小程序 `/home` | 返回已发布的 `banners` 和 `news`，可用车型链接以 `bikeId` 返回 |
| GET | 小程序 `/bikes` | 公开车型分页，支持 `keyword`、`series`、`minPrice`、`maxPrice` |
| GET | 小程序 `/bikes/{id}` | 返回已上架车型、参数、图集、客服电话及登录用户的收藏状态 |
| POST | 小程序 `/auth/register` | 用用户名、手机号和密码注册，成功后返回小程序会话 |
| POST | 小程序 `/auth/login`、`/auth/logout` | 用户名与密码登录、撤销小程序会话 |
| POST | 小程序 `/advisor/chat` | 需要登录。接收 `question, activeBikeId, history`，返回 `text, bikeIds, activeBikeId` |
| GET | 小程序 `/me`、`/me/favorites`、`/me/signups` | 个人资料、收藏和报名记录 |
| POST、DELETE | 小程序 `/favorites`、`/favorites/{id}` | 收藏、取消收藏 |
| GET | 小程序 `/activities`、`/activities/{id}` | 公开活动列表、详情及报名状态 |
| POST、DELETE | 小程序 `/activities/{id}/signups` | 使用当前账号的手机号报名，或取消本人报名 |
| POST | 后台 `/auth/login` | 传入 `username`、`password`，返回令牌、过期时间和账号 |
| GET | 后台 `/me` | 获取当前账号及角色 |
| POST | 后台 `/auth/logout` | 撤销当前会话 |
| GET、POST | 后台 `/bikes` | 查询车型或创建车型。列表额外支持 `status` |
| GET、PUT、DELETE | 后台 `/bikes/{id}` | 查看、整体更新或软删除车型 |
| GET、POST | 后台 `/banners`、`/news`、`/activities` | 列表和新增 |
| GET、PUT | 后台 `/banners/{id}`、`/news/{id}`、`/activities/{id}` | 详情和编辑 |
| GET | 后台 `/activities/{id}/signups`、`/activities/{id}/signups/export` | 已确认报名的脱敏名单和管理员 CSV 导出 |
| GET、PUT | 后台 `/users`、`/users/{id}/status` | 管理员查询、禁用和启用小程序用户 |
| GET、POST、PUT | 后台 `/accounts`、`/accounts/{id}`、`/roles` | 管理员查询、创建、编辑后台账号及查看角色 |
| POST | 后台 `/media/images` | 上传表单字段 `file`，返回图片键与 URL |
| GET、POST | 后台 `/analytics/overview`、`/analytics/insights` | 模拟图表、模型解读，接受 `from` 和 `to` |

后台和小程序使用各自的会话。除登录外，后台 API 请求需要 `Authorization: Bearer <token>`。JSON 响应使用 `code`、`message`、`data`。参数错误使用业务码 `1001` 和 HTTP `400`。分页响应包含 `list`、`total`、`page`、`pageSize`，默认页码为 1，每页 10 条，上限为 100 条。价格字段以整数分传输，区间包含端点。CSV 导出返回文件。`GET /media/{name}` 在本地存储模式下返回图片，在 OSS 模式下返回指向临时签名 URL 的 HTTP 302。

注册请求包含 `username`、`phone`、`password`。用户名必填，最多 80 字符，保存前去除首尾空白。手机号校验中国大陆 11 位号码格式，密码须非空。注册返回与登录相同的 `token`、`expiresAt` 和 `user`。用户名已使用时返回 HTTP `409` 和业务码 `1010`。

小程序登录时，账号不存在或密码不正确返回 HTTP `401` 和业务码 `401`。密码验证通过后，如果账号已停用，则返回 HTTP `403`、业务码 `1011`，提示「账号已被停用，请联系管理员」。

报名和取消使用小程序令牌，通过路径中的活动 ID 标识活动。报名成功返回 `signupId`、`activityId`、`createdAt` 和 `status: "confirmed"`。取消后为 `status: "cancelled"`，并记录 `cancelledAt`。尚未重新报名时，重复取消返回原取消结果。「我的报名」还返回 `activityStartAt`，其中已取消的记录可查询。活动名额和后台名单以已确认报名为准。接口示例见「5. 接口检查命令」。 [操作手册](docs/MotoShowroom-操作手册.md)

创建与整体更新使用同一请求结构。封面和图集可以使用外部 HTTPS 地址或上传后返回的图片路径，`PUT` 会在同一事务中替换图集。

```json
{
  "name": "Trail 500",
  "series": "Adventure",
  "price": 3680000,
  "params": {"排量": "471 cc"},
  "cover": "https://placehold.co/1000x600/png?text=MotoShowroom",
  "status": "published",
  "sort": 10,
  "images": [
    {
      "url": "https://placehold.co/1000x600/png?text=Trail+500",
      "type": "detail",
      "sort": 10
    }
  ]
}
```

发布状态为 `draft`、`published` 或 `offline`。发布后小程序下一次查询即可读取车型。下架或删除后，公开车型详情返回 404，关联首页内容会从公开列表隐藏。

## 验证与后续

```sh
go test ./...
go vet ./...
```

需要跑全部 MySQL 集成用例时，启动一套已导入 `db/init` 的**独立临时测试库**，将 `MOTO_TEST_DSN` 指向该库，再运行 `go test -race ./... -count=1`。测试会创建登录账号、收藏、活动、报名和管理数据，运行完可销毁测试库。模型接口通过本地模拟供应商验证。
