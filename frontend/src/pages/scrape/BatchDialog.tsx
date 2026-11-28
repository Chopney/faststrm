import { useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, Play } from "lucide-react";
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { ScrapeBatchRequest, ScrapeJob } from "./types";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onStarted: (job: ScrapeJob) => void;
}

export function ScrapeBatchDialog({ open, onOpenChange, onStarted }: Props) {
  const [mode, setMode] = useState<"auto" | "search">("auto");
  const [limit, setLimit] = useState("200");
  const [overwrite, setOverwrite] = useState(false);
  const [writeImages, setWriteImages] = useState(true);
  const [starting, setStarting] = useState(false);

  const handleStart = async () => {
    setStarting(true);
    try {
      const body: ScrapeBatchRequest = {
        mode,
        limit: Math.max(1, Math.min(2000, Number(limit) || 200)),
        overwrite,
        writeImages,
      };
      const res = await axiosInstance.post<ScrapeJob>("/api/scrape/jobs", body);
      toast.success("批量任务已创建");
      onStarted(res.data);
      onOpenChange(false);
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "创建批量任务失败");
    } finally {
      setStarting(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>批量刮削</DialogTitle>
          <DialogDescription>
            对 pending/matched 条目依次搜索；自动模式会按置信度阈值应用最高分候选。
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="space-y-2">
            <Label>模式</Label>
            <Select value={mode} onValueChange={(v) => setMode(v as "auto" | "search")}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="auto">搜索并自动应用</SelectItem>
                <SelectItem value="search">仅搜索，人工确认</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div className="space-y-2">
            <Label htmlFor="batch-limit">本次最多处理</Label>
            <Input
              id="batch-limit"
              type="number"
              min={1}
              max={2000}
              value={limit}
              onChange={(e) => setLimit(e.target.value)}
            />
          </div>

          <div className="flex flex-wrap gap-5">
            <div className="flex items-center gap-2">
              <Checkbox
                id="batch-overwrite"
                checked={overwrite}
                onCheckedChange={(v) => setOverwrite(v === true)}
              />
              <Label htmlFor="batch-overwrite">覆盖已有 NFO</Label>
            </div>
            <div className="flex items-center gap-2">
              <Checkbox
                id="batch-images"
                checked={writeImages}
                onCheckedChange={(v) => setWriteImages(v === true)}
              />
              <Label htmlFor="batch-images">同时下载图片</Label>
            </div>
          </div>
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={handleStart} disabled={starting}>
            {starting ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <Play className="mr-1 h-4 w-4" />}
            开始
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
