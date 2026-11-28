import { useCallback, useEffect, useMemo, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, RefreshCw, Search, Sparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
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
import { buildScrapeColumns } from "./columns";
import { ScrapeDetailDialog } from "./DetailDialog";
import { ScrapeSettingsPanel } from "./SettingsPanel";
import {
  SCRAPE_STATUS_LABELS,
  type ScrapeItem,
  type ScrapeItemsResponse,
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
  const [selected, setSelected] = useState<ScrapeItem | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);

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

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      await Promise.all([loadSettings(), loadItems(), loadStats()]);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "加载刮削数据失败");
    } finally {
      setLoading(false);
    }
  }, [loadSettings, loadItems, loadStats]);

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

  const columns = useMemo(
    () =>
      buildScrapeColumns((item) => {
        setSelected(item);
        setDetailOpen(true);
      }),
    []
  );

  const handleScan = async () => {
    setScanning(true);
    try {
      const res = await axiosInstance.post<ScrapeScanResult>("/api/scrape/scan");
      toast.success(
        `扫描完成：发现 ${res.data.found}，新增 ${res.data.added}，更新 ${res.data.updated}，跳过 ${res.data.skipped}`
      );
      await Promise.all([loadItems(), loadStats()]);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "扫描失败");
    } finally {
      setScanning(false);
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
          <Button onClick={handleScan} disabled={scanning || !settings?.enabled}>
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

      <ScrapeDetailDialog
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
