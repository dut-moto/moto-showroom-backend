# MotoShowroom Backend

MotoShowroom 的 Go API。首版覆盖小程序首页与车型浏览（MP-01 至 MP-03 的公开部分），以及后台登录和车型管理（AD-01、AD-03）。技术栈为 Go 1.26、Gin、GORM、MySQL 8.4。

## 本地启动

需要 Go 1.26 和运行中的 Docker。以下命令从项目根目录执行。

```sh
cp .env.example .env
```

编辑 `.env`，替换数据库和管理员密码，确保 `MYSQL_DSN` 中的密码及端口与 Compose 配置一致。管理员密码使用 12–72 字节。需要拨号联调时填入 `CONTACT_PHONE`。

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

## 当前接口

小程序接口前缀是 `/api/v1/app`。后台接口前缀是 `/api/v1/admin`。

| 方法 | 相对路径 | 用途 |
| --- | --- | --- |
| GET | 小程序 `/home` | 返回已发布的 `banners` 和 `news`，可用车型链接以 `bikeId` 返回 |
| GET | 小程序 `/bikes` | 公开车型分页，支持 `keyword`、`series`、`minPrice`、`maxPrice` |
| GET | 小程序 `/bikes/{id}` | 返回已上架车型、参数、图集和客服电话 |
| POST | 后台 `/auth/login` | 传入 `username`、`password`，返回令牌、过期时间和账号 |
| GET | 后台 `/me` | 获取当前账号及角色 |
| POST | 后台 `/auth/logout` | 撤销当前会话 |
| GET、POST | 后台 `/bikes` | 查询车型或创建车型。列表额外支持 `status` |
| GET、PUT、DELETE | 后台 `/bikes/{id}` | 查看、整体更新或软删除车型 |

除登录外，后台请求需要 `Authorization: Bearer <token>`。接口响应统一使用 `code`、`message`、`data`，参数错误为 1001，HTTP 状态码为 400。列表响应包含 `list`、`total`、`page`、`pageSize`。默认页码为 1，每页 10 条，上限为 100 条。价格字段以整数分传输，区间包含端点。

创建与整体更新使用同一请求结构。初版暂用 HTTPS 图片 URL 录入封面和图集，`PUT` 会在同一事务中替换图集。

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

需要跑 MySQL 集成用例时，启动一套已导入演示数据的**独立测试库**，再运行 `MOTO_TEST_DSN="$MYSQL_DSN" go test ./internal/api -run TestCatalogMySQL -count=1`。用例会创建临时车型和管理员，完成后清理测试写入。

下一阶段按需求稿继续实现微信登录、手机号授权、收藏与活动报名。后台首页配置、账号与权限管理、图片上传、AI 客服和分析尚未接入。
