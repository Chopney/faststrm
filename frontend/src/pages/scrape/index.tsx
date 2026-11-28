import { useCallback, useEffect, useMemo, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, Play, RefreshCw, Search, Sparkles, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { DataTable } from "@/components/data-table";
import { PageTabs } from "@/components/page-tabs";
import { useTaskEventStream } from "@/lib/sse";
import { buildScrapeColumns } from "./columns";
import { ScrapeBatchDialog } from "./BatchDialog";
import { ScrapeSettingsPanel } from "./SettingsPanel";
import { LibraryEditDialog } from "@/pages/library/EditDialog";
import type { LibraryItem } from "@/pages/library/types";
import {
  SCRAPE_JOB_STATUS_LABELS,
  SCRAPE_STATUS_LABELS,
  type ScrapeItem,
  type ScrapeItemsResponse,
  type ScrapeJob,
  type ScrapeJobsResponse,
  type ScrapeScanResult,
  type ScrapeSettings,
  type ScrapeSettingsResponse,
  type ScrapeSource,
  type ScrapeStats,
  type ScrapeStatus,
} from "./types";

const EMPTY_STATS: ScrapeStats = { total: 0, pending: 0, matched: 0, applied: 0, failed: 0, skipped: 0 };

type Tab = "queue" | "settings";

export default function ScrapePage() {
  const [tab, setTab] = useState<Tab>("queue");
  const [settings, setSettings] = useState<ScrapeSettings | null>(null);
  const [sources, setSources] = useState<ScrapeSource[]>([]);
  const [items, setItems] = useState<ScrapeItem[]>([]);
  const [stats, setStats] = useState<ScrapeStats>(EMPTY_STATS);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<"all" | ScrapeStatus>("all");
  const [loading, setLoading] = useState(true);
  const [scanning, setScanning] = useState(false);
  const [selected, setSelected] = useState<LibraryItem | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);
  const [job, setJob] = useState<ScrapeJob | null>(null);
  const [jobPercent, setJobPercent] = useState(0);
  const [jobDetail, setJobDetail] = useState("");
  const [batchOpen, setBatchOpen] = useState(false);

  const jobActive = job?.status === "queued" || job?.status === "running";

  const loadSettings = useCallback(async () => {
    const res = await axiosInstance.get<ScrapeSettingsResponse>("/api/scrape/settings");
    setSettings(res.data.settings);
    setSources(res.data.sources || []);
  }, []);

  const loadItems = useCallback(async () => {
    const res = await axiosInstance.get<ScrapeItemsResponse>("/api/scrape/items", {
      params: {
        q: search.trim() || undefined,
        status: status === "all" ? undefined : status,
        limit: 500,
      },
    });
    setItems(res.data.items || []);
    setTotal(res.data.total || 0);
  }, [search, status]);

  const loadStats = useCallback(async () => {
    const res = await axiosInstance.get<ScrapeStats>("/api/scrape/stats");
    setStats(res.data);
  }, []);

  const loadJob = useCallback(async () => {
    const res = await axiosInstance.get<ScrapeJobsResponse>("/api/scrape/jobs", { params: { limit: 1 } });
    const latest = res.data.jobs?.[0] || null;
    setJob(latest);
    if (latest) {
      const pct = latest.total > 0 ? (latest.processed / latest.total) * 100 : 0;
      setJobPercent(pct);
      setJobDetail(
        latest.current ||
          (latest.status === "completed"
            ? "任务已完成"
            : latest.status === "failed"
              ? "任务失败"
              : latest.status === "cancelled"
                ? "任务已取消"
                : "等待开始")
      );
    }
  }, []);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      await Promise.all([loadSettings(), loadItems(), loadStats(), loadJob()]);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "加载刮削数据失败");
    } finally {
      setLoading(false);
    }
  }, [loadSettings, loadItems, loadStats, loadJob]);

  useEffect(() => {
    void loadAll();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!loading) {
      void loadItems();
      void loadStats();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search, status]);

  useTaskEventStream(jobActive ? job?.id : undefined, {
    onProgress: (e) => {
      const pct = Number.parseFloat(e.overallPercent || "0");
      if (Number.isFinite(pct)) setJobPercent(pct);
      if (e.stageDetail) setJobDetail(e.stageDetail);
    },
    onLog: (e) => {
      if (e.message) setJobDetail(e.message);
    },
    onComplete: () => {
      void loadJob();
      void loadItems();
      void loadStats();
    },
  });

  const jobId = job?.id;
  useEffect(() => {
    if (!jobId || !jobActive) return;
    const timer = setInterval(async () => {
      try {
        const res = await axiosInstance.get<ScrapeJob>("/api/scrape/job", { params: { id: jobId } });
        setJob(res.data);
        const pct = res.data.total > 0 ? (res.data.processed / res.data.total) * 100 : 0;
        setJobPercent(pct);
        if (res.data.current) setJobDetail(res.data.current);
      } catch {
        // SSE 是主通道；轮询失败不打断页面。
      }
    }, 1500);
    return () => clearInterval(timer);
  }, [jobId, jobActive, loadItems, loadStats]);

  const columns = useMemo(
    () =>
      buildScrapeColumns((item) => {
        setSelected({ item });
        setDetailOpen(true);
      }),
    []
  );

  const handleScan = async () => {
    setScanning(true);
    try {
      const res = await axiosInstance.post<ScrapeScanResult>("/api/scrape/scan");
      toast.success(
        `扫描完成：发现 ${res.data.found}，新增 ${res.data.added}，更新 ${res.data.updated}，导入已有刮削 ${res.data.imported || 0}，跳过 ${res.data.skipped}`
      );
      await Promise.all([loadItems(), loadStats()]);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "扫描失败");
    } finally {
      setScanning(false);
    }
  };

  const handleBatchStarted = (next: ScrapeJob) => {
    setJob(next);
    setJobPercent(0);
    setJobDetail("排队中…");
  };

  const handleCancelJob = async () => {
    if (!job) return;
    try {
      await axiosInstance.post("/api/scrape/job/cancel", { id: job.id });
      toast.info("已请求取消批量任务");
      void loadJob();
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "取消失败");
    }
  };

  const tabs = [
    { id: "queue" as Tab, label: "刮削队列", icon: Sparkles },
    { id: "settings" as Tab, label: "刮削设置" },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">媒体刮削</h1>
          <p className="text-sm text-muted-foreground">
            扫描本地 STRM，按标题/番号匹配来源，写出 NFO 与海报；默认只补缺失，不覆盖已有文件。
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => void loadAll()} disabled={loading}>
            {loading ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <RefreshCw className="mr-1 h-4 w-4" />}
            刷新
          </Button>
          <Button
            variant="outline"
            onClick={() => setBatchOpen(true)}
            disabled={!settings?.enabled || jobActive}
          >
            <Play className="mr-1 h-4 w-4" />
            批量刮削
          </Button>
          <Button onClick={handleScan} disabled={scanning || !settings?.enabled || jobActive}>
            {scanning ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <Search className="mr-1 h-4 w-4" />}
            扫描媒体库
          </Button>
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {[
          { label: "待匹配", value: stats.pending + stats.matched, className: "text-amber-600" },
          { label: "已刮削", value: stats.applied, className: "text-emerald-600" },
          { label: "失败", value: stats.failed, className: "text-red-600" },
          { label: "总计", value: stats.total, className: "" },
        ].map((s) => (
          <Card key={s.label}>
            <CardContent className="flex items-center justify-between p-4">
              <span className="text-sm text-muted-foreground">{s.label}</span>
              <span className={`text-2xl font-semibold ${s.className}`}>{s.value}</span>
            </CardContent>
          </Card>
        ))}
      </div>

      {job ? (
        <Card>
          <CardContent className="space-y-2 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">批量任务</span>
                <Badge variant="secondary">{SCRAPE_JOB_STATUS_LABELS[job.status] || job.status}</Badge>
                <span className="text-xs text-muted-foreground">
                  {job.mode === "auto" ? "搜索并自动应用" : "仅搜索"}
                </span>
              </div>
              {jobActive ? (
                <Button size="sm" variant="outline" onClick={handleCancelJob}>
                  <Square className="mr-1 h-3.5 w-3.5" />
                  取消
                </Button>
              ) : null}
            </div>
            <div className="h-2 w-full overflow-hidden rounded bg-muted">
              <div
                className="h-2 rounded bg-primary transition-all"
                style={{ width: `${Math.max(0, Math.min(100, jobPercent))}%` }}
              />
            </div>
            <div className="text-xs text-muted-foreground">
              {jobDetail || job.current || "等待开始"} · 已处理 {job.processed}/{job.total}（成功 {job.succeeded}
              · 失败 {job.failed} · 跳过 {job.skipped}）
            </div>
            {job.error && !jobActive ? (
              <div className="text-xs text-destructive">{job.error}</div>
            ) : null}
          </CardContent>
        </Card>
      ) : null}

      <PageTabs tabs={tabs} value={tab} onChange={setTab} />

      {tab === "queue" ? (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative w-full max-w-xs">
              <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                className="pl-8"
                placeholder="搜索标题 / 路径 / 番号"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
            <Select value={status} onValueChange={(v) => setStatus(v as "all" | ScrapeStatus)}>
              <SelectTrigger className="w-32">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">全部状态</SelectItem>
                {Object.entries(SCRAPE_STATUS_LABELS).map(([value, label]) => (
                  <SelectItem key={value} value={value}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <span className="text-sm text-muted-foreground">
              共 {total} 条{settings?.enabled ? "" : "（刮削未启用）"}
            </span>
          </div>

          {loading ? (
            <div className="flex items-center justify-center rounded-md border py-16 text-muted-foreground">
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              加载中…
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-md border border-dashed py-16 text-center text-sm text-muted-foreground">
              {settings?.enabled
                ? "队列为空，点击「扫描媒体库」开始。"
                : "刮削未启用：先到「刮削设置」开启并配置根目录。"}
            </div>
          ) : (
            <DataTable columns={columns} data={items} />
          )}
        </div>
      ) : settings ? (
        <ScrapeSettingsPanel
          initial={settings}
          sources={sources}
          onSaved={() => {
            void loadSettings();
            void loadStats();
          }}
        />
      ) : (
        <div className="flex items-center justify-center rounded-md border py-16 text-muted-foreground">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          加载设置…
        </div>
      )}

      <ScrapeBatchDialog
        open={batchOpen}
        onOpenChange={setBatchOpen}
        onStarted={handleBatchStarted}
      />

      <LibraryEditDialog
        open={detailOpen}
        onOpenChange={setDetailOpen}
        item={selected}
        onChanged={() => {
          void loadItems();
          void loadStats();
        }}
      />
    </div>
  );
}
