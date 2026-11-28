import { useEffect, useMemo, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, Search, Sparkles, SkipForward, GitCompare } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  COMPARE_FIELDS,
  MEDIA_TYPE_LABELS,
  SCRAPE_STATUS_LABELS,
  SCRAPE_STATUS_STYLES,
  type ScrapeCandidate,
  type ScrapeCompareResult,
  type ScrapeDetail,
  type ScrapeItem,
  type ScrapeSearchResult,
} from "./types";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  item: ScrapeItem | null;
  onChanged: () => void;
}

function deriveCandidates(detail: ScrapeDetail | null): ScrapeCandidate[] {
  if (!detail?.raw) return [];
  const seen = new Set<string>();
  const out: ScrapeCandidate[] = [];
  for (const payload of Object.values(detail.raw)) {
    for (const c of payload.candidates || []) {
      const key = `${c.provider}:${c.id}`;
      if (seen.has(key)) continue;
      seen.add(key);
      out.push(c);
    }
  }
  return out.sort((a, b) => (b.score || 0) - (a.score || 0));
}

export function ScrapeDetailDialog({ open, onOpenChange, item, onChanged }: Props) {
  const [detail, setDetail] = useState<ScrapeDetail | null>(null);
  const [candidates, setCandidates] = useState<ScrapeCandidate[]>([]);
  const [selected, setSelected] = useState<ScrapeCandidate | null>(null);
  const [loading, setLoading] = useState(false);
  const [searching, setSearching] = useState(false);
  const [applying, setApplying] = useState(false);
  const [overwrite, setOverwrite] = useState(false);
  const [writeImages, setWriteImages] = useState(true);
  const [error, setError] = useState("");
  const [compare, setCompare] = useState<ScrapeCompareResult | null>(null);
  const [fieldSelections, setFieldSelections] = useState<Record<string, string>>({});
  const [comparing, setComparing] = useState(false);

  useEffect(() => {
    if (!open || !item) return;
    let cancelled = false;
    setLoading(true);
    setError("");
    setCandidates([]);
    setSelected(null);
    setCompare(null);
    setFieldSelections({});
    axiosInstance
      .get<ScrapeDetail>("/api/scrape/item", { params: { id: item.id } })
      .then((res) => {
        if (cancelled) return;
        setDetail(res.data);
        const list = deriveCandidates(res.data);
        setCandidates(list);
        setSelected(list[0] || null);
      })
      .catch((e) => {
        if (!cancelled) setError(e?.response?.data?.error || "读取条目失败");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, item]);

  const current = detail?.item || item;
  const rawErrors = useMemo(() => {
    if (!detail?.raw) return [];
    return Object.entries(detail.raw)
      .map(([provider, payload]) => (payload.error ? `${provider}: ${payload.error}` : ""))
      .filter(Boolean);
  }, [detail]);

  const handleSearch = async () => {
    if (!current) return;
    setSearching(true);
    setError("");
    try {
      const res = await axiosInstance.post<ScrapeSearchResult>("/api/scrape/search", { id: current.id });
      setCandidates(res.data.candidates || []);
      setSelected(res.data.candidates?.[0] || null);
      setCompare(null);
      setFieldSelections({});
      if (res.data.item) {
        setDetail((prev) => (prev ? { ...prev, item: res.data.item } : prev));
      }
      if (!res.data.candidates?.length) {
        toast.info("没有找到候选，请检查标题/年份或来源配置");
      }
      onChanged();
    } catch (e: any) {
      setError(e?.response?.data?.error || "搜索失败");
    } finally {
      setSearching(false);
    }
  };

  const handleCompare = async () => {
    if (!current) return;
    setComparing(true);
    setError("");
    try {
      const res = await axiosInstance.post<ScrapeCompareResult>("/api/scrape/compare", {
        id: current.id,
      });
      setCompare(res.data);
      const initial: Record<string, string> = {};
      Object.entries(res.data.fields || {}).forEach(([field, info]) => {
        initial[field] = info.selected;
      });
      setFieldSelections(initial);
      if (res.data.errors?.length) {
        toast.info(`部分来源失败：${res.data.errors.length} 个`);
      }
    } catch (e: any) {
      setError(e?.response?.data?.error || "多源对比失败");
    } finally {
      setComparing(false);
    }
  };

  const handleApply = async () => {
    if (!current || !selected) return;
    setApplying(true);
    setError("");
    try {
      const res = await axiosInstance.post<{ item: ScrapeItem }>("/api/scrape/apply", {
        id: current.id,
        provider: selected.provider,
        candidateId: selected.id,
        overwrite,
        writeImages,
        fieldSources: compare ? fieldSelections : undefined,
      });
      if (res.data.item?.status === "matched") {
        toast.info("仅预览：未写入文件");
      } else {
        toast.success("已写入 NFO/图片");
      }
      onChanged();
      onOpenChange(false);
    } catch (e: any) {
      setError(e?.response?.data?.error || "写入失败");
    } finally {
      setApplying(false);
    }
  };

  const handleSkip = async () => {
    if (!current) return;
    try {
      await axiosInstance.post("/api/scrape/skip", { id: current.id });
      toast.success("已跳过");
      onChanged();
      onOpenChange(false);
    } catch (e: any) {
      setError(e?.response?.data?.error || "操作失败");
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="w-[calc(100vw-2rem)] max-w-none sm:max-w-5xl max-h-[88vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Sparkles className="h-4 w-4" />
            刮削详情
          </DialogTitle>
          <DialogDescription className="break-all">{current?.strmPath || "-"}</DialogDescription>
        </DialogHeader>

        {loading ? (
          <div className="flex items-center justify-center py-16 text-muted-foreground">
            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            加载中…
          </div>
        ) : current ? (
          <div className="grid gap-4 md:grid-cols-[260px_1fr]">
            <div className="space-y-3">
              <div className="overflow-hidden rounded-md border bg-muted">
                {selected?.posterUrl ? (
                  <img
                    src={selected.posterUrl}
                    alt={selected.title}
                    className="aspect-[2/3] w-full object-cover"
                    loading="lazy"
                  />
                ) : (
                  <div className="flex aspect-[2/3] items-center justify-center px-4 text-center text-sm text-muted-foreground">
                    暂无海报
                  </div>
                )}
              </div>
              <div className="space-y-1 text-sm">
                <div className="flex items-center gap-2">
                  <Badge className={SCRAPE_STATUS_STYLES[current.status] || ""} variant="secondary">
                    {SCRAPE_STATUS_LABELS[current.status] || current.status}
                  </Badge>
                  <span className="text-muted-foreground">
                    {MEDIA_TYPE_LABELS[current.mediaType] || current.mediaType}
                  </span>
                </div>
                <div className="font-medium">{current.title || "-"}</div>
                <div className="text-muted-foreground">
                  {[current.year, current.season ? `S${current.season}` : "", current.episode ? `E${current.episode}` : "", current.code]
                    .filter(Boolean)
                    .join(" · ") || "-"}
                </div>
                {current.nfoPath ? (
                  <div className="break-all text-xs text-muted-foreground">NFO: {current.nfoPath}</div>
                ) : null}
              </div>
              <div className="flex flex-wrap gap-2">
                <Button size="sm" onClick={handleSearch} disabled={searching}>
                  {searching ? <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" /> : <Search className="mr-1 h-3.5 w-3.5" />}
                  搜索候选
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={handleCompare}
                  disabled={comparing || candidates.length === 0}
                >
                  {comparing ? (
                    <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <GitCompare className="mr-1 h-3.5 w-3.5" />
                  )}
                  多源对比
                </Button>
                <Button size="sm" variant="outline" onClick={handleSkip}>
                  <SkipForward className="mr-1 h-3.5 w-3.5" />
                  跳过
                </Button>
              </div>
            </div>

            <div className="space-y-3">
              {error ? (
                <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                  {error}
                </div>
              ) : null}
              {rawErrors.length > 0 ? (
                <div className="rounded-md border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
                  {rawErrors.map((e) => (
                    <div key={e}>{e}</div>
                  ))}
                </div>
              ) : null}

              <div className="text-sm font-medium">候选（{candidates.length}）</div>
              {candidates.length === 0 ? (
                <div className="rounded-md border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
                  还没有候选，点击「搜索候选」按标题/番号检索。
                </div>
              ) : (
                <div className="max-h-[46vh] space-y-2 overflow-y-auto pr-1">
                  {candidates.map((c) => {
                    const active = selected?.provider === c.provider && selected?.id === c.id;
                    return (
                      <button
                        key={`${c.provider}:${c.id}`}
                        type="button"
                        onClick={() => setSelected(c)}
                        className={`flex w-full gap-3 rounded-md border p-3 text-left transition-colors ${
                          active ? "border-primary bg-primary/5" : "hover:bg-muted/50"
                        }`}
                      >
                        {c.posterUrl ? (
                          <img
                            src={c.posterUrl}
                            alt={c.title}
                            className="h-24 w-16 shrink-0 rounded object-cover"
                            loading="lazy"
                          />
                        ) : (
                          <div className="flex h-24 w-16 shrink-0 items-center justify-center rounded bg-muted text-xs text-muted-foreground">
                            无图
                          </div>
                        )}
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <Badge variant="outline">{c.provider}</Badge>
                            {typeof c.score === "number" ? (
                              <span className="text-xs text-muted-foreground">
                                {(c.score * 100).toFixed(0)}%
                              </span>
                            ) : null}
                          </div>
                          <div className="mt-1 truncate font-medium">{c.title}</div>
                          <div className="text-xs text-muted-foreground">
                            {[c.year, c.code, c.originalTitle].filter(Boolean).join(" · ") || "-"}
                          </div>
                          {c.overview ? (
                            <div className="mt-1 line-clamp-2 text-xs text-muted-foreground">{c.overview}</div>
                          ) : null}
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}

              {compare ? (
                <div className="space-y-2 rounded-md border p-3">
                  <div className="flex items-center justify-between gap-2">
                    <div className="text-sm font-medium">字段来源对比</div>
                    <Button size="sm" variant="ghost" onClick={handleCompare} disabled={comparing}>
                      重新对比
                    </Button>
                  </div>
                  {compare.errors?.length ? (
                    <div className="text-xs text-amber-600">
                      {compare.errors.join("；")}
                    </div>
                  ) : null}
                  <div className="max-h-64 divide-y overflow-y-auto">
                    {COMPARE_FIELDS.filter((f) => compare.fields[f.key]).map((f) => {
                      const info = compare.fields[f.key];
                      const selectedProvider = fieldSelections[f.key] || info.selected;
                      return (
                        <div
                          key={f.key}
                          className="grid grid-cols-[72px_110px_1fr] items-center gap-2 py-1.5"
                        >
                          <span className="text-xs text-muted-foreground">{f.label}</span>
                          <Select
                            value={selectedProvider}
                            onValueChange={(v) =>
                              setFieldSelections((prev) => ({ ...prev, [f.key]: v }))
                            }
                          >
                            <SelectTrigger className="h-7 text-xs">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {compare.order
                                .filter((pid) => info.sources[pid])
                                .map((pid) => (
                                  <SelectItem key={pid} value={pid}>
                                    {pid}
                                  </SelectItem>
                                ))}
                            </SelectContent>
                          </Select>
                          <span
                            className="truncate text-xs"
                            title={info.sources[selectedProvider] || ""}
                          >
                            {info.sources[selectedProvider] || "-"}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                </div>
              ) : null}

              <div className="flex flex-wrap items-center gap-4 rounded-md border p-3">
                <div className="flex items-center gap-2">
                  <Checkbox
                    id="scrape-overwrite"
                    checked={overwrite}
                    onCheckedChange={(v) => setOverwrite(v === true)}
                  />
                  <Label htmlFor="scrape-overwrite" className="text-sm">
                    覆盖已有 NFO
                  </Label>
                </div>
                <div className="flex items-center gap-2">
                  <Checkbox
                    id="scrape-images"
                    checked={writeImages}
                    onCheckedChange={(v) => setWriteImages(v === true)}
                  />
                  <Label htmlFor="scrape-images" className="text-sm">
                    同时下载图片
                  </Label>
                </div>
              </div>
            </div>
          </div>
        ) : (
          <div className="py-10 text-center text-sm text-muted-foreground">条目不存在</div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
          <Button onClick={handleApply} disabled={!selected || applying || loading}>
            {applying ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : null}
            应用并写入 NFO
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
