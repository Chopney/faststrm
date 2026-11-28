import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Library, Loader2, RefreshCw, Search } from "lucide-react";
import { Badge } from "@/components/ui/badge";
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
import {
  SCRAPE_STATUS_LABELS,
  SCRAPE_STATUS_STYLES,
  type ScrapeStatus,
} from "@/pages/scrape/types";
import { LibraryEditDialog } from "./EditDialog";
import type { LibraryItem, LibraryResponse } from "./types";

function formatUpdated(ms?: number): string {
  if (!ms) return "";
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function displayPath(item: LibraryItem["item"]): string {
  const root = (item.root || "").replace(/[\\/]+$/, "");
  if (root && item.strmPath.startsWith(root)) {
    return item.strmPath.slice(root.length).replace(/^[\\/]+/, "");
  }
  return item.strmPath;
}

export default function LibraryPage() {
  const [items, setItems] = useState<LibraryItem[]>([]);
  const [total, setTotal] = useState(0);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState<"all" | ScrapeStatus>("all");
  const [sortBy, setSortBy] = useState<"updated" | "created">("updated");
  const [sinceRange, setSinceRange] = useState<"all" | "1d" | "7d" | "30d">("all");
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<LibraryItem | null>(null);
  const [editOpen, setEditOpen] = useState(false);

  const PAGE_SIZE = 60;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const sinceMs =
        sinceRange === "1d"
          ? Date.now() - 24 * 60 * 60 * 1000
          : sinceRange === "7d"
            ? Date.now() - 7 * 24 * 60 * 60 * 1000
            : sinceRange === "30d"
              ? Date.now() - 30 * 24 * 60 * 60 * 1000
              : undefined;
      const res = await axiosInstance.get<LibraryResponse>("/api/scrape/library", {
        params: {
          q: query.trim() || undefined,
          status: status === "all" ? undefined : status,
          sort: sortBy,
          since: sinceMs,
          limit: PAGE_SIZE,
          offset: (page - 1) * PAGE_SIZE,
        },
      });
      const next = res.data.items || [];
      const nextTotal = res.data.total || 0;
      const pages = Math.max(1, Math.ceil(nextTotal / PAGE_SIZE));
      if (page > pages) {
        setPage(pages);
        return;
      }
      setItems(next);
      setTotal(nextTotal);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "加载媒体库失败");
    } finally {
      setLoading(false);
    }
  }, [query, status, sortBy, sinceRange, page]);

  useEffect(() => {
    setPage(1);
  }, [query, status, sortBy, sinceRange]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">媒体库</h1>
          <p className="text-sm text-muted-foreground">
            点击卡片进入详情，可预览本地海报/背景图、编辑元数据、写 NFO，或从支持的详情链接重新刮削。
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => void load()} disabled={loading}>
            {loading ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <RefreshCw className="mr-1 h-4 w-4" />}
            刷新
          </Button>
          <Button asChild variant="outline">
            <Link to="/scrape">去刮削队列</Link>
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative w-full max-w-xs">
          <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
          <Input
            className="pl-8"
            placeholder="搜索标题 / 番号 / 路径"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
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
        <Select value={sortBy} onValueChange={(v) => setSortBy(v as "updated" | "created")}>
          <SelectTrigger className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="updated">最近更新</SelectItem>
            <SelectItem value="created">最近新增</SelectItem>
          </SelectContent>
        </Select>
        <Select value={sinceRange} onValueChange={(v) => setSinceRange(v as "all" | "1d" | "7d" | "30d")}>
          <SelectTrigger className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部时间</SelectItem>
            <SelectItem value="1d">24 小时</SelectItem>
            <SelectItem value="7d">7 天</SelectItem>
            <SelectItem value="30d">30 天</SelectItem>
          </SelectContent>
        </Select>
        <span className="text-sm text-muted-foreground">共 {total} 条</span>
      </div>

      {loading ? (
        <div className="flex items-center justify-center rounded-md border py-20 text-muted-foreground">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          加载中…
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-md border border-dashed py-20 text-center text-sm text-muted-foreground">
          <Library className="mx-auto mb-2 h-8 w-8" />
          暂无媒体，先到「媒体刮削」扫描本地 STRM。
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
          {items.map((entry) => {
            const meta = entry.metadata;
            const item = entry.item;
            const title = meta?.title || item.title || item.strmPath;
            const code = meta?.code || item.code;
            const year = meta?.year || item.year;
            return (
              <Card
                key={item.id}
                className="flex h-full cursor-pointer flex-col overflow-hidden transition-colors hover:border-primary/40"
                onClick={() => {
                  setSelected(entry);
                  setEditOpen(true);
                }}
              >
                <div className="relative aspect-[2/3] w-full shrink-0 bg-muted">
                  {entry.posterUrl ? (
                    <img
                      src={entry.posterUrl}
                      alt={title}
                      className="h-full w-full object-cover"
                      loading="lazy"
                    />
                  ) : (
                    <div className="flex h-full items-center justify-center px-3 text-center text-sm text-muted-foreground">
                      {title}
                    </div>
                  )}
                  <Badge
                    className={`absolute left-2 top-2 ${SCRAPE_STATUS_STYLES[item.status] || ""}`}
                    variant="secondary"
                  >
                    {SCRAPE_STATUS_LABELS[item.status] || item.status}
                  </Badge>
                </div>
                <CardContent className="flex min-w-0 flex-1 flex-col gap-1.5 p-3">
                  <div className="truncate font-medium" title={title}>
                    {title}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    {[code, year, item.mediaType === "adult" ? "" : item.mediaType]
                      .filter(Boolean)
                      .join(" · ") || "-"}
                  </div>
                  <div className="truncate text-[11px] text-muted-foreground" title={item.strmPath}>
                    {displayPath(item)}
                  </div>
                  <div className="mt-auto flex items-center justify-between gap-2 text-xs text-muted-foreground">
                    <span className="truncate">{item.matchProvider || "-"}</span>
                    <span className="shrink-0">{formatUpdated(item.updatedAt)}</span>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      {!loading && total > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border px-3 py-2">
          <span className="text-sm text-muted-foreground">
            共 {total} 条 · 第 {page} / {totalPages} 页
          </span>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" disabled={page <= 1} onClick={() => setPage(1)}>
              首页
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              下一页
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={page >= totalPages}
              onClick={() => setPage(totalPages)}
            >
              末页
            </Button>
          </div>
        </div>
      ) : null}

      <LibraryEditDialog
        open={editOpen}
        onOpenChange={setEditOpen}
        item={selected}
        onChanged={() => void load()}
      />
    </div>
  );
}
