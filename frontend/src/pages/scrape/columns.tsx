import type { ColumnDef } from "@tanstack/react-table";
import { ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  MEDIA_TYPE_LABELS,
  SCRAPE_STATUS_LABELS,
  SCRAPE_STATUS_STYLES,
  type ScrapeItem,
} from "./types";

function baseName(p: string): string {
  const parts = (p || "").split(/[\\/]/);
  return parts[parts.length - 1] || p;
}

function formatTime(ts?: number): string {
  if (!ts) return "-";
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return "-";
  return d.toLocaleString();
}

export function buildScrapeColumns(onOpen: (item: ScrapeItem) => void): ColumnDef<ScrapeItem>[] {
  return [
    {
      accessorKey: "strmPath",
      header: "文件",
      size: 340,
      cell: ({ row }) => {
        const item = row.original;
        return (
          <div className="min-w-0">
            <div className="truncate font-medium" title={item.strmPath}>
              {baseName(item.strmPath)}
            </div>
            <div className="truncate text-xs text-muted-foreground" title={item.strmPath}>
              {item.strmPath}
            </div>
          </div>
        );
      },
    },
    {
      id: "parsed",
      header: "解析结果",
      size: 220,
      cell: ({ row }) => {
        const item = row.original;
        const meta = [
          item.mediaType === "adult" ? "" : MEDIA_TYPE_LABELS[item.mediaType] || item.mediaType,
          item.year ? String(item.year) : "",
          item.season ? `S${String(item.season).padStart(2, "0")}` : "",
          item.episode ? `E${String(item.episode).padStart(2, "0")}` : "",
          item.code || "",
        ].filter(Boolean);
        return (
          <div className="min-w-0">
            <div className="truncate" title={item.title}>
              {item.title || "-"}
            </div>
            <div className="text-xs text-muted-foreground">{meta.join(" · ") || "-"}</div>
          </div>
        );
      },
    },
    {
      accessorKey: "status",
      header: "状态",
      size: 100,
      cell: ({ row }) => {
        const status = row.original.status;
        return (
          <Badge className={SCRAPE_STATUS_STYLES[status] || ""} variant="secondary">
            {SCRAPE_STATUS_LABELS[status] || status}
          </Badge>
        );
      },
    },
    {
      id: "match",
      header: "匹配来源",
      size: 130,
      cell: ({ row }) => {
        const item = row.original;
        if (!item.matchProvider) return <span className="text-muted-foreground">-</span>;
        return (
          <div>
            <div>{item.matchProvider}</div>
            {typeof item.confidence === "number" && item.confidence > 0 ? (
              <div className="text-xs text-muted-foreground">
                置信度 {(item.confidence * 100).toFixed(0)}%
              </div>
            ) : null}
          </div>
        );
      },
    },
    {
      accessorKey: "updatedAt",
      header: "更新时间",
      size: 160,
      cell: ({ row }) => (
        <span className="text-xs text-muted-foreground">{formatTime(row.original.updatedAt)}</span>
      ),
    },
    {
      id: "actions",
      header: () => <div className="text-right">操作</div>,
      size: 90,
      cell: ({ row }) => (
        <div className="text-right">
          <Button size="sm" variant="outline" onClick={() => onOpen(row.original)}>
            <ExternalLink className="mr-1 h-3.5 w-3.5" />
            详情
          </Button>
        </div>
      ),
    },
  ];
}
