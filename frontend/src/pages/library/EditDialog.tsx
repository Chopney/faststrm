import { useEffect, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, Save, Link2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { ScrapeCandidatesPanel } from "./ScrapeCandidatesPanel";
import type { LibraryItem, LibraryMetadata } from "./types";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  item: LibraryItem | null;
  onChanged: () => void;
}

interface FormState {
  title: string;
  originalTitle: string;
  code: string;
  year: string;
  release: string;
  runtime: string;
  rating: string;
  studio: string;
  publisher: string;
  series: string;
  plot: string;
  actors: string;
  directors: string;
  tags: string;
  genres: string;
  posterUrl: string;
  sourceUrl: string;
}

function joinList(values?: string[]): string {
  return (values || []).join(", ");
}

function splitList(value: string): string[] {
  return value
    .split(/[,，]/)
    .map((v) => v.trim())
    .filter(Boolean);
}

function formFrom(item: LibraryItem): FormState {
  const m = item.metadata || {};
  return {
    title: m.title || item.item.title || "",
    originalTitle: m.originalTitle || "",
    code: m.code || item.item.code || "",
    year: m.year ? String(m.year) : item.item.year ? String(item.item.year) : "",
    release: m.release || "",
    runtime: m.runtime ? String(m.runtime) : "",
    rating: m.rating ? String(m.rating) : "",
    studio: m.studio || "",
    publisher: m.publisher || "",
    series: m.series || "",
    plot: m.plot || "",
    actors: joinList(m.actors),
    directors: joinList(m.directors),
    tags: joinList(m.tags),
    genres: joinList(m.genres),
    posterUrl: (m.posterUrls || [])[0] || "",
    sourceUrl: item.sourceUrl || m.sourceUrl || "",
  };
}

export function LibraryEditDialog({ open, onOpenChange, item, onChanged }: Props) {
  const [form, setForm] = useState<FormState | null>(null);
  const [url, setUrl] = useState("");
  const [saving, setSaving] = useState(false);
  const [rescraping, setRescraping] = useState(false);
  const [writeNFO, setWriteNFO] = useState(true);
  const [writeImages, setWriteImages] = useState(true);
  const [overwrite, setOverwrite] = useState(true);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState("");

  useEffect(() => {
    if (!open || !item) return;
    let cancelled = false;
    setForm(formFrom(item));
    setUrl(item.sourceUrl || "");
    setError("");
    setWriteNFO(true);
    setWriteImages(true);
    setOverwrite(true);
    setPreview(`/api/scrape/asset?id=${item.item.id}&type=poster`);
    // 从刮削记录进入时只有 ScrapeItem，补拉完整元数据。
    void axiosInstance
      .get<LibraryItem>("/api/scrape/library/item", { params: { id: item.item.id } })
      .then((res) => {
        if (cancelled) return;
        setForm(formFrom(res.data));
        setUrl(res.data.sourceUrl || "");
      })
      .catch(() => {
        // 尚未保存过元数据时沿用条目基础字段。
      });
    return () => {
      cancelled = true;
    };
  }, [open, item]);

  const reloadItem = async () => {
    if (!item) return;
    try {
      const res = await axiosInstance.get<LibraryItem>("/api/scrape/library/item", {
        params: { id: item.item.id },
      });
      setForm(formFrom(res.data));
      setUrl(res.data.sourceUrl || url);
      onChanged();
    } catch {
      // 元数据已落库，列表刷新由父组件负责。
    }
  };

  const update = (key: keyof FormState, value: string) =>
    setForm((prev) => (prev ? { ...prev, [key]: value } : prev));

  const buildMetadata = (): LibraryMetadata => {
    if (!form || !item) return {};
    const m = item.metadata || {};
    return {
      ...m,
      title: form.title.trim(),
      originalTitle: form.originalTitle.trim(),
      code: form.code.trim(),
      year: Number(form.year) || 0,
      release: form.release.trim(),
      runtime: Number(form.runtime) || 0,
      rating: Number(form.rating) || 0,
      studio: form.studio.trim(),
      publisher: form.publisher.trim(),
      series: form.series.trim(),
      plot: form.plot.trim(),
      actors: splitList(form.actors),
      directors: splitList(form.directors),
      tags: splitList(form.tags),
      genres: splitList(form.genres),
      posterUrls: form.posterUrl.trim() ? [form.posterUrl.trim()] : m.posterUrls || [],
      sourceUrl: form.sourceUrl.trim(),
    };
  };

  const handleRescrape = async () => {
    if (!item || !url.trim()) return;
    setRescraping(true);
    setError("");
    try {
      const res = await axiosInstance.post<LibraryItem>("/api/scrape/item/rescrape", {
        id: item.item.id,
        url: url.trim(),
      });
      if (res.data.metadata) {
        setForm(formFrom(res.data));
        setUrl(res.data.sourceUrl || url.trim());
      }
      toast.success("已从链接获取元数据，可编辑后保存");
      onChanged();
    } catch (e: any) {
      setError(e?.response?.data?.error || "链接刮削失败");
    } finally {
      setRescraping(false);
    }
  };

  const handleSave = async () => {
    if (!item || !form) return;
    if (!form.title.trim()) {
      setError("标题不能为空");
      return;
    }
    setSaving(true);
    setError("");
    try {
      await axiosInstance.put("/api/scrape/item/metadata", {
        id: item.item.id,
        metadata: buildMetadata(),
        writeNfo: writeNFO,
        writeImages,
        overwrite,
      });
      toast.success(writeNFO ? "已保存并写入 NFO" : "元数据已保存");
      onChanged();
      onOpenChange(false);
    } catch (e: any) {
      setError(e?.response?.data?.error || "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="w-[calc(100vw-2rem)] max-w-none sm:max-w-[1000px] max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>媒体详情</DialogTitle>
          <DialogDescription className="break-all">{item?.item.strmPath}</DialogDescription>
        </DialogHeader>

        {form ? (
          <div className="space-y-4">
            <div className="flex flex-wrap gap-3">
              <div className="h-48 w-32 overflow-hidden rounded border bg-muted">
                {preview ? (
                  <img
                    src={preview}
                    alt="preview"
                    className="h-full w-full object-cover"
                    onError={(e) => {
                      e.currentTarget.style.display = "none";
                    }}
                  />
                ) : null}
              </div>
              <div className="flex flex-col gap-2">
                <div className="text-sm font-medium">本地预览</div>
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    variant={preview.includes("type=poster") ? "default" : "outline"}
                    onClick={() => setPreview(`/api/scrape/asset?id=${item?.item.id}&type=poster`)}
                  >
                    海报
                  </Button>
                  <Button
                    size="sm"
                    variant={preview.includes("type=fanart") ? "default" : "outline"}
                    onClick={() => setPreview(`/api/scrape/asset?id=${item?.item.id}&type=fanart`)}
                  >
                    背景图
                  </Button>
                  <Button
                    size="sm"
                    variant={preview.includes("type=thumb") ? "default" : "outline"}
                    onClick={() => setPreview(`/api/scrape/asset?id=${item?.item.id}&type=thumb`)}
                  >
                    缩略图
                  </Button>
                </div>
                <div className="text-xs text-muted-foreground">
                  优先读取本地 poster/fanart/thumb，缺失时按元数据 URL 代理。
                </div>
              </div>
            </div>

            <div className="rounded-md border p-3">
              <Label htmlFor="rescrape-url" className="text-sm">
                从详情链接刮削（仅支持已启用站点）
              </Label>
              <div className="mt-2 flex flex-wrap gap-2">
                <Input
                  id="rescrape-url"
                  className="min-w-[260px] flex-1"
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder="https://www.javbus.com/ABP-123"
                />
                <Button variant="outline" onClick={handleRescrape} disabled={rescraping || !url.trim()}>
                  {rescraping ? (
                    <Loader2 className="mr-1 h-4 w-4 animate-spin" />
                  ) : (
                    <Link2 className="mr-1 h-4 w-4" />
                  )}
                  从链接刮削
                </Button>
              </div>
              <div className="mt-1 text-xs text-muted-foreground">
                支持 JavBus/JavDB/JavLibrary/AVBase/Airav/Jav321/AVSOX/DMM/FC2/FC2PPVDB/ThePornDB/TMDB 的详情页链接。
              </div>
            </div>

            {error ? (
              <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {error}
              </div>
            ) : null}

            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-2 md:col-span-2">
                <Label htmlFor="meta-title">标题</Label>
                <Input id="meta-title" value={form.title} onChange={(e) => update("title", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-original">原名</Label>
                <Input
                  id="meta-original"
                  value={form.originalTitle}
                  onChange={(e) => update("originalTitle", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-code">番号</Label>
                <Input id="meta-code" value={form.code} onChange={(e) => update("code", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-year">年份</Label>
                <Input id="meta-year" type="number" value={form.year} onChange={(e) => update("year", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-release">发行日期</Label>
                <Input id="meta-release" value={form.release} onChange={(e) => update("release", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-runtime">时长（分钟）</Label>
                <Input
                  id="meta-runtime"
                  type="number"
                  value={form.runtime}
                  onChange={(e) => update("runtime", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-rating">评分</Label>
                <Input
                  id="meta-rating"
                  type="number"
                  step="0.1"
                  value={form.rating}
                  onChange={(e) => update("rating", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-studio">片商</Label>
                <Input id="meta-studio" value={form.studio} onChange={(e) => update("studio", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-publisher">发行</Label>
                <Input
                  id="meta-publisher"
                  value={form.publisher}
                  onChange={(e) => update("publisher", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-series">系列</Label>
                <Input id="meta-series" value={form.series} onChange={(e) => update("series", e.target.value)} />
              </div>
              <div className="space-y-2 md:col-span-2">
                <Label htmlFor="meta-plot">简介</Label>
                <Textarea
                  id="meta-plot"
                  rows={3}
                  value={form.plot}
                  onChange={(e) => update("plot", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-actors">演员（逗号分隔）</Label>
                <Input id="meta-actors" value={form.actors} onChange={(e) => update("actors", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-directors">导演（逗号分隔）</Label>
                <Input
                  id="meta-directors"
                  value={form.directors}
                  onChange={(e) => update("directors", e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-tags">标签（逗号分隔）</Label>
                <Input id="meta-tags" value={form.tags} onChange={(e) => update("tags", e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="meta-genres">类型（逗号分隔）</Label>
                <Input id="meta-genres" value={form.genres} onChange={(e) => update("genres", e.target.value)} />
              </div>
              <div className="space-y-2 md:col-span-2">
                <Label htmlFor="meta-poster">海报 URL</Label>
                <Input
                  id="meta-poster"
                  value={form.posterUrl}
                  onChange={(e) => update("posterUrl", e.target.value)}
                />
              </div>
              <div className="space-y-2 md:col-span-2">
                <Label htmlFor="meta-source">来源页面 URL</Label>
                <Input
                  id="meta-source"
                  value={form.sourceUrl}
                  onChange={(e) => update("sourceUrl", e.target.value)}
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-5 rounded-md border p-3">
              <div className="flex items-center gap-2">
                <Checkbox id="edit-write-nfo" checked={writeNFO} onCheckedChange={(v) => setWriteNFO(v === true)} />
                <Label htmlFor="edit-write-nfo">保存时写 NFO</Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="edit-write-images"
                  checked={writeImages}
                  onCheckedChange={(v) => setWriteImages(v === true)}
                />
                <Label htmlFor="edit-write-images">同时下载图片</Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="edit-overwrite"
                  checked={overwrite}
                  onCheckedChange={(v) => setOverwrite(v === true)}
                />
                <Label htmlFor="edit-overwrite">覆盖已有 NFO</Label>
              </div>
            </div>

            {item ? <ScrapeCandidatesPanel itemId={item.item.id} onApplied={reloadItem} /> : null}
          </div>
        ) : (
          <div className="py-10 text-center text-muted-foreground">
            <Loader2 className="mr-2 inline h-4 w-4 animate-spin" />
            加载中…
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
          <Button onClick={handleSave} disabled={saving || !form}>
            {saving ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <Save className="mr-1 h-4 w-4" />}
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
