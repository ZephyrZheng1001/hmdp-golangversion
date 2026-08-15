# 轻点评（hmdp）

基于 Go + Gin 实现的本地生活点评服务，是黑马点评（hmdp）的 Go 版本。以 Redis 为核心解决缓存、秒杀、社交、签到等典型场景，前端使用黑马点评原版 Vue2 页面（由 Nginx 托管）。

## 技术栈

| 层 | 技术 |
| --- | --- |
| 语言 | Go 1.26 |
| Web 框架 | Gin 1.12 |
| ORM | GORM（MySQL） |
| 缓存/中间件 | Redis（go-redis v8） |
| Session | gin-contrib/sessions（Redis 存储） |
| 日志 | 标准库 `log/slog`（结构化日志，text/json 可配） |
| 配置 | config.yaml（支持环境变量覆盖） |
| 前端 | 黑马点评 Vue2 页面，Nginx 托管 |

## 目录结构

```
轻点评/
├── main.go                 # 入口：加载配置、初始化日志/DB/Redis/Session、启动服务
├── config.yaml             # 配置文件（可用 HMDP_CONFIG_PATH 指定其它路径）
├── internal/
│   ├── config/             # 配置加载（默认值 < config.yaml < 环境变量）
│   ├── database/           # MySQL / Redis 连接
│   ├── dto/                # 请求/响应 DTO
│   ├── handler/            # HTTP 处理器
│   ├── middleware/         # 登录态拦截器、用户上下文
│   ├── model/              # GORM 模型
│   ├── router/             # 路由注册
│   ├── service/            # 业务逻辑（user/shop/blog/follow/voucher）
│   └── utils/              # 缓存工具、布隆过滤器、日志、Redis key 常量等
└── nginx-1.18.0/html/hmdp/# 前端静态页面（Nginx 托管）
```

## 功能清单

| 模块 | 功能 | 实现要点 |
| --- | --- | --- |
| 用户 | 手机验证码登录、登出、个人信息 | Session 存 Redis（Hash，TTL 30min） |
| 用户 | 签到、连续签到天数 | Redis Bitmap：`SETBIT` + `BITFIELD` |
| 商铺 | 详情查询 | 布隆过滤器防穿透 + 缓存空值 + 逻辑过期 + 互斥锁重建 |
| 商铺 | 类型列表 | Redis JSON 缓存 |
| 商铺 | 附近商铺（按距离排序分页） | Redis GEO：`GEOSHASH`/`GEORADIUS_RO`，查询前按 typeId 预热 |
| 优惠券 | 普通券、秒杀券 | 秒杀库存预热进 Redis |
| 秒杀 | 同步秒杀 | 可重入分布式锁（Hash + 看门狗 + 发布订阅阻塞等待）+ 事务防超卖 |
| 秒杀 | 异步秒杀 | Lua 原子预扣库存 + Redis Stream 异步下单 |
| 博客 | 发布、详情、热门、我的 | 发布时推模式推送粉丝收件箱 |
| 博客 | 点赞/取消点赞 | Lua 原子切换 + MySQL 计数对齐 |
| 博客 | 点赞用户 Top5 | ZSet 按点赞时间倒序 |
| 关注 | 关注/取关/共同关注 | 取关同步清理收件箱，防重复关注 |
| 关注推送 | 收件箱滚动分页 | ZSet `ZREVRANGEBYSCORE` + lastId 游标 |

## Redis Key 设计

| Key | 类型 | 说明 |
| --- | --- | --- |
| `login:code:{phone}` | String | 短信验证码，TTL 2min |
| `login:token:{token}` | Hash | 登录用户信息，TTL 30min |
| `cache:shop:{id}` | String | 商铺详情（逻辑过期格式） |
| `cache:shop:types` | String | 商铺类型列表 JSON |
| `lock:shop:{id}` | String | 商铺缓存重建互斥锁 |
| `bloom:shop:ids` | Bitmap | 商铺 ID 布隆过滤器 |
| `shop:geo:{typeId}` | GEO | 商铺经纬度（member=shopId） |
| `seckill:stock:{voucherId}` | String | 秒杀库存 |
| `seckill:order:set:{voucherId}` | Set | 已下单用户集合 |
| `seckill:order:user:{uid}:voucher:{vid}` | Hash | 秒杀可重入分布式锁 |
| `stream:orders` | Stream | 异步订单队列 |
| `blog:liked:{blogId}` | ZSet | 点赞用户（score=点赞时间） |
| `feed:{userId}` | ZSet | 关注收件箱（member=blogId，score=发布时间） |
| `sign:{userId}:{yyyyMM}` | Bitmap | 月度签到（offset=日-1） |

## API 一览

**公开接口**

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/user/code` | 发送登录验证码 |
| POST | `/user/login` | 验证码登录 |
| GET | `/user/:id` | 用户信息 |
| GET | `/user/info/:id` | 用户详情 |
| GET | `/shop/:id` | 商铺详情 |
| GET | `/shop/of/type` | 按类型查商铺（传 `x`、`y` 时按距离排序） |
| GET | `/shop/of/name` | 按名称查商铺 |
| GET | `/shop-type/list` | 商铺类型列表 |
| POST | `/shop` | 创建商铺 |
| PUT | `/shop` | 更新商铺 |
| GET | `/voucher/list/:shopId` | 商铺优惠券 |
| POST | `/voucher` | 创建优惠券 |
| POST | `/voucher/seckill` | 创建秒杀券 |
| GET | `/blog/hot` | 热门笔记 |
| GET | `/blog/:id` | 笔记详情 |
| GET | `/blog/likes/:id` | 点赞用户 Top5 |
| GET | `/blog/of/user` | 指定用户的笔记 |
| GET | `/follow/or/not/:id` | 是否已关注 |

**需登录接口（Header `Authorization` 或 Cookie `token`）**

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/user/me` | 当前登录用户 |
| POST | `/user/logout` | 登出 |
| POST | `/user/sign` | 签到 |
| GET | `/user/sign/count` | 连续签到天数 |
| PUT | `/follow/:id/true` | 关注 |
| PUT | `/follow/:id/false` | 取关 |
| GET | `/follow/common/:id` | 共同关注 |
| POST | `/blog` | 发布探店笔记（推送粉丝收件箱） |
| PUT | `/blog/like/:id` | 点赞/取消点赞 |
| GET | `/blog/of/me` | 我的笔记 |
| GET | `/blog/of/follow` | 关注收件箱，滚动分页参数 `lastId` |
| POST | `/voucher-order/seckill/:id` | 同步秒杀 |
| POST | `/voucher-order/seckill/async/:id` | 异步秒杀 |
| POST | `/upload/blog` | 上传笔记图片 |
| GET | `/upload/blog/delete` | 删除笔记图片 |

## 配置

配置文件 `config.yaml`，加载优先级：**代码默认值 < config.yaml < 环境变量**。

```yaml
server:
  addr: ":8081"
mysql:
  dsn: "root:zephyr123@tcp(127.0.0.1:3306)/heimadianping?charset=utf8mb4&parseTime=True&loc=Local"
redis:
  addr: "localhost:6379"
  password: "zephyr123"
  db: 0
session:
  secret: "hmdp-secret-key"
  max_conns: 10
upload:
  image_dir: "../nginx-1.18.0/html/hmdp/imgs"
log:
  level: "info"   # debug/info/warn/error
  format: "text"  # text/json
```

环境变量（`HMDP_` 前缀，覆盖文件配置）：`HMDP_SERVER_ADDR`、`HMDP_MYSQL_DSN`、`HMDP_REDIS_ADDR`、`HMDP_REDIS_PASSWORD`、`HMDP_REDIS_DB`、`HMDP_SESSION_SECRET`、`HMDP_IMAGE_UPLOAD_DIR`、`HMDP_LOG_LEVEL`、`HMDP_LOG_FORMAT`、`HMDP_CONFIG_PATH`。

> ⚠️ 生产部署请务必更换 Session 密钥与数据库密码，不要使用仓库中的默认值。

## 运行

依赖：MySQL 8、Redis、前端静态页（Nginx）。

```bash
# 1. 启动后端
go run .

# 2. 前端：nginx 托管 nginx-1.18.0/html，并把 /api 反向代理到 :8081
#    参考配置：
#    location /api {
#        proxy_pass http://127.0.0.1:8081/;
#    }
```

浏览器访问前端首页即可体验。

## 测试

```bash
go test ./...    # 运行单元测试
go vet ./...     # 静态检查
```

## 日志

统一使用标准库 `log/slog`，格式（text/json）与级别可在 `config.yaml` 的 `log` 节点配置。

## 数据库表

沿用黑马点评原版表结构：`tb_user`、`tb_user_info`、`tb_shop`、`tb_shop_type`、`tb_blog`、`tb_follow`、`tb_voucher`、`tb_seckill_voucher`、`tb_voucher_order`。
