import { useEffect, useState } from "react";
import axiosInstance from "@/lib/axios";
import { toast } from "sonner";
import { Loader2, Save } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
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
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import {
  NFO_NAMING_LABELS,
  WRITE_POLICY_LABELS,
  type ScrapeProviderConfig,
  type ScrapeSchedule,
  type ScrapeSettings,
  type ScrapeSource,
} from "./types";

interface Props {
  initial: ScrapeSettings;
  sources: ScrapeSource[];
  onSaved: () => void;
}

function providerOf(settings: ScrapeSettings, id: string): ScrapeProviderConfig {
  return (
    settings.providers?.[id] || {
      enabled: false,
      priority: 50,
      language: "",
      apiKey: "",
      token: "",
      baseUrl: "",
    }
  );
}

export function ScrapeSettingsPanel({ initial, sources, onSaved }: Props) {
  const [settings, setSettings] = useState<ScrapeSettings>(initial);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setSettings(initial);
  }, [initial]);

  const update = (patch: Partial<ScrapeSettings>) => setSettings((prev) => ({ ...prev, ...patch }));

  const schedule: ScrapeSchedule =
    settings.schedule || {
      enabled: false,
      mode: "daily",
      intervalMinutes: 1440,
      time: "03:00",
      weekdays: [1, 2, 3, 4, 5],
    };

  const updateSchedule = (patch: Partial<ScrapeSchedule>) =>
    setSettings((prev) => ({
      ...prev,
      schedule: { ...schedule, ...patch },
    }));

  const toggleWeekday = (day: number) => {
    const current = schedule.weekdays || [];
    const next = current.includes(day) ? current.filter((d) => d !== day) : [...current, day].sort();
    updateSchedule({ weekdays: next });
  };

  const updateProvider = (id: string, patch: Partial<ScrapeProviderConfig>) => {
    setSettings((prev) => {
      const current = providerOf(prev, id);
      return {
        ...prev,
        providers: {
          ...(prev.providers || {}),
          [id]: { ...current, ...patch },
        },
      };
    });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await axiosInstance.post("/api/scrape/settings", {
        ...settings,
        roots: settings.roots || [],
        providers: settings.providers || {},
      });
      toast.success("刮削设置已保存");
      onSaved();
    } catch (e: any) {
      toast.error(e?.response?.data?.error || "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle>基础设置</CardTitle>
          <CardDescription>
            扫描本地媒体根目录下的 .strm；写出的 NFO/图片与 STRM 同目录，由 Emby 读取。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Checkbox
              id="scrape-enabled"
              checked={settings.enabled}
              onCheckedChange={(v) => update({ enabled: v === true })}
            />
            <Label htmlFor="scrape-enabled">启用媒体刮削</Label>
          </div>

          <div className="space-y-2">
            <Label htmlFor="scrape-roots">扫描根目录（一行一个，绝对路径）</Label>
            <Textarea
              id="scrape-roots"
              rows={4}
              value={(settings.roots || []).join("\n")}
              onChange={(e) =>
                update({
                  roots: e.target.value
                    .split("\n")
                    .map((s) => s.trim())
                    .filter(Boolean),
                })
              }
              placeholder="/mnt/media/movies&#10;/mnt/media/tv"
            />
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2">
              <Label>写入策略</Label>
              <Select
                value={settings.writePolicy}
                onValueChange={(v) => update({ writePolicy: v as ScrapeSettings["writePolicy"] })}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(WRITE_POLICY_LABELS).map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label>NFO 命名</Label>
              <Select
                value={settings.nfoNaming}
                onValueChange={(v) => update({ nfoNaming: v as ScrapeSettings["nfoNaming"] })}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(NFO_NAMING_LABELS).map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-5">
            <div className="flex items-center gap-2">
              <Checkbox
                id="scrape-images"
                checked={settings.downloadImages}
                onCheckedChange={(v) => update({ downloadImages: v === true })}
              />
              <Label htmlFor="scrape-images">下载海报/背景图</Label>
            </div>
            <div className="flex items-center gap-2">
              <Checkbox
                id="scrape-refresh"
                checked={settings.refreshEmby}
                onCheckedChange={(v) => update({ refreshEmby: v === true })}
              />
              <Label htmlFor="scrape-refresh">写完后刷新 Emby</Label>
            </div>
            <div className="flex items-center gap-2">
              <Label htmlFor="scrape-concurrency" className="text-sm">
                并发
              </Label>
              <Input
                id="scrape-concurrency"
                type="number"
                min={1}
                max={8}
                className="w-20"
                value={settings.concurrency}
                onChange={(e) => update({ concurrency: Number(e.target.value) || 1 })}
              />
            </div>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>自动刮削</CardTitle>
          <CardDescription>
            按计划自动创建 auto 批量任务；只处理 pending/matched，单次最多 200 条。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Checkbox
              id="schedule-enabled"
              checked={schedule.enabled}
              onCheckedChange={(v) => updateSchedule({ enabled: v === true })}
            />
            <Label htmlFor="schedule-enabled">启用自动刮削</Label>
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2">
              <Label>周期</Label>
              <Select
                value={schedule.mode}
                onValueChange={(v) => updateSchedule({ mode: v as ScrapeSchedule["mode"] })}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="interval">按间隔</SelectItem>
                  <SelectItem value="daily">每天</SelectItem>
                  <SelectItem value="weekly">每周</SelectItem>
                </SelectContent>
              </Select>
            </div>

            {schedule.mode === "interval" ? (
              <div className="space-y-2">
                <Label htmlFor="schedule-interval">间隔（分钟，最小 5）</Label>
                <Input
                  id="schedule-interval"
                  type="number"
                  min={5}
                  value={schedule.intervalMinutes}
                  onChange={(e) => updateSchedule({ intervalMinutes: Number(e.target.value) || 5 })}
                />
              </div>
            ) : (
              <div className="space-y-2">
                <Label htmlFor="schedule-time">执行时间</Label>
                <Input
                  id="schedule-time"
                  type="time"
                  value={schedule.time || "03:00"}
                  onChange={(e) => updateSchedule({ time: e.target.value })}
                />
              </div>
            )}
          </div>

          {schedule.mode === "weekly" ? (
            <div className="space-y-2">
              <Label>星期</Label>
              <div className="flex flex-wrap gap-3">
                {["周日", "周一", "周二", "周三", "周四", "周五", "周六"].map((label, day) => (
                  <label key={label} className="flex items-center gap-1.5 text-sm">
                    <Checkbox
                      checked={(schedule.weekdays || []).includes(day)}
                      onCheckedChange={() => toggleWeekday(day)}
                    />
                    {label}
                  </label>
                ))}
              </div>
            </div>
          ) : null}

          {schedule.lastRunAt ? (
            <div className="text-xs text-muted-foreground">
              上次执行：{new Date(schedule.lastRunAt).toLocaleString()}
            </div>
          ) : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>刮削来源</CardTitle>
          <CardDescription>
            内置 TMDB；复杂站点可通过「外部刮削服务」接入（POST /v1/search、/v1/fetch）。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {sources.map((source) => {
            const cfg = providerOf(settings, source.id);
            return (
              <div key={source.id} className="rounded-md border p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <Checkbox
                      id={`source-${source.id}`}
                      checked={cfg.enabled}
                      onCheckedChange={(v) => updateProvider(source.id, { enabled: v === true })}
                    />
                    <Label htmlFor={`source-${source.id}`} className="font-medium">
                      {source.name}
                    </Label>
                    <Badge variant="outline">{source.id}</Badge>
                    {source.missingConfig ? (
                      <Badge className="bg-amber-500/15 text-amber-700 dark:text-amber-300" variant="secondary">
                        待配置
                      </Badge>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-2">
                    <Label htmlFor={`priority-${source.id}`} className="text-xs text-muted-foreground">
                      优先级
                    </Label>
                    <Input
                      id={`priority-${source.id}`}
                      type="number"
                      className="w-20"
                      value={cfg.priority}
                      onChange={(e) => updateProvider(source.id, { priority: Number(e.target.value) || 0 })}
                    />
                  </div>
                </div>

                <div className="mt-3 grid gap-3 md:grid-cols-2">
                  {source.id === "tmdb" ? (
                    <>
                      <div className="space-y-1">
                        <Label htmlFor={`apikey-${source.id}`} className="text-xs">
                          API Key（v3）
                        </Label>
                        <Input
                          id={`apikey-${source.id}`}
                          value={cfg.apiKey || ""}
                          onChange={(e) => updateProvider(source.id, { apiKey: e.target.value })}
                          placeholder="TMDB API Key"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`token-${source.id}`} className="text-xs">
                          Read Access Token（可选）
                        </Label>
                        <Input
                          id={`token-${source.id}`}
                          value={cfg.token || ""}
                          onChange={(e) => updateProvider(source.id, { token: e.target.value })}
                          placeholder="TMDB v4 Token"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`lang-${source.id}`} className="text-xs">
                          语言
                        </Label>
                        <Input
                          id={`lang-${source.id}`}
                          value={cfg.language || ""}
                          onChange={(e) => updateProvider(source.id, { language: e.target.value })}
                          placeholder="zh-CN"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`base-${source.id}`} className="text-xs">
                          API Base URL
                        </Label>
                        <Input
                          id={`base-${source.id}`}
                          value={cfg.baseUrl || ""}
                          onChange={(e) => updateProvider(source.id, { baseUrl: e.target.value })}
                          placeholder="https://api.themoviedb.org/3"
                        />
                      </div>
                    </>
                  ) : ["fc2", "fc2ppvdb", "javbus", "javdb", "avsox", "jav321", "dmm", "javlibrary", "avbase", "airav"].includes(source.id) ? (
                    <>
                      <div className="space-y-1">
                        <Label htmlFor={`base-${source.id}`} className="text-xs">
                          {source.name} Base URL
                        </Label>
                        <Input
                          id={`base-${source.id}`}
                          value={cfg.baseUrl || ""}
                          onChange={(e) => updateProvider(source.id, { baseUrl: e.target.value })}
                          placeholder={source.baseUrl || "https://..."}
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`cookie-${source.id}`} className="text-xs">
                          Cookie（可选）
                        </Label>
                        <Input
                          id={`cookie-${source.id}`}
                          value={cfg.options?.cookie || ""}
                          onChange={(e) =>
                            updateProvider(source.id, {
                              options: { ...(cfg.options || {}), cookie: e.target.value },
                            })
                          }
                          placeholder="站点 Cookie（登录/年龄确认）"
                        />
                      </div>
                      {source.id === "avsox" ? (
                        <div className="space-y-1">
                          <Label htmlFor={`lang-${source.id}`} className="text-xs">
                            语言（cn/tw/ja/en）
                          </Label>
                          <Input
                            id={`lang-${source.id}`}
                            value={cfg.language || ""}
                            onChange={(e) => updateProvider(source.id, { language: e.target.value })}
                            placeholder="cn"
                          />
                        </div>
                      ) : null}
                    </>
                  ) : source.id === "theporndb" ? (
                    <>
                      <div className="space-y-1">
                        <Label htmlFor={`base-${source.id}`} className="text-xs">
                          GraphQL URL
                        </Label>
                        <Input
                          id={`base-${source.id}`}
                          value={cfg.baseUrl || ""}
                          onChange={(e) => updateProvider(source.id, { baseUrl: e.target.value })}
                          placeholder="https://theporndb.net/graphql"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`token-${source.id}`} className="text-xs">
                          API Token
                        </Label>
                        <Input
                          id={`token-${source.id}`}
                          value={cfg.token || ""}
                          onChange={(e) => updateProvider(source.id, { token: e.target.value })}
                          placeholder="ThePornDB API Token"
                        />
                      </div>
                    </>
                  ) : (
                    <>
                      <div className="space-y-1">
                        <Label htmlFor={`base-${source.id}`} className="text-xs">
                          Sidecar Base URL
                        </Label>
                        <Input
                          id={`base-${source.id}`}
                          value={cfg.baseUrl || ""}
                          onChange={(e) => updateProvider(source.id, { baseUrl: e.target.value })}
                          placeholder="http://127.0.0.1:9000"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor={`token-${source.id}`} className="text-xs">
                          Bearer Token（可选）
                        </Label>
                        <Input
                          id={`token-${source.id}`}
                          value={cfg.token || ""}
                          onChange={(e) => updateProvider(source.id, { token: e.target.value })}
                          placeholder="sidecar token"
                        />
                      </div>
                    </>
                  )}
                </div>
              </div>
            );
          })}
          {sources.length === 0 ? (
            <div className="text-sm text-muted-foreground">暂无已注册来源</div>
          ) : null}
        </CardContent>
      </Card>

      <div className="flex justify-end">
        <Button onClick={handleSave} disabled={saving}>
          {saving ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <Save className="mr-1 h-4 w-4" />}
          保存设置
        </Button>
      </div>
    </div>
  );
}
