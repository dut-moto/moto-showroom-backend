# MotoShowroom 操作手册

适用版本 v1.0.1，含私有 OSS 图片存储、账号注册、活动提前报名与取消、模拟数据分析、模型解读和 AI 车型顾问接口。更新于 2026 年 12 月 4 日。

## 1. 系统功能

| 入口 | 当前功能 |
| --- | --- |
| 小程序游客 | 浏览 Banner、新车资讯、车型及图集和活动。支持车型关键词、车系和价格筛选。车型详情可拨打配置的客服电话。 |
| 小程序用户 | 可注册或用已有账号登录、收藏与取消收藏、查看个人资料与报名记录，并在活动开始前报名或取消。配置 AI 车型顾问后，登录即可咨询车型和选车问题。 |
| 运营后台 | 管理和发布车型、Banner、资讯、活动，上传图片，查看脱敏报名名单，查看模拟 PV、模块访问和停留时长、报名漏斗。已配置模型时可生成分析解读。 |
| 管理员 | 拥有运营权限，可管理后台账号及角色、启用或禁用小程序用户，导出含完整联系方式的报名 CSV。 |

备用微信登录和手机号授权列入后续计划。图表使用模拟数据。本地演示可用 JPEG、PNG 文件上传，阿里云 OSS、腾讯云 COS、图表解读和 AI 车型顾问各需对应配置。

## 2. 配置与启动

安装并启动 Docker Desktop，准备 Go 1.26、`curl` 和 `jq`。小程序联调使用微信开发者工具。以下终端命令从后端根目录执行。

```bash
cd /Users/zyd06/Projects/moto-showroom-backend
go version
docker compose version
jq --version
```

仅首次创建 `.env` 时运行下列命令。模板中的 `replace-with-...` 要换成自己的值。

```bash
test -f .env || (umask 077 && cp .env.example .env)
```

| `.env` 变量 | 填写方式 |
| --- | --- |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_PASSWORD` | 分别是 MySQL 的 `root` 和 `moto` 用户密码。已初始化的 Docker 数据卷使用数据库中现有的密码。 |
| `MYSQL_PORT`、`MYSQL_DSN` | 默认宿主端口为 `3307`，库名 `moto_showroom`。DSN 的密码和端口分别与 `MYSQL_PASSWORD`、`MYSQL_PORT` 一致。整个 DSN 用单引号包住，便于 `source .env` 读取 `&` 等字符。 |
| `HTTP_ADDR` | 本机默认是 `127.0.0.1:8080`。修改端口后同步修改小程序开发 API 地址和以下命令的 `api_origin`。 |
| `ADMIN_USERNAME`、`ADMIN_PASSWORD` | 成对填入，启动时按用户名创建管理员。已有账号继续使用之前的密码。登录后可在后台账号页面修改密码。 |
| `DEMO_PASSWORD_A`、`DEMO_PASSWORD_B` | 两者一起填入非空值以创建 `demo_a` 和 `demo_b`。两个账号的预设联系方式不同。已有账号继续使用其原密码。 |
| `DEMO_SEED` | 设为 `true`，在初始样例基础上补齐 20 款公开车型和 5 场演示活动。每场活动有独立的模拟地点和流程，已有同名活动保留后台编辑的内容。 |
| `CONTACT_PHONE`、`MEDIA_DIR` | 填入拨号用的客服电话。`MEDIA_DIR` 默认是 `var/media`，用于保存本地上传的图片。 |
| `COS_BUCKET_URL`、`COS_SECRET_ID`、`COS_SECRET_KEY` | 可选。三项配齐后，新上传文件保存到 COS 的 `motoshowroom/` 目录。确保浏览器和小程序可以读取图片地址。 |
| `ANALYSIS_ENDPOINT`、`ANALYSIS_MODEL`、`ANALYSIS_API_KEY` | 可选。模板使用 DeepSeek 官方接口 `https://api.deepseek.com/chat/completions` 和 `deepseek-flash` 模型。从 [DeepSeek 开放平台](https://platform.deepseek.com/api_keys) 创建 API Key，只填入本地 `.env` 的 `ANALYSIS_API_KEY`。修改后重新加载 `.env` 并重启 Go 服务。 |
| `ADVISOR_ENDPOINT`、`ADVISOR_MODEL`、`ADVISOR_API_KEY` | 可选。三项配齐后启用小程序 AI 车型顾问。模板使用 `https://api.deepseek.com/chat/completions` 和 `deepseek-flash`。模型需支持 [JSON 输出](https://api-docs.deepseek.com/guides/json_mode/)。API Key 填入本地 `.env`，重新加载并重启 Go 服务。 |

管理员和小程序密码可以使用任意非空长度，API 仍受通用 JSON 请求体大小限制。已有 bcrypt 密码可以继续登录。管理员在编辑表单中把密码留空时，账号保留原密码。改密后需要用新密码重新登录。

```bash
zsh -n .env
docker compose config --quiet
docker compose up -d --wait mysql
set -a
source .env
set +a
go run ./cmd/server
```

首次创建 MySQL 数据卷时会依次执行 `db/init` 中的 SQL。服务启动后会补建旧库所缺的功能表和报名状态字段，已有报名按「已确认」处理。Go 服务在前台运行，按 `Ctrl+C` 停止。需要同时停掉本地 MySQL 时执行 `docker compose stop mysql`，下次用 `docker compose up -d --wait mysql` 启动。

### 账号与活动演示

1. 在本地 `.env` 配好两个演示账号的密码和 `DEMO_SEED=true`，按上面的步骤启动服务。新建的演示活动可以立即报名。已有活动保留原有起止时间，若活动已开始，可在后台把开始时间和结束时间调到未来再演示。
2. 用后台账号登录[运营后台](http://127.0.0.1:8080/admin/)。在小程序用 `demo_a` 收藏并报名，再切换到 `demo_b` 检查个人记录隔离。在后台打开活动报名名单，核对人数与小程序一致。若要演示新用户流程，可在小程序登录页注册。操作详见下文第 3、4 节。
3. 在后台「数据分析」查看图表。演示 AI 解读时配置 `ANALYSIS_API_KEY`，演示小程序车型顾问时配置独立的 `ADVISOR_*`，加载新配置并重启后端。可用第 5 节的接口命令分别检查图表、解读和顾问问答。

### 本地容器化与 Nginx 代理

这套联调使用名为 `moto-showroom-proxy` 的独立 Compose 项目，自己的 MySQL 数据卷在首次启动时从 `db/init` 初始化。两个 Go 容器共用这个数据库和图片数据卷。默认只在宿主机的 `127.0.0.1:18081` 发布 Nginx。当前用 `go run` 启动的后端和它的演示库可并行使用。

从后端根目录运行以下命令。Compose 会从项目根目录的 `.env` 读取数据库密码、可选的演示账号及模型配置。在容器中，Go 使用 `mysql:3306`，宿主机直跑时的 `MYSQL_DSN`、`HTTP_ADDR` 和 `MEDIA_DIR` 继续供原启动方式使用。可用 `PROXY_HTTP_PORT` 更改代理端口，修改后同步更改下文的访问地址。

从旧环境恢复数据时，在 `.env` 中用 `PROXY_MYSQL_VOLUME` 和 `PROXY_MEDIA_VOLUME` 指定已还原的 Docker 卷。数据库卷应包含完整的 `moto_showroom` 库，图片卷中的文件名须与数据库里的 `/media/文件名` 一致。保留这两个配置，普通重启仍会使用迁移后的数据。两项留空时，Compose 会选择当前项目的默认卷。

```bash
proxy_compose=(docker compose -p moto-showroom-proxy -f compose.yaml -f compose.proxy.yaml)
"${proxy_compose[@]}" config --quiet
"${proxy_compose[@]}" build app-a
"${proxy_compose[@]}" up -d --wait nginx
curl -fsS http://127.0.0.1:18081/healthz
```

这时 Nginx 转发到 `app-a`。可打开 [代理后的运营后台](http://127.0.0.1:18081/admin/)，或将小程序的 `serviceOrigin` 临时指向 `http://127.0.0.1:18081` 在开发者工具里联调。用第 5 节的接口检查命令时，将 `api_origin` 设为相同地址。

启动第二个 Go 实例后，多次请求健康接口，并在 Nginx 日志中查看 `upstream=` 是否出现两个容器地址。同一账号的令牌和本地上传的图片可由两个实例读取。

```bash
"${proxy_compose[@]}" up -d --wait app-b
for i in {1..8}; do curl -fsS http://127.0.0.1:18081/healthz; printf '\n'; sleep 1; done
"${proxy_compose[@]}" logs --tail=20 nginx
"${proxy_compose[@]}" stop app-a
curl -fsS http://127.0.0.1:18081/healthz
"${proxy_compose[@]}" up -d --wait app-a
```

还可在停用 `app-a` 前登录一次，用原令牌复查「我的」和已上传的图片。对于 GET 和 HEAD，Nginx 遇到上游连接错误或超时会尝试另一实例。如果停机期间 Docker DNS 更新了实例列表，原请求的重试可能中断。代理自身产生 502 或 504 时，会按当前列表再选一次实例。Go 接口主动返回的业务响应直接透传。报名、上传等写请求只转发一次。

修改代理配置后，在同一终端执行以下命令检查配置并平滑重载。随后可运行第 6 节的单实例停机测试。

```bash
"${proxy_compose[@]}" exec -T nginx nginx -t && "${proxy_compose[@]}" exec -T nginx nginx -s reload
```

重新构建后端镜像后，可用 `"${proxy_compose[@]}" up -d --wait` 重新创建服务。结束联调时，在同一终端运行 `"${proxy_compose[@]}" down` 停止服务并保留这套联调数据。

### 云端部署与自动重启

在云端项目目录中使用 Bash 加载三份 Compose 配置。MySQL、两个 Go 实例和 Nginx 都使用 `unless-stopped`。Docker 启动时会拉起先前运行的容器，手动停止的容器会保持停止。需要指定 MySQL 版本时，在云端 `.env` 设置 `CLOUD_MYSQL_VERSION`。

```bash
dc=(docker compose -p moto-showroom-proxy -f compose.yaml -f compose.proxy.yaml -f compose.cloud.yaml)
"${dc[@]}" config --quiet
# 先启动或验收已恢复的数据库
"${dc[@]}" up -d --wait mysql
# 从当前分支构建；如已载入与该版本、目标架构及下表标签匹配的镜像，可跳过构建
"${dc[@]}" build app-a
# 启用 OSS 前，按下节配置凭证并完成原图迁移与校验，再启动全部服务
"${dc[@]}" up -d --wait
for id in $("${dc[@]}" ps -q); do
  docker inspect -f '{{.Name}} {{.HostConfig.RestartPolicy.Name}}' "$id"
done
```

### v1.0.1 私有 OSS 图片存储

| 部署分支 | 地域 / 桶 | 云端 Go 镜像 |
| --- | --- | --- |
| `feature/oss-images-beijing` | `cn-beijing` / `moto-showroom` | `motoshowroom-backend:oss-beijing` |
| `feature/oss-images-hk` | `cn-hongkong` / `moto-showroom-hk` | `motoshowroom-backend:local-proxy` |

在项目根目录创建权限为 `600` 的 `.env.oss`，仅两个 Go 服务读取该文件。下例为北京配置。香港部署将前两项替换为表中的香港地域和桶名。北京分支的 `compose.cloud.yaml` 显式指定地域和桶，其值优先于 `.env.oss`。香港分支从 `.env.oss` 读取四项。直接运行 Go 时将四项导出到进程环境。启用 OSS 时清空腾讯 COS 配置。

```dotenv
OSS_REGION=cn-beijing
OSS_BUCKET=moto-showroom
OSS_ACCESS_KEY_ID=<RAM 用户的 ID>
OSS_ACCESS_KEY_SECRET=<RAM 用户的 Secret>
```

RAM 用户须具有目标桶 `motoshowroom/*` 对象的 `oss:PutObject` 和 `oss:GetObject` 权限。两地实测条件、下载时间和原图校验见[图片加载性能对比](图片加载性能对比.md)。

从本地存储切换时，先将共享卷 `/app/media/` 下每张图片原名复制到桶内 `motoshowroom/` 前缀，设置对应的 JPEG 或 PNG 类型，禁止覆盖同名对象；读回并核对 SHA-256 后再切换。保留原卷。新版本镜像就绪后，在云端依次运行 `"${dc[@]}" up -d --no-build --no-deps --wait app-a` 和相同命令更新 `app-b`。核查切换期间新增的文件。

后台上传返回稳定的 `/media/<文件名>` 供保存，后台编辑接口也保留此路径。小程序刷新首页、车型、收藏和活动时，API 为托管图片生成有效期 6 小时的 GET 签名地址；同一张展示图在同一个 UTC 三小时窗口内复用相同的 URL。两个实例通过共享卷中私有的 `.oss-display-links/` 目录复用签名；该目录只存临时链接。展示图由 OSS 等比缩至 1080 像素以内，JPEG 使用质量 78，PNG 保留透明度。图片响应允许设备私有缓存，业务 JSON 仍按请求获取。`/media/文件名` 通过 HTTP 302 跳转到原图。请求图片使用完整的签名 URL。RAM 身份需要对该前缀有 PutObject 和 GetObject 权限。若回退到只读本地卷的旧版本，须先将切换后新增的 OSS 图片补回卷中。

### 公网 HTTPS、图表解读与车型顾问验收

在 1Panel 的 OpenResty 站点 `api.mizukiharbor.top` 绑定 HTTPS 证书，将 `/api/v1/app/` 和 `/media/` 原样转发至 `http://127.0.0.1:18081`。通过该域名提供运营后台时，`/admin/` 和 `/api/v1/admin/` 也需要原样转发。后台登录页应返回 HTTP 200，匿名访问 `/api/v1/admin/me` 应返回 HTTP 401。从服务器外检查车型和封面：

```bash
origin=https://api.mizukiharbor.top
cover=$(curl -fsS "$origin/api/v1/app/bikes?page=1&pageSize=1" | jq -er '.data.list[0].cover')
case "$cover" in /media/*) cover="$origin$cover" ;; esac
curl -fsSL -o /dev/null -w 'HTTP %{http_code} %{content_type}\n' "$cover"
```

图片应返回 HTTP 200 和 `image/jpeg` 或 `image/png`。小程序车型顾问读取 `ADVISOR_*`，运营后台图表解读读取 `ANALYSIS_*`。两者共用 DeepSeek 配置时，在云端项目的 `.env` 先填写 `ADVISOR_ENDPOINT`、`ADVISOR_MODEL`、`ADVISOR_API_KEY`，再将对应的分析变量设置如下。使用独立模型或密钥时填写其实际值。

```dotenv
ANALYSIS_ENDPOINT=${ADVISOR_ENDPOINT}
ANALYSIS_MODEL=${ADVISOR_MODEL}
ANALYSIS_API_KEY=${ADVISOR_API_KEY}
```

保存后，在上节定义了 `dc` 的 Bash 终端依次更新实例：

```bash
"${dc[@]}" config --quiet &&
  "${dc[@]}" up -d --no-build --no-deps --wait app-a &&
  "${dc[@]}" up -d --no-build --no-deps --wait app-b
```

登录小程序，在车型详情点击「咨询车型」，询问平台参考价并与详情页比对。登录运营后台，在「数据分析」应用日期筛选并点击「生成 AI 解读」，确认图表上方显示该区间的解读正文。

## 3. 运营后台操作

打开 [MotoShowroom 运营后台](http://127.0.0.1:8080/admin/)，使用后台账号登录。在左侧选择模块，右侧显示当前模块的操作内容。页面由 Go 服务提供。

图片上传支持 5 MB 以内的 JPEG 和 PNG。云端启用 OSS 后由小程序直读签名 URL。未启用对象存储时保存到 `MEDIA_DIR`（`var/media`），小程序会将返回的相对图片路径补全为 API 地址。配置腾讯云 COS 后，新上传图片保存到桶的 `motoshowroom/` 目录，图片地址须能被浏览器和小程序读取。

1. 在「车型」新增车型，填写名称、车系、价格、参数及图集。列表和编辑表单的价格单位为元，例如 `36800.50`，接口以整数分传输，例如 `3680050`。保存为「草稿」可留待确认，设为「已发布」后小程序才能访问。下架后公开详情返回 `404`。
2. 在「首页 Banner」或「新车资讯」编辑首页内容，设置排序和关联车型后发布。点开关联车型，核对跳转。车型下架后，与其关联的内容会从公开首页隐藏。
3. 在「活动」设置封面、地点、介绍、名额和起止时间，再发布。已发布且未开始的活动可接受报名，到达开始时间时，报名和取消同时截止。验收时把开始时间设在未来，名额设为 `1`。
4. 用 `demo_a` 报名后打开后台活动名单，核对报名人数。点击某一行的「查看详情」，核对该用户的用户名、昵称、脱敏号码、报名时间和状态。关闭弹窗即可回到当前名单。管理员可在名单顶部导出 CSV。在同一活动用 `demo_b` 报名，预期显示名额已满。切回 `demo_a`，从活动详情或「我的报名」取消。后台名单和导出随之更新，`demo_b` 可使用释放的名额。
5. 在「后台账号」创建 `admin` 或 `operator`。运营账号可维护内容、查看脱敏名单，管理员可操作账号、用户及导出。管理员在「小程序用户」禁用演示账号后，确认先前的会话失效。用正确密码重新登录，预期提示「账号已被停用，请联系管理员」，用错误密码则提示「账号或密码错误」。测试完可重新启用。
6. 在「数据分析」选择起始和结束日期，再点击「应用筛选」。页面会显示图表实际使用的统计区间。图表按北京时间统计模拟数据，展示每日 PV、模块访问与平均停留，以及报名漏斗。配置 API Key 后，点击「生成 AI 解读」，图表上方会显示解读卡片，结合选车和活动报名流程说明访问趋势、页面表现和报名转化。切换统计区间后可重新生成解读。仅演示图表时可以留空 API Key。

## 4. 小程序使用和联调

在微信开发者工具导入前端仓库 `moto-showroom-frontend` 并编译。API 地址由前端 `miniprogram/services/api.ts` 的 `serviceOrigin` 指定，默认是 `https://api.mizukiharbor.top`。模拟器连接本地 Go 服务时可临时改为 `http://localhost:8080`，连接本地 Nginx 时使用 `http://localhost:18081`。

从首页进入资讯和车型，从「车型」测试关键词、车系和价格筛选，再进入详情查看图集。在「我的」使用 `demo_a` 登录，执行收藏、取消收藏和活动报名。切换到 `demo_b` 检查收藏和报名记录按账号隔离。「我的」可退出登录，活动页面可查看报名状态。

在登录页切换到注册，填写用户名、手机号和密码。注册成功后会自动登录。在开始时间尚未到达的活动详情或「我的报名」中取消报名，确认记录变为「已取消」。注册手机号用于活动联系，报名时服务端读取账号手机号并保存到本次报名记录。

真机验收使用默认 HTTPS 地址。按当前 AppID 的权限配置 request 和 downloadFile 合法域名，开启域名和证书校验后生成预览，在手机上检查车型列表、封面和详情图。

登录后可按车型、预算或参数提问，调用 `POST /api/v1/app/advisor/chat`。顾问每次查询已上架车型，将名称、车系、参考价及参数连同本轮问题和客户端提交的聊天历史发送给配置的模型服务。每个账号在单个后端进程内每分钟最多尝试 6 次，同时可处理 1 次请求。车型资料上限为 100 款、序列化后 200 KB，单次处理超时为 25 秒。

顾问会先给出符合条件的车型，再补充与提问有关的比较依据。同组价格统一标注为「平台参考价」，用户明确问到的参数缺失时简短提示暂无资料。

## 5. 接口检查命令

启动 Go 服务后，在另一个终端从项目根目录运行。用 `api_origin` 统一设置本机地址。

```bash
api_origin=http://127.0.0.1:8080
curl -i "$api_origin/healthz"
curl -fsS "$api_origin/api/v1/app/home" | jq .
curl -fsS "$api_origin/api/v1/app/bikes?minPrice=2000000&maxPrice=4000000&page=1&pageSize=10" | jq .
curl -fsS "$api_origin/api/v1/app/activities" | jq .
```

健康检查预期为 HTTP `200` 和业务码 `0`。运营后台的 GET 静态资源请求可用以下命令检查。

```bash
curl -fsS -o /dev/null -w '%{http_code}\n' "$api_origin/admin/"
curl -fsS -o /dev/null -w '%{http_code}\n' "$api_origin/admin/app.js"
```

小程序注册会创建账号并签发登录会话。请在测试环境中执行，重复执行时换一个用户名。手机号须为有效的中国大陆 11 位格式，注册只校验格式，手机号用于联系并允许重复。用户名重复返回 HTTP `409`、业务码 `1010`。

```bash
curl -fsS -H 'Content-Type: application/json' \
  -d '{"username":"new_test_rider","phone":"13900000001","password":"replace-with-test-password"}' \
  "$api_origin/api/v1/app/auth/register" | jq .
```

登录检查使用 `.env` 中的用户名。需要时在提示中输入数据库当前使用的密码。

```bash
set -a
source .env
set +a
printf '后台账号密码：'
read -rs manual_admin_password
printf '\n小程序 demo_a 密码：'
read -rs manual_app_password
printf '\n'

admin_token=$(ADMIN_LOGIN_PASSWORD="$manual_admin_password" jq -nc \
  '{username: env.ADMIN_USERNAME, password: env.ADMIN_LOGIN_PASSWORD}' \
  | curl -fsS -H 'Content-Type: application/json' --data-binary @- "$api_origin/api/v1/admin/auth/login" \
  | jq -er '.data.token')
app_token=$(APP_LOGIN_PASSWORD="$manual_app_password" jq -nc \
  '{username: "demo_a", password: env.APP_LOGIN_PASSWORD}' \
  | curl -fsS -H 'Content-Type: application/json' --data-binary @- "$api_origin/api/v1/app/auth/login" \
  | jq -er '.data.token')
unset manual_admin_password manual_app_password

curl -fsS -H "Authorization: Bearer $admin_token" "$api_origin/api/v1/admin/me" | jq .
curl -fsS -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/me" | jq .
curl -fsS -H "Authorization: Bearer $admin_token" "$api_origin/api/v1/admin/analytics/overview" | jq .
```

小程序登录失败时，账号不存在或密码错误会收到 HTTP `401` 和业务码 `401`。用正确密码登录已停用账号时会收到 HTTP `403` 和业务码 `1011`，小程序直接显示服务器返回的停用提示。

AI 车型顾问配置完成后，可以用小程序令牌提问。问题最多 1000 字，`activeBikeId` 传 0 表示未指定车型，`history` 最多传 10 条由 `role`（`user` 或 `assistant`）和 `content` 组成的消息，单条最多 4000 字，合计最多 16000 字。成功响应的 `data` 包含 `text`、`bikeIds` 和 `activeBikeId`。执行下面的命令会向已配置的模型服务发送上述咨询数据。

```bash
curl -fsS -H "Authorization: Bearer $app_token" -H 'Content-Type: application/json' \
  -d '{"question":"有哪些适合新手的车型？","activeBikeId":0,"history":[]}' \
  "$api_origin/api/v1/app/advisor/chat" | jq .
```

收藏、报名和取消命令会写入当前库。把 `bike_id` 改成测试车型 ID，把 `activity_id` 改成已发布、开始时间在未来的测试活动 ID。运行前可用公开列表查看 `signupStatus: "open"` 的活动。报名和取消都只需令牌和路径中的活动 ID。

```bash
bike_id=1
activity_id=1
curl -fsS -H "Authorization: Bearer $app_token" -H 'Content-Type: application/json' \
  -d "{\"bikeId\":$bike_id}" "$api_origin/api/v1/app/favorites" | jq .
curl -fsS -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/me/favorites" | jq .
curl -fsS -X DELETE -H "Authorization: Bearer $app_token" \
  "$api_origin/api/v1/app/favorites/$bike_id" | jq .
curl -fsS -X POST -H "Authorization: Bearer $app_token" \
  "$api_origin/api/v1/app/activities/$activity_id/signups" | jq .
curl -fsS -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/me/signups" | jq .
curl -fsS -H "Authorization: Bearer $admin_token" \
  "$api_origin/api/v1/admin/activities/$activity_id/signups" | jq .
curl -fsS -H "Authorization: Bearer $admin_token" \
  "$api_origin/api/v1/admin/activities/$activity_id/signups/export" \
  -o "/tmp/moto-activity-$activity_id-signups.csv"
curl -fsS -X DELETE -H "Authorization: Bearer $app_token" \
  "$api_origin/api/v1/app/activities/$activity_id/signups" | jq .
curl -fsS -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/me/signups" | jq .
```

取消后，报名记录返回 `status: "cancelled"` 和 `cancelledAt`，活动显示释放后的剩余名额。已有报名的用户可以在活动下架后、开始前取消。活动仍已发布且有余位时，可以重新报名。活动进行中，活动接口的报名状态为 `unavailable`；结束后为 `ended`。

上传和模型接口也可在后台页面操作。测试上传时把 `image_path` 改成一张 5 MB 以内的 JPEG 或 PNG。已配置真实模型时可验证解读接口。

```bash
image_path=/absolute/path/to/test.png
curl -fsS -H "Authorization: Bearer $admin_token" -F "file=@$image_path" \
  "$api_origin/api/v1/admin/media/images" | jq .
analytics_range='from=2026-11-23&to=2026-11-29'
curl -fsS -H "Authorization: Bearer $admin_token" \
  "$api_origin/api/v1/admin/analytics/overview?$analytics_range" | jq .
curl -fsS -X POST -H "Authorization: Bearer $admin_token" \
  "$api_origin/api/v1/admin/analytics/insights?$analytics_range" | jq .
```

退出账号，再用原令牌请求 `/me`，预期 HTTP `401`。

```bash
curl -fsS -X POST -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/auth/logout"
curl -i -H "Authorization: Bearer $app_token" "$api_origin/api/v1/app/me"
curl -fsS -X POST -H "Authorization: Bearer $admin_token" "$api_origin/api/v1/admin/auth/logout"
curl -i -H "Authorization: Bearer $admin_token" "$api_origin/api/v1/admin/me"
unset admin_token app_token
```

完整路径、请求字段、权限和错误码见「7. 当前接口契约」。 [需求文档](MotoShowroom-需求文档-v0.1.md)

## 6. 自动化测试

```bash
go test ./...
go vet ./...
```

以上命令可直接运行。没有配置 `MOTO_TEST_DSN` 时，MySQL 集成用例会跳过。下面的命令使用独立 Compose 项目和测试数据卷，默认占用宿主端口 `3308`。测试过程会写入和回滚测试记录。需要换端口时修改 `MYSQL_PORT`。

```bash
(
  set -e
  set -a
  source .env
  set +a
  test_project="moto-showroom-test-$$"
  export MYSQL_PORT=3308
  trap 'docker compose -p "$test_project" down -v' EXIT
  docker compose -p "$test_project" up -d --wait mysql
  export MOTO_TEST_DSN="moto:${MYSQL_PASSWORD}@tcp(127.0.0.1:${MYSQL_PORT})/moto_showroom?parseTime=true&loc=UTC&timeout=5s&readTimeout=5s&writeTimeout=5s"
  GIN_MODE=release go test -race ./... -count=1 -v
)
```

OSS 测试覆盖原图重定向、展示图缩放参数和跨实例签名缓存。

测试覆盖车型和首页内容、新用户注册、旧密码兼容、新建短密码和长密码、改密撤销会话、收藏去重与账号隔离、活动提前报名、并发名额、取消与重新报名、用户禁用、CSV 权限、上传、后台静态资源、模拟分析和 COS 请求。AI 顾问用例通过本地模拟模型服务验证登录、限流、车型筛选和异常响应。

### Nginx 单实例停机测试

先按第 2 节启动 Nginx 和两个 Go 容器，确认本机有 `curl` 和 `jq`，再从后端根目录执行：

```bash
bash test/nginx-failover.sh
```

脚本从 Compose 读取 Nginx 的本机端口，通过代理请求公开车型列表，核对 HTTP 状态和响应结构。它分别停用 `app-a` 和 `app-b`，检查存活实例在停机期间能否继续提供查询，并在恢复后用 Nginx 日志核对两个实例都重新接收流量。执行失败或按 `Ctrl+C` 中断时，脚本会尝试恢复已被停用的容器。测试命令会短暂停用本地 Go 实例，仅发送读取请求。

默认测试 `moto-showroom-proxy` 项目。若使用独立 Compose 项目联调，可把项目名称传给 `MOTO_PROXY_TEST_PROJECT`。

## 7. 常见问题

| 症状 | 检查方式 |
| --- | --- |
| `MYSQL_DSN is required` | 用 `set -a`、`source .env`、`set +a` 加载后再执行 `go run`。 |
| MySQL 报 `Error 1045` | 确认 DSN 中是现有库中 `moto` 的密码，端口和 `MYSQL_PORT` 相同。Docker 初始化变量在新卷首次启动时生效。 |
| 后台登录失败 | 核对用户名与该账号当前的密码。修改初始化变量后重启只会补建新账号。 |
| 小程序请求失败 | 用第 2 节公网命令检查 HTTPS 入口和图片，再核对前端 `serviceOrigin` 与当前 AppID 的服务器域名。 |
| 无法报名 | 检查小程序登录状态、账号是否有联系方式、活动是否已发布、开始时间是否仍在未来，以及剩余名额。 |
| 图表可见，但无法生成 AI 解读 | 解读接口返回 `503 / 1007` 时，检查云端 `.env` 的三项 `ANALYSIS_*` 并按第 2 节更新两个 Go 实例。返回 `502 / 1007` 时，按响应提示核对模型地址、凭证、上游响应或超时。 |
| AI 车型顾问不可用 | `401` 时重新登录小程序，`429` 时稍后重试，`503` 时检查 `ADVISOR_*` 和资料容量，`502` 时检查模型服务和 JSON 输出支持。 |

用以下命令查看 MySQL 容器、端口和日志。

```bash
docker compose ps mysql
docker compose logs --tail=80 mysql
docker compose port mysql 3306
```

在 GoLand 新建 MySQL 数据源时填写主机 `127.0.0.1`、宿主端口 `3307`、数据库 `moto_showroom`、用户 `moto` 及当前数据库密码。在 GoLand 内下载 JDBC 驱动后点「测试连接」。

## 8. 手册维护

每次修改功能、环境变量、入口或测试方式时，同步更新对应章节和可复制命令。各版本变更见 [更新日志](../CHANGELOG.md)，计划与阶段记录见 [版本推进图](moto-showroom-roadmap.html)。
