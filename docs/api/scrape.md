# 媒体刮削（P0 + 批量 P1）

> 状态：P0 竖切 + 批量任务/SSE 进度。已实现「扫描本地 STRM → 来源搜索 → 人工确认或批量自动应用 → 写 NFO/图片 → 刷 Emby」。
> 字段级多源优先级、定时调度、TV 单集/季完整 NFO 属于后续。

## 1. 功能边界

- FastStrm 只管理 STRM 文件，不下载视频；刮削**在本地媒体库**的 `.strm` 旁写出 `.nfo` 与图片。
- 默认 `fill_missing`：已有 NFO/图片不覆盖；`overwrite` 才覆盖（NFO 先备份）；`preview_only` 只返回计划路径。
- 需要 Emby 媒体库开启「NFO 元数据读取」；若 Emby 同时开启「写 NFO」，两边会互相覆盖，建议关闭 Emby 的 NFO 写入。
- 内置来源：TMDB（电影/剧集）、DMM/FANZA、FC2/FC2PPVDB/JavBus/JavDB/AVSOX/Jav321/JavLibrary/AVBase/Airav/ThePornDB（番号类成人内容）、外部刮削服务（sidecar）。

## 2. 设置项

`settings.json` 的 `scrape` 段：

| 字段 | 默认 | 说明 |
|---|---|---|
| `enabled` | `false` | 功能开关；关闭时扫描/搜索 API 返回错误 |
| `roots` | `[]` | 媒体根目录绝对路径，递归查找 `.strm` |
| `writePolicy` | `fill_missing` | `fill_missing` / `overwrite` / `preview_only` |
| `nfoNaming` | `auto` | `auto` / `folder` / `per_file` |
| `downloadImages` | `true` | 是否下载海报/背景图 |
| `imageTypes` | `["poster","fanart"]` | 可加 `thumb` |
| `concurrency` | `2` | 批量任务的并发条目数（1-8） |
| `refreshEmby` | `true` | 写完后调用 Emby 按目录刷新 |
| `schedule` | 关闭 | 自动刮削：`enabled/mode(interval/daily/weekly)/intervalMinutes/time/weekdays/lastRunAt` |
| `providers` | 内置 tmdb/dmm/fc2/fc2ppvdb/javbus/javdb/avsox/jav321/javlibrary/avbase/airav/theporndb/remote | 每个来源的 `enabled/priority/language/apiKey/token/baseUrl/options` |

HTTP 返回时 `apiKey/token` 掩码；保存时回传掩码值表示「保持原密钥」，传空字符串表示清空。

## 3. API

所有端点需要 JWT（与现有 `/api/*` 一致）。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/scrape/sources` | 来源描述、启用/配置状态 |
| GET | `/api/scrape/settings` | 读取刮削设置（密钥掩码） |
| POST | `/api/scrape/settings` | 局部更新；`providers` 按来源合并 |
| POST | `/api/scrape/scan` | 扫描 `roots`，生成/更新条目；发现既有 NFO 时直接导入为已刮削 |
| GET | `/api/scrape/items?status=&q=&limit=&offset=` | 队列 |
| GET | `/api/scrape/item?id=` | 条目 + 各来源原始结果 |
| POST | `/api/scrape/search` | body `{id}`，多来源搜索并保存候选 |
| POST | `/api/scrape/compare` | body `{id}`，拉取各来源最佳候选详情并生成字段对比 |
| POST | `/api/scrape/apply` | body `{id,provider,candidateId,overwrite,writeImages,fieldSources}` |
| POST | `/api/scrape/skip` | body `{id}` |
| GET | `/api/scrape/stats` | 队列统计 |
| GET | `/api/scrape/library?status=&q=&limit=&offset=` | 媒体库浏览（条目 + 完整元数据） |
| GET | `/api/scrape/library/item?id=` | 单个媒体库条目 |
| POST | `/api/scrape/candidate/preview` | 按需拉取候选详情并返回代理海报 URL |
| GET | `/api/scrape/image?url=` | 候选/远程图片代理（公开，仅允许来源域名） |
| PUT | `/api/scrape/item/metadata` | 保存人工编辑的元数据，可选写 NFO/图片 |
| POST | `/api/scrape/item/rescrape` | body `{id,url}`，从受支持详情链接重新刮削 |
| POST | `/api/scrape/jobs` | 创建批量任务；body `{mode,status,limit,overwrite,writeImages}` |
| GET | `/api/scrape/jobs?limit=` | 最近批量任务 |
| GET | `/api/scrape/job?id=` | 单个批量任务 |
| POST | `/api/scrape/job/cancel` | body `{id}`，取消运行中的任务 |

## 3.1 扫描与既有 NFO 导入

扫描不仅发现 `.strm`，也会检查同目录是否已有刮削结果：

- `<basename>.nfo`
- `movie.nfo`

如果 NFO 可解析，扫描会：

1. 解析标题、原名、简介、年份、发行日期、时长、评分、片商、发行、系列、演员、导演、标签、类型
2. 读取同目录 `poster.jpg`、`<basename>-poster.jpg` 等本地海报
3. 直接将条目标记为 `applied`，写入 `scrape_metadata`
4. 不再进入 `pending`，不会再次触发网络刮削

已经处于 `pending` 的旧条目，重新扫描时若发现 NFO，也会自动升级为 `applied`。

`ScanResult.imported` 返回本次从既有 NFO 导入的条目数。

## 3.2 批量任务

`mode=search` 只搜索并保存候选；`mode=auto` 在搜索后按 `autoApplyThreshold` 自动应用最高分候选。默认处理 `pending/matched`，可用 `status` 限定；`limit` 最大 2000。

任务通过现有 SSE 通道推送进度，事件中的 `taskId` 即 job ID：

- `progress`: `overallPercent`、`stageDetail`（已处理/成功/失败/跳过）
- `log`: 单条失败/告警
- `complete`: `status=completed|failed|cancelled`

前端在 `/scrape` 页面显示进度卡片，并支持取消；SSE 断线时轮询 `/api/scrape/job` 兜底。

## 3.3 自动调度

`scrape.schedule` 支持三种模式：

- `interval`：每 N 分钟（最小 5）创建一次 auto 批量任务。
- `daily`：每天 `HH:MM` 执行。
- `weekly`：指定星期（0=周日）的 `HH:MM` 执行。

调度器每分钟检查一次；有新任务运行时跳过；到期后创建 `mode=auto`、最多 200 条的批量任务，并把 `lastRunAt` 写回配置。即使没有待处理条目也会记录本次执行，避免每分钟重复触发。调度使用服务器本地时区。

## 3.4 多源字段对比

`POST /api/scrape/compare` 会为每个已启用来源的最佳候选拉取详情并保存到 `scrape_raw.metadata`，返回：

- `order`：按来源优先级排序的 provider 列表；
- `sources`：各来源完整 Metadata；
- `fields`：每个字段的 `selected` 来源与各来源显示值；
- `merged`：按优先级合并后的结果；
- `errors`：拉取失败的来源。

`apply` 可带 `fieldSources`，例如 `{"title":"javdb","poster":"javbus"}`，FastStrm 会以合并结果为底覆盖指定字段后再写 NFO/图片。前端在详情弹窗中可逐字段选择来源。

## 3.5 媒体库浏览与编辑

`GET /api/scrape/library` 返回条目与已保存的完整元数据（`scrape_metadata`），前端「媒体库浏览」以海报卡片展示。接口支持：

- `limit/offset` 分页
- `sort=updated|created`：最近更新 / 最近新增
- `since=<unix ms>`：只看该时间之后有变化的条目
- `status`、`q` 过滤

前端固定每页 60 条，并提供「最近更新 / 最近新增」「全部时间 / 24 小时 / 7 天 / 30 天」筛选；卡片右下角显示最近更新时间。

- 列表默认按 `updated_at DESC`，新增索引 `idx_scrape_items_updated_at`；按创建时间排序使用 `idx_scrape_items_created_at`
- 元数据使用 `ListMetadata` 批量读取，避免 N+1 查询
- 前端卡片图片使用 lazy loading，只渲染当前页
- 页面底部提供首页/上一页/下一页/末页，并显示总数与页码

点击卡片进入统一「媒体详情」，不再单独放编辑按钮；刮削记录的「详情」也打开同一详情。

详情页顶部提供本地预览：

- `GET /api/scrape/asset?id=&type=poster|fanart|thumb|extrafanart&index=`（公开只读）
- 优先读取 STRM 同目录的 `poster/fanart/thumb`、`extrafanart/*` 或 `<basename>-poster` 等本地文件；缺失时才按元数据 URL 代理下载
- 不接受任意文件路径，只按条目 ID 和固定资源类型读取

详情页包含：
- 本地海报/背景图/缩略图预览
- 元数据编辑表单
- 从受支持详情链接重刮
- 刮削候选搜索、多源字段对比、应用候选（与刮削记录共用）

- 编辑字段：标题、原名、番号、年份、发行日期、时长、评分、片商、发行、系列、简介、演员、导演、标签、类型、海报 URL。
- `PUT /api/scrape/item/metadata` body：
  ```json
  {
    "id": "...",
    "metadata": {"title": "...", "year": 2024, "actors": ["..."]},
    "writeNfo": true,
    "writeImages": true,
    "overwrite": true
  }
  ```
  保存元数据到 `scrape_metadata`；`writeNfo=true` 时同步写 NFO/图片并刷新 Emby。
- `POST /api/scrape/item/rescrape` body `{id,url}`：只接受受支持且已启用站点的详情页 URL，先校验域名/路径，再调用对应 Provider 的 `Fetch`，保存元数据并返回条目。

支持的链接示例：

```text
https://www.javbus.com/ABP-123
https://javdb.com/v/xxxx
https://www.javlibrary.com/cn/?v=xxxx
https://www.avbase.net/works/xxxx
https://airav.io/video/xxxx
https://www.jav321.com/video/xxxx
https://avsox.click/cn/movies/xxxx
https://video.dmm.co.jp/av/content/?id=xxxx
https://adult.contents.fc2.com/article/xxxx/
https://fc2ppvdb.com/articles/xxxx
https://theporndb.net/scenes/xxxx
https://www.themoviedb.org/movie/xxxx
https://www.themoviedb.org/tv/xxxx
```

## 3.6 候选处理与预览

候选分两阶段：

1. `POST /api/scrape/search` 只调用各 Provider 的 `Search`，候选仅含 `provider/id/title/code/score` 等轻量字段；不会为每个候选拉详情，避免一次搜索触发 N 次详情请求。
2. 前端拿到候选后，对前 8 个候选调用 `POST /api/scrape/candidate/preview`，后端按 `provider + candidateId` 调 `Fetch` 拉详情，提取海报并返回：
   ```json
   {"provider":"javbus","id":"...","posterUrl":"/api/scrape/image?url=..."}
   ```
   海报通过 `/api/scrape/image` 代理，补齐 Referer 并受来源域名白名单限制；浏览器不直接访问源站图片。
3. `POST /api/scrape/compare` 对每个来源的首选/已匹配候选拉完整元数据，生成字段级来源。
4. `POST /api/scrape/apply` 用选中候选 + `fieldSources` 合并并写 NFO/图片，同时保存 `scrape_metadata`。

因此候选卡片初始无图是正常的；前端会异步补水，期间显示「加载中…」，失败才显示「无图」。

## 4. NFO / 图片命名

| 场景 | NFO | 图片 |
|---|---|---|
| 单影片独占目录 | `movie.nfo` | `poster.jpg` / `fanart.jpg` / `thumb.jpg` |
| 同目录多影片 | `<文件名>.nfo` | `<文件名>-poster.jpg` 等 |
| 剧集（剧根） | `tvshow.nfo` | 剧根 `poster.jpg` / `fanart.jpg` |
| 单集 | `<文件名>.nfo`（`<episodedetails>`） | `<文件名>-thumb.jpg` |

多影片目录必须用文件级命名，避免共享 `poster.jpg` 在清理某个 STRM 时被误删。

## 5. 内置来源

### TMDB

电影/剧集搜索、详情、演员/导演/类型/外部 ID、海报/背景图。需要 API Key（v3）或 Read Access Token（v4）。

### FC2

对 `FC2-xxxxxxx` 番号直接访问 `adult.contents.fc2.com/article/{id}/`，解析标题、封面、样图、販売日、studio、标签与简介；不需要 API Key。若站点要求成人确认，可在来源设置的 `options.cookie` 填 Cookie（如 `age_check_done=1`）。

FC2 是成人站点，且页面结构可能变动/被网络阻断；失败时该条目标记为 failed，可换 sidecar 或稍后重试。

### DMM/FANZA

由番号推导 DMM cid（如 `BXA-002` → `bxa00002`），直接请求 `api.video.dmm.co.jp/graphql` 的 `ppvContent`，解析标题、简介、发行日、时长、演员、导演、系列、片商/发行、类型、封面与样图。无需 API Key；可能受地区/年龄限制，可通过 `options.cookie` 配置 Cookie。

### FC2PPVDB

按 `FC2-xxxxxxx` 访问 `fc2ppvdb.com/articles/{id}`，解析标题、演员、封面、标签、日期。适合官方页失效或需要演员信息时；同样支持 `baseUrl`/`options.cookie`。

### JavBus

按番号直达 `javbus.com/{番号}`，解析标题、识别码、演员、封面、发行日期、时长、片商/发行/导演/系列/类别与样图；直达失败会走站内搜索。默认带 `dv=1` Cookie，可覆盖 `options.cookie`。

### JavDB

按番号搜索 `javdb.com/search?q={番号}`，解析标题、片商、发行、日期、时长、系列、导演、演员、类别、封面与评分。JavDB 可能要求登录或 Cloudflare 验证，需在 `options.cookie` 填站点 Cookie；否则该来源返回需要登录的错误。

### AVSOX

通过 AVSOX 的 JSON API（先取 csrf-token，再 POST `/javu/data/api/search` 与 `/getMovie`）按番号检索；解析标题、演员、片商、发行、系列、导演、标签、封面/剧照/简介。支持 `language=cn/tw/ja/en`，默认 `cn`。

### Jav321

POST `/search` 表单（字段 `sn`）按番号检索，命中后重定向到 `/video/{id}`；解析标题、品番、メーカー、シリーズ、出演者、ジャンル、配信開始日、収録時間、封面与剧照。站点可能需要 Cookie/代理。

### ThePornDB

通过 Stash-box GraphQL 检索 `searchScene`/`findScene`，适合欧美场景；需要 API Token（`token`），Base URL 默认 `https://theporndb.net/graphql`。时长按秒返回，写入 NFO 时换算为分钟。

### JavLibrary

按番号请求 `/cn/vl_searchbyid.php?keyword=...`，唯一命中会直接进入详情页；解析番号、标题、发行日期、时长、片商/发行、导演、演员、类型、封面与评分。默认带 `over18=18` Cookie，可在 `options.cookie` 覆盖。

### AVBase

Next.js 站点，读取页面内嵌 `__NEXT_DATA__`：`/works?q=` 搜索 `pageProps.works`，详情读取 `pageProps.work`；解析标题、日期、时长、片商/发行/系列/导演、演员、类型与商品图。不依赖公开 API。

### Airav

按番号请求 `/search_result?kw=...`，解析 `oneVideo` 结果；详情页解析番号/标题、演员、片商、日期、类型、封面与简介。适合 Caribbeancom/1pondo/10musume/Pacopacomama 等来源番号。

## 6. 外部刮削服务（sidecar）

`remote` 来源通过 HTTP JSON 契约接入，可用 Python/Node 等实现：

```http
GET  {base}/v1/health                     # 可选
POST {base}/v1/search  {"query": Query}   -> Candidate[]
POST {base}/v1/fetch   {"candidate": Candidate} -> Metadata
```

- `Authorization: Bearer <token>`（配置了 `token` 时）。
- `Query`/`Candidate`/`Metadata` 字段与 `internal/service/scrape/types.go` 对齐。
- FastStrm 负责限速、缓存/raw 保存、字段聚合与写盘；sidecar 只负责取数。
- 不推荐 Go `plugin`（跨平台/版本耦合）；sidecar 是推荐的外部扩展方式。

## 7. Emby 刷新

`refreshEmby=true` 且 NFO 写入后，复用现有 `MediaServerRefresh.RefreshByPath`（按目录防抖、有界并发）。不会为每个文件立即打一次 Emby。

## 8. 已知限制

- 批量任务、自动调度、多源字段对比已接；字段对比目前以“每个来源最佳候选”为粒度，不支持同一来源的多个候选同时参与。
- TMDB 不覆盖成人内容；FC2 官方页可能需要登录 Cookie，FC2PPVDB 视网络可达性。
- 单集只写 `<episodedetails>`，不自动生成剧集季海报/`season.nfo`。
- 图片不做裁剪/超分/水印；仅下载原图候选。
