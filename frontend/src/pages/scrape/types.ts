export type ScrapeStatus = "pending" | "matched" | "applied" | "failed" | "skipped";

export type ScrapeJobStatus = "queued" | "running" | "completed" | "failed" | "cancelled";

export interface ScrapeJob {
  id: string;
  mode: "auto" | "search" | string;
  status: ScrapeJobStatus;
  total: number;
  processed: number;
  succeeded: number;
  failed: number;
  skipped: number;
  current?: string;
  error?: string;
  createdAt?: number;
  updatedAt?: number;
  startedAt?: number;
  endedAt?: number;
}

export interface ScrapeJobsResponse {
  jobs: ScrapeJob[];
}

export interface ScrapeBatchRequest {
  mode: "auto" | "search";
  status?: string;
  limit: number;
  overwrite: boolean;
  writeImages: boolean;
}

export interface ScrapeItem {
  id: string;
  root: string;
  strmPath: string;
  mediaType: string;
  title?: string;
  year?: number;
  season?: number;
  episode?: number;
  code?: string;
  status: ScrapeStatus;
  matchProvider?: string;
  matchId?: string;
  confidence?: number;
  nfoPath?: string;
  posterPath?: string;
  error?: string;
  createdAt?: number;
  updatedAt?: number;
}

export interface ScrapeCandidate {
  provider: string;
  id: string;
  title: string;
  originalTitle?: string;
  contentType?: string;
  year?: number;
  code?: string;
  overview?: string;
  posterUrl?: string;
  score?: number;
}

export interface ScrapeStats {
  total: number;
  pending: number;
  matched: number;
  applied: number;
  failed: number;
  skipped: number;
}

export interface ScrapeProviderConfig {
  enabled: boolean;
  priority: number;
  language?: string;
  apiKey?: string;
  token?: string;
  baseUrl?: string;
  options?: Record<string, string>;
}

export interface ScrapeSettings {
  configured?: boolean;
  enabled: boolean;
  roots: string[];
  writePolicy: "fill_missing" | "overwrite" | "preview_only";
  nfoNaming: "auto" | "folder" | "per_file";
  downloadImages: boolean;
  imageTypes: string[];
  autoSearch: boolean;
  autoApply: boolean;
  autoApplyThreshold: number;
  concurrency: number;
  refreshEmby: boolean;
  schedule: ScrapeSchedule;
  providers: Record<string, ScrapeProviderConfig>;
}

export interface ScrapeSchedule {
  enabled: boolean;
  mode: "interval" | "daily" | "weekly";
  intervalMinutes: number;
  time: string;
  weekdays: number[];
  lastRunAt?: number;
}

export interface ScrapeSource {
  id: string;
  name: string;
  version: string;
  capabilities: string[];
  contentTypes: string[];
  fields: string[];
  rateLimit?: number;
  enabled: boolean;
  priority: number;
  language?: string;
  baseUrl?: string;
  apiKeySet: boolean;
  tokenSet: boolean;
  missingConfig: boolean;
}

export interface ScrapeItemsResponse {
  items: ScrapeItem[];
  total: number;
}

export interface ScrapeSettingsResponse {
  settings: ScrapeSettings;
  sources: ScrapeSource[];
}

export interface ScrapeDetail {
  item: ScrapeItem;
  raw?: Record<string, { candidates?: ScrapeCandidate[]; error?: string }>;
}

export interface ScrapeSearchResult {
  item: ScrapeItem;
  candidates: ScrapeCandidate[];
  errors?: string[];
}

export interface ScrapeCompareField {
  selected: string;
  sources: Record<string, string>;
}

export interface ScrapeCompareResult {
  item: ScrapeItem;
  order: string[];
  sources: Record<string, Record<string, unknown>>;
  fields: Record<string, ScrapeCompareField>;
  merged: Record<string, unknown>;
  errors?: string[];
}

export interface ScrapeApplyResult {
  item: ScrapeItem;
  result: {
    nfoPath?: string;
    imagePaths?: string[];
    skipped?: boolean;
  };
}

export interface ScrapeScanResult {
  found: number;
  added: number;
  updated: number;
  skipped: number;
  imported?: number;
}

export const SCRAPE_STATUS_LABELS: Record<ScrapeStatus, string> = {
  pending: "待匹配",
  matched: "已匹配",
  applied: "已刮削",
  failed: "失败",
  skipped: "已跳过",
};

export const SCRAPE_STATUS_STYLES: Record<ScrapeStatus, string> = {
  pending: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
  matched: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
  applied: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300",
  failed: "bg-red-500/15 text-red-700 dark:text-red-300",
  skipped: "bg-muted text-muted-foreground",
};

export const MEDIA_TYPE_LABELS: Record<string, string> = {
  movie: "电影",
  tvshow: "剧集",
  episode: "单集",
};

export const WRITE_POLICY_LABELS: Record<string, string> = {
  fill_missing: "只补缺失",
  overwrite: "覆盖已有",
  preview_only: "仅预览",
};

export const NFO_NAMING_LABELS: Record<string, string> = {
  auto: "自动",
  folder: "目录级（movie.nfo / poster.jpg）",
  per_file: "文件级（<文件名>.nfo / <文件名>-poster.jpg）",
};

export const SCRAPE_JOB_STATUS_LABELS: Record<string, string> = {
  queued: "排队中",
  running: "运行中",
  completed: "已完成",
  failed: "失败",
  cancelled: "已取消",
};

export const COMPARE_FIELDS: Array<{ key: string; label: string }> = [
  { key: "title", label: "标题" },
  { key: "originalTitle", label: "原名" },
  { key: "year", label: "年份" },
  { key: "release", label: "发行日期" },
  { key: "runtime", label: "时长" },
  { key: "rating", label: "评分" },
  { key: "studio", label: "片商" },
  { key: "publisher", label: "发行" },
  { key: "series", label: "系列" },
  { key: "code", label: "番号" },
  { key: "directors", label: "导演" },
  { key: "actors", label: "演员" },
  { key: "tags", label: "标签" },
  { key: "genres", label: "类型" },
  { key: "poster", label: "海报" },
  { key: "fanart", label: "背景图" },
  { key: "thumb", label: "缩略图" },
];
