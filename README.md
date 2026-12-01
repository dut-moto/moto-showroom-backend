# MotoShowroom Backend

MotoShowroom 的 Go API。v0.4 支持小程序浏览、账号注册和登录、收藏、活动报名和取消，以及运营后台的内容、车型、活动、权限和图片管理。另提供模拟数据分析、模型解读和 AI 车型顾问接口。技术栈为 Go 1.26、Gin、GORM、MySQL 8.4。

首次使用、后台演示、小程序联调和完整测试命令见 [MotoShowroom 操作手册](docs/MotoShowroom-操作手册.md)。各次功能变更见 [更新日志](CHANGELOG.md)。

## 本地启动

需要 Go 1.26 和运行中的 Docker。以下命令从项目根目录执行。

```sh
cp .env.example .env
```

编辑 `.env`，替换数据库和管理员密码，确保 `MYSQL_DSN` 中的密码及端口与 Compose 配置一致。管理员密码必填。需要拨号联调时填入 `CONTACT_PHONE`。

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

## v0.4 演示

在本地 `.env` 中成对填写非空的 `DEMO_PASSWORD_A` 和 `DEMO_PASSWORD_B`。启动时会创建 `demo_a` 和 `demo_b`，并为两人预置不同的测试联系方式。已有账号继续使用首次创建时的密码。设置 `DEMO_SEED=true` 可在原有样例基础上补齐 20 款公开车型和 5 场活动。新建的演示活动可以立即报名，结束时间以首次写入的时间为准，可在后台调整。

启动时会为旧库补建所需的表和报名状态字段，已有报名按「已确认」迁移。打开 `http://127.0.0.1:8080/admin/`，用原有的 **后台账号**登录。小程序默认请求 `http://localhost:8080`，可用预置的 **小程序账号**登录，也可在登录页注册新账号。上传支持 5 MB 以内的 JPEG 和 PNG，演示默认将文件存入 `MEDIA_DIR`，默认为 `var/media`。配置 `COS_BUCKET_URL`、`COS_SECRET_ID` 和 `COS_SECRET_KEY` 后，新图片保存到腾讯云 COS 的 `motoshowroom/` 目录。桶地址需要允许前端读取上传后的图片。小程序会把本地存储返回的相对图片地址补全为 API 地址。

建议在小程序中用 A 收藏并报名，再切换到 B 检查个人记录。在后台活动页打开对应名单，确认人数，与小程序结果一致。普通运营账号可以查看脱敏名单，管理员可以导出含联系方式的 CSV。已发布活动在开始前接受报名，到达开始时间时，报名和取消同时截止。已有演示活动如果已经开始，可以在后台为下一次演示调整活动时间。

数据分析以北京时间统计模拟会话，图表包含每日 PV、模块访问与平均停留，以及报名漏斗。`.env.example` 已配置 DeepSeek 官方 Chat Completions 地址和 `deepseek-flash` 模型。在本地 `.env` 填好 `ANALYSIS_API_KEY` 并重启服务后，可以生成图表解读。图表独立于模型调用。备用微信登录和微信手机号授权排在后续版本。

AI 车型顾问使用独立的 `ADVISOR_ENDPOINT`、`ADVISOR_MODEL` 和 `ADVISOR_API_KEY` 配置。启用后，已登录的小程序用户可以按车型、预算或参数提问，服务端每次查询已上架车型，再用模型生成回答。请求示例和限制见[操作手册](docs/MotoShowroom-操作手册.md#5-接口检查命令)。

## 当前接口

小程序接口前缀是 `/api/v1/app`。后台接口前缀是 `/api/v1/admin`。请求字段、响应、权限和错误码见[当前接口契约](docs/MotoShowroom-需求文档-v0.1.md#7-当前接口契约)。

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

后台和小程序使用各自的会话。除登录外，后台 API 请求需要 `Authorization: Bearer <token>`。JSON 响应使用 `code`、`message`、`data`。参数错误使用业务码 `1001` 和 HTTP `400`。分页响应包含 `list`、`total`、`page`、`pageSize`，默认页码为 1，每页 10 条，上限为 100 条。价格字段以整数分传输，区间包含端点。成功的 CSV 导出和 `GET /media/{name}` 返回文件。

注册请求包含 `username`、`phone`、`password`。用户名必填，最多 80 字符，保存前去除首尾空白。手机号校验中国大陆 11 位号码格式，密码须非空。注册返回与登录相同的 `token`、`expiresAt` 和 `user`。用户名已使用时返回 HTTP `409` 和业务码 `1010`。

报名和取消使用小程序令牌，通过路径中的活动 ID 标识活动。报名成功返回 `signupId`、`activityId`、`createdAt` 和 `status: "confirmed"`。取消后为 `status: "cancelled"`，并记录 `cancelledAt`。尚未重新报名时，重复取消返回原取消结果。「我的报名」还返回 `activityStartAt`，其中已取消的记录可查询。活动名额和后台名单以已确认报名为准。 [接口示例](docs/MotoShowroom-操作手册.md#5-接口检查命令)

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
