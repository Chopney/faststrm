# ADR 0004：媒体刮削的 Provider 架构与写入策略

## 状态

已采纳（P0 实现 + P1 批量任务/SSE；字段级优先级、定时调度、TV 完整 NFO 后续）。

## 背景

FastStrm 目前只有「从 115 云端下载已存在的 .nfo/.jpg」，没有元数据生产。用户需要可扩展的刮削能力，UI/交互保持现有 shadcn/Tailwind 风格；参考项目 Amane（Python，GPL-3.0）提供了多源字段聚合、Provider 描述符、NFO/图片物化等设计。

约束：

- FastStrm 是 MIT 的单二进制 Go 项目，需跨平台（Linux/Windows/macOS/ARM）。
- 现有 `Task` 绑定账号/云端目录/目标目录，不适合作为刮削任务模型。
- 已有 SQLite 版本化迁移、SSE、Emby 防抖刷库、设置页与 DataTable 组件可复用。
- Amane 为 GPL-3.0，不能复制代码，只能参考架构。

## 决策

1. **独立模块**：新增 `internal/service/scrape`，不改造现有 `Task`；新页面 `/scrape` 与侧边栏「媒体刮削」。
2. **Provider 框架**：`Provider` 接口 + `Descriptor`（capabilities/contentTypes/fields/rateLimit/configSchema）+ `Factory` 注册表；内置 TMDB，外部来源通过 HTTP sidecar（`/v1/search`、`/v1/fetch`）接入。
3. **不采用 Go `plugin`**：跨平台不可用、与编译版本强耦合；声明式/ sidecar 更稳。
4. **P0 先竖切**：扫描 `.strm` → 文件名解析 → 单/多来源搜索 → 人工确认 → 写 NFO/图片 → Emby 刷新。多源字段优先级、raw 保留结构已预留，UI 后置。
5. **写入策略默认 `fill_missing`**：不覆盖已有 NFO/图片；`overwrite` 才覆盖并备份 NFO；`preview_only` 只返回计划路径。
6. **NFO 命名**：单影片目录 `movie.nfo`/`poster.jpg`；多影片目录 `<basename>.nfo`/`<basename>-poster.jpg`；剧根 `tvshow.nfo`。避免共享图片被清理误删。
7. **数据**：`scrape_items` + `scrape_raw`，迁移 v3；raw 保留每个来源的候选，支持后续字段级换源而不重新请求。
8. **安全**：Provider 密钥落 settings.json，HTTP 返回掩码；写入限定在配置根目录、原子写、路径校验；图片限制大小/类型；不在 P0 支持动态代码执行。

## 后果

- 正面：功能独立、可逐步扩展；TMDB/sidecar 可覆盖大部分来源；不改动播放/STRM 生成链路；复用现有 DB/设置/UI/刷库。
- 负面：P0 同步 API，超大库首扫需等待；批量任务已实现但**定时调度**未做；字段级优先级 UI 未做；成人站点需自建 sidecar（不内置）。
- 后续：P1 定时调度、字段级优先级矩阵、TV 单集/季 NFO；P2 YAML 声明式 Provider 与更多内置来源。

## 备选方案

| 方案 | 结论 |
|---|---|
| 复制 Amane Python/插件加载 | 许可证不兼容；运行时依赖重；否 |
| Go `plugin` 动态加载 | 跨平台不可用；否 |
| 把刮削做成 `Task` 的一种 | 模型不匹配（账号/云端目录）；否 |
| 只接一个 TMDB 硬编码 | 不可扩展；否 |
| 外部独立服务 + FastStrm 只做队列 | 运维成本高；P0 先内置，sidecar 作为扩展 |
