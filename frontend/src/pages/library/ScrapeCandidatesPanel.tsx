import { useCallback, useEffect, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Check, GitCompare, Loader2, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  COMPARE_FIELDS,
  type ScrapeCandidate,
  type ScrapeCompareResult,
  type ScrapeDetail,
  type ScrapeSearchResult,
} from "@/pages/scrape/types";

interface Props {
  itemId: string;
  onApplied: () => void;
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

function CandidatePoster({ src, title }: { src?: string; title: string }) {
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);
  if (!src || failed) {
    return (
      <div className="mb-1 flex aspect-[2/3] items-center justify-center bg-muted text-xs text-muted-foreground">
        无图
      </div>
    );
  }
  return (
    <div className="relative mb-1 aspect-[2/3] overflow-hidden rounded bg-muted">
      {!loaded ? (
        <div className="absolute inset-0 flex items-center justify-center text-xs text-muted-foreground">
          加载中…
        </div>
      ) : null}
      <img
        src={src}
        alt={title}
        className={`h-full w-full object-cover transition-opacity ${loaded ? "opacity-100" : "opacity-0"}`}
        onLoad={() => setLoaded(true)}
        onError={() => setFailed(true)}
      />
    </div>
  );
}

export function ScrapeCandidatesPanel({ itemId, onApplied }: Props) {
  const [candidates, setCandidates] = useState<ScrapeCandidate[]>([]);
  const [selected, setSelected] = useState<ScrapeCandidate | null>(null);
  const [compare, setCompare] = useState<ScrapeCompareResult | null>(null);
  const [fieldSelections, setFieldSelections] = useState<Record<string, string>>({});
  const [searching, setSearching] = useState(false);
  const [comparing, setComparing] = useState(false);
  const [applying, setApplying] = useState(false);
  const [error, setError] = useState("");

  const hydratePreviews = async (list: ScrapeCandidate[]) => {
    const targets = list.filter((c) => !c.posterUrl).slice(0, 8);
    await Promise.allSettled(
      targets.map(async (c) => {
        try {
          const res = await axiosInstance.post<ScrapeCandidate>("/api/scrape/candidate/preview", {
            id: itemId,
            provider: c.provider,
            candidateId: c.id,
          });
          if (!res.data.posterUrl) return;
          setCandidates((prev) =>
            prev.map((item) =>
              item.provider === c.provider && item.id === c.id
                ? { ...item, posterUrl: res.data.posterUrl }
                : item,
            ),
          );
        } catch {
          // 单个候选没有海报时保持占位。
        }
      }),
    );
  };

  const selectCandidate = (candidate: ScrapeCandidate) => {
    setSelected(candidate);
    if (!candidate.posterUrl) {
      void hydratePreviews([candidate]);
    }
  };

  const load = useCallback(async () => {
    try {
      const res = await axiosInstance.get<ScrapeDetail>("/api/scrape/item", { params: { id: itemId } });
      const list = deriveCandidates(res.data);
      setCandidates(list);
      setSelected(list[0] || null);
      void hydratePreviews(list);
    } catch {
      // 候选加载失败不阻塞元数据编辑。
    }
  }, [itemId]);

  useEffect(() => {
    void load();
    setCompare(null);
    setFieldSelections({});
    setError("");
  }, [load]);

  const handleSearch = async () => {
    setSearching(true);
    setError("");
    try {
      const res = await axiosInstance.post<ScrapeSearchResult>("/api/scrape/search", { id: itemId });
      setCandidates(res.data.candidates || []);
      setSelected(res.data.candidates?.[0] || null);
      setCompare(null);
      setFieldSelections({});
      void hydratePreviews(res.data.candidates || []);
      if (!res.data.candidates?.length) toast.info("没有找到候选");
    } catch (e: any) {
      setError(e?.response?.data?.error || "搜索失败");
    } finally {
      setSearching(false);
    }
  };

  const handleCompare = async () => {
    setComparing(true);
    setError("");
    try {
      const res = await axiosInstance.post<ScrapeCompareResult>("/api/scrape/compare", { id: itemId });
      setCompare(res.data);
      const initial: Record<string, string> = {};
      Object.entries(res.data.fields || {}).forEach(([field, info]) => {
        initial[field] = info.selected;
      });
      setFieldSelections(initial);
    } catch (e: any) {
      setError(e?.response?.data?.error || "多源对比失败");
    } finally {
      setComparing(false);
    }
  };

  const handleApply = async () => {
    if (!selected) return;
    setApplying(true);
    setError("");
    try {
      await axiosInstance.post("/api/scrape/apply", {
        id: itemId,
        provider: selected.provider,
        candidateId: selected.id,
        overwrite: false,
        writeImages: true,
        fieldSources: compare ? fieldSelections : undefined,
      });
      toast.success("已应用候选并写盘");
      onApplied();
    } catch (e: any) {
      setError(e?.response?.data?.error || "应用失败");
    } finally {
      setApplying(false);
    }
  };

  return (
    <div className="space-y-2 rounded-md border p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="text-sm font-medium">刮削候选</div>
        <div className="flex gap-2">
          <Button size="sm" variant="outline" onClick={handleSearch} disabled={searching}>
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
        </div>
      </div>

      {error ? <div className="text-xs text-destructive">{error}</div> : null}

      <div className="flex gap-2 overflow-x-auto pb-1">
        {candidates.map((c) => {
          const active = selected?.provider === c.provider && selected?.id === c.id;
          return (
            <button
              key={`${c.provider}:${c.id}`}
              type="button"
              onClick={() => selectCandidate(c)}
              className={`w-36 shrink-0 rounded border p-2 text-left ${
                active ? "border-primary bg-primary/5" : "hover:bg-muted/50"
              }`}
            >
              <CandidatePoster src={c.posterUrl} title={c.title} />
              <Badge variant="outline">{c.provider}</Badge>
              <div className="mt-1 truncate text-xs">{c.title}</div>
            </button>
          );
        })}
        {candidates.length === 0 ? (
          <div className="py-4 text-xs text-muted-foreground">暂无候选，点击「搜索候选」。</div>
        ) : null}
      </div>

      {compare ? (
        <div className="max-h-52 divide-y overflow-y-auto rounded border p-2">
          {COMPARE_FIELDS.filter((f) => compare.fields[f.key]).map((f) => {
            const info = compare.fields[f.key];
            const selectedProvider = fieldSelections[f.key] || info.selected;
            return (
              <div key={f.key} className="grid grid-cols-[64px_100px_1fr] items-center gap-2 py-1">
                <span className="text-xs text-muted-foreground">{f.label}</span>
                <Select
                  value={selectedProvider}
                  onValueChange={(v) => setFieldSelections((prev) => ({ ...prev, [f.key]: v }))}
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
                <span className="truncate text-xs" title={info.sources[selectedProvider] || ""}>
                  {info.sources[selectedProvider] || "-"}
                </span>
              </div>
            );
          })}
        </div>
      ) : null}

      <div className="flex justify-end">
        <Button size="sm" onClick={handleApply} disabled={!selected || applying}>
          {applying ? <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" /> : <Check className="mr-1 h-3.5 w-3.5" />}
          应用候选并写盘
        </Button>
      </div>
    </div>
  );
}
