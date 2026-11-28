package server

import (
	"context"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
	"github.com/wabisabi926/faststrm/internal/service/store"
	"github.com/wabisabi926/faststrm/pkg/logger"
)

// startScrapeScheduler 周期检查 settings.scrape.schedule；到期时创建一个 auto 批量任务。
//
// 只依赖 settings.json 与 scrape.Service，不占用现有 STRM 任务调度器。
func startScrapeScheduler(
	ctx context.Context,
	settingsStore *store.SettingsStore,
	svc *scrape.Service,
	onSaved func(*model.Settings),
) {
	if settingsStore == nil || svc == nil {
		return
	}
	go func() {
		// 启动后先等 10s，避免与 Init/迁移抢资源；之后每分钟检查一次。
		first := time.NewTimer(10 * time.Second)
		defer first.Stop()
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		}

		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			scrapeSchedulerTick(ctx, settingsStore, svc, onSaved, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func scrapeSchedulerTick(
	ctx context.Context,
	settingsStore *store.SettingsStore,
	svc *scrape.Service,
	onSaved func(*model.Settings),
	now time.Time,
) {
	settings, err := settingsStore.ReadSettings()
	if err != nil || settings == nil {
		if err != nil {
			logger.S().Warnf("[ScrapeScheduler] 读取配置失败: %v", err)
		}
		return
	}
	if !settings.Scrape.Enabled || !settings.Scrape.Schedule.Enabled {
		return
	}
	if !scrape.ShouldRunSchedule(settings.Scrape.Schedule, now) {
		return
	}
	if svc.HasActiveBatch() {
		logger.S().Infof("[ScrapeScheduler] 已有批量任务运行，跳过本次计划")
		return
	}

	job, err := svc.StartBatch(ctx, scrape.BatchRequest{
		Mode:        model.ScrapeJobModeAuto,
		Limit:       200,
		Overwrite:   false,
		WriteImages: true,
	})
	if err != nil {
		logger.S().Infof("[ScrapeScheduler] 本次计划未创建任务: %v", err)
	} else {
		logger.S().Infof("[ScrapeScheduler] 已创建自动刮削任务 %s（%d 条）", job.ID, job.Total)
	}

	// 无论是否找到待处理条目都记录本次执行，避免每分钟重复尝试/刷日志。
	saved, uerr := settingsStore.Update(func(s *model.Settings) error {
		s.Scrape.Schedule.LastRunAt = now.UnixMilli()
		s.Scrape.Configured = true
		return nil
	})
	if uerr != nil {
		logger.S().Warnf("[ScrapeScheduler] 记录 LastRunAt 失败: %v", uerr)
		return
	}
	if onSaved != nil {
		onSaved(saved)
	}
}
