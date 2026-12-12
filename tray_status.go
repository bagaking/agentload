package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"

	"agentload/internal/snapshot"
	"fyne.io/systray"
)

func (a *trayApp) applyLoadingState() {
	a.updateStatusBox()
	if a.mRefreshNow != nil {
		a.mRefreshNow.SetTitle("Refreshing…")
		a.mRefreshNow.Disable()
	}
	if _, ok := a.cachedSnapshot(); ok {
		return
	}
	if a.mCurrent != nil {
		a.mCurrent.SetTitle("Refreshing snapshot…")
	}
}

func (a *trayApp) applySnapshot(snap snapshot.Snapshot) {
	a.updateStatusBox()

	if a.mCurrent != nil {
		a.mCurrent.SetTitle(fmt.Sprintf(
			"Live field: %d bursts · %d sessions · %d pids",
			snap.Current.ActiveBurstConcurrency,
			snap.Current.SessionConcurrency,
			snap.Current.PIDConcurrency,
		))
	}
	if a.mFocus != nil {
		focus := "No live project focus yet."
		if len(snap.ProjectFocus) > 0 {
			top := snap.ProjectFocus[0]
			focus = fmt.Sprintf(
				"Focus: %s · %dA/%dS/%dP · %.1f%% mapped",
				top.Project,
				top.ActiveBurstCount,
				top.SessionCount,
				top.ProcessCount,
				snap.Summary.MappingCoveragePct,
			)
		}
		a.mFocus.SetTitle(focus)
	}
	if a.mPeak != nil {
		a.mPeak.SetTitle(fmt.Sprintf(
			"Peaks: today %s · 7d %s",
			formatCompactPeak(snap.HistoricPeaks.Today),
			formatCompactPeak(snap.HistoricPeaks.SevenDay),
		))
	}
	if a.mMeta != nil {
		a.mMeta.SetTitle(formatTrayMetaTitle(snap))
	}
	if a.mRefreshNow != nil {
		a.mRefreshNow.SetTitle("Refresh Now")
		a.mRefreshNow.Enable()
	}
}

func (a *trayApp) statusBoxLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	a.updateStatusBox()
	for {
		select {
		case <-ticker.C:
			a.updateStatusBox()
		case <-a.stopCh:
			return
		}
	}
}

func (a *trayApp) updateStatusBox() {
	if a == nil || a.isClosing() {
		return
	}
	snap, _ := a.cachedSnapshot()
	sysRes, ok := latestBackgroundSystemResourceSample()
	if !ok {
		sysRes = snap.SystemResources
	}
	now := time.Now()
	var tps float64 = -1
	if a.liveTokenRate != nil {
		sample := a.liveTokenRate.sample(now)
		if sample.OutputTokensPerSecond != nil {
			tps = *sample.OutputTokensPerSecond
		} else if sample.State == "zero" {
			tps = 0
		}
	}
	payload := formatStatusBoxPayload(snap, sysRes, tps, a.isRefreshing())
	if nativeStatusBoxSupported() {
		nativeStatusBoxUpdate(payload)
	} else {
		icon := renderStatusIcon(snap.Current, payload.Loading)
		systray.SetTemplateIcon(icon, icon)
		if payload.Loading && snap.Current.ActiveBurstConcurrency == 0 && snap.Current.SessionConcurrency == 0 {
			systray.SetTitle("…")
		} else {
			systray.SetTitle(formatStatusTitle(snap))
		}
	}
	if payload.Loading {
		systray.SetTooltip("Agent Load is refreshing\n" + formatTooltip(snap, sysRes, tps))
	} else {
		systray.SetTooltip(formatTooltip(snap, sysRes, tps))
	}
}

type statusBoxPayload struct {
	Row1     string
	Row2     string
	Row1Mask string
	Row2Mask string
	Loading  bool
}

func formatStatusBoxPayload(snap snapshot.Snapshot, sysRes snapshot.SystemResourceSnapshot, tps float64, loading bool) statusBoxPayload {
	row1 := fmt.Sprintf("A%d S%d  %s", snap.Current.ActiveBurstConcurrency, snap.Current.SessionConcurrency, formatMetroResources(sysRes))
	row2 := fmt.Sprintf("%s  %s", formatMetroTPS(tps), formatMetroNetwork(sysRes.NetworkRxBytesPerSec, sysRes.NetworkTxBytesPerSec))
	return statusBoxPayload{
		Row1:     row1,
		Row2:     row2,
		Row1Mask: dimMask(row1),
		Row2Mask: dimMask(row2),
		Loading:  loading,
	}
}

// dimMask marks which runes are metric labels (dimmed in the menubar widget):
// the leading glyph of each whitespace-delimited token, when it is a known
// label. Value glyphs and unit suffixes (k/M/G/B/T) are never token-leading, so
// they stay bright. Output is one byte ('1'/'0') per rune of row.
func dimMask(row string) string {
	const labels = "ASTMD↓↑"
	var b strings.Builder
	atStart := true
	for _, r := range row {
		dim := false
		if r == ' ' {
			atStart = true
		} else {
			dim = atStart && strings.ContainsRune(labels, r)
			atStart = false
		}
		if dim {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func formatMetroResources(sysRes snapshot.SystemResourceSnapshot) string {
	mem := "M--"
	if sysRes.MemoryTotalBytes > 0 {
		mem = fmt.Sprintf("M%.0f%%", sysRes.MemoryUsedPct)
	}
	disk := "D--"
	if sysRes.DiskTotalBytes > 0 {
		disk = fmt.Sprintf("D%.0f%%", sysRes.DiskUsedPct)
	}
	return mem + " " + disk
}

func formatMetroTPS(tps float64) string {
	switch {
	case tps < 0:
		return "T --/s"
	case tps == 0:
		return "T 0/s"
	case tps < 10:
		if tps == float64(int(tps)) {
			return fmt.Sprintf("T %d/s", int(tps))
		}
		return fmt.Sprintf("T %.1f/s", tps)
	case tps < 1000:
		return fmt.Sprintf("T %.0f/s", tps)
	default:
		return fmt.Sprintf("T %.1fk/s", tps/1000)
	}
}

func formatRateUnit(r float64) string {
	switch {
	case r <= 0:
		return "0"
	case r < 1024:
		return fmt.Sprintf("%.0fB", r)
	case r < 1000*1024:
		return fmt.Sprintf("%.0fk", r/1024)
	case r < 1000*1024*1024:
		return fmt.Sprintf("%.1fM", r/(1024*1024))
	default:
		return fmt.Sprintf("%.1fG", r/(1024*1024*1024))
	}
}

func formatMetroNetwork(rx, tx float64) string {
	if rx <= 0 && tx <= 0 {
		return "↓0 ↑0"
	}
	return fmt.Sprintf("↓%s ↑%s", formatRateUnit(rx), formatRateUnit(tx))
}

func formatTrayMetaTitle(snap snapshot.Snapshot) string {
	cacheState := "fresh scan"
	if snap.TranscriptStats.Cached {
		cacheState = "cache hit"
	}
	parts := []string{
		fmt.Sprintf("Updated %s", formatTimestamp(snap.GeneratedAt)),
		cacheState,
		fmt.Sprintf("%d/%d transcripts", snap.TranscriptStats.ParsedFiles, snap.TranscriptStats.ScannedFiles),
		fmt.Sprintf("%d deferred", snap.TranscriptStats.DeferredFiles),
		fmt.Sprintf("%d tail", snap.TranscriptStats.TailParsedFiles),
	}
	if snap.TranscriptStats.HistoricalScanDeferred {
		if snap.TranscriptStats.ForegroundScanLookbackSeconds > 0 {
			parts = append(parts, "foreground "+formatDurationLabel(time.Duration(snap.TranscriptStats.ForegroundScanLookbackSeconds)*time.Second))
		}
		parts = append(parts, "history deferred")
	}
	return strings.Join(parts, " · ")
}

func formatStatusTitle(snap snapshot.Snapshot) string {
	if snap.Current.ActiveBurstConcurrency == 0 && snap.Current.SessionConcurrency == 0 {
		return "Idle"
	}
	return fmt.Sprintf("%dA %dS", snap.Current.ActiveBurstConcurrency, snap.Current.SessionConcurrency)
}

func formatCompactBytes(b uint64, suffix string) string {
	if b == 0 {
		return strings.TrimSpace("-- " + suffix)
	}
	gb := float64(b) / (1024 * 1024 * 1024)
	if gb >= 1024 {
		return strings.TrimSpace(fmt.Sprintf("%.1fT %s", gb/1024, suffix))
	}
	if gb >= 10 {
		return strings.TrimSpace(fmt.Sprintf("%.0fG %s", gb, suffix))
	}
	return strings.TrimSpace(fmt.Sprintf("%.1fG %s", gb, suffix))
}

func capitalizeTool(tool string) string {
	switch strings.ToLower(tool) {
	case "codex":
		return "Codex"
	case "claude":
		return "Claude"
	case "trae":
		return "Trae"
	case "grok":
		return "Grok"
	default:
		return tool
	}
}

func formatTooltip(snap snapshot.Snapshot, sysRes snapshot.SystemResourceSnapshot, tps float64) string {
	var tpsStr string
	if tps >= 0 {
		if tps < 10 {
			tpsStr = fmt.Sprintf("%.1f tok/s", tps)
		} else {
			tpsStr = fmt.Sprintf("%.0f tok/s", tps)
		}
	} else {
		tpsStr = "--"
	}
	memStr := "--"
	if sysRes.MemoryTotalBytes > 0 {
		memStr = fmt.Sprintf("%.0f%%", sysRes.MemoryUsedPct)
	}
	diskStr := "--"
	if sysRes.DiskTotalBytes > 0 {
		diskStr = fmt.Sprintf("%.0f%%", sysRes.DiskUsedPct)
	}
	netStr := formatMetroNetwork(sysRes.NetworkRxBytesPerSec, sysRes.NetworkTxBytesPerSec)

	var lines []string

	// Direct 1-to-1 mapping to menubar items (3 compact lines, never wrap)
	lines = append(lines, fmt.Sprintf("[A]ctive: %d · [S]essions: %d", snap.Current.ActiveBurstConcurrency, snap.Current.SessionConcurrency))
	lines = append(lines, fmt.Sprintf("[M]emory: %s · [D]isk: %s", memStr, diskStr))
	lines = append(lines, fmt.Sprintf("[T]PS: %s · %s", tpsStr, netStr))

	// Top projects
	var projectLines []string
	for i, p := range snap.ProjectFocus {
		if i >= 3 {
			break
		}
		if p.ActiveBurstCount > 0 || p.SessionCount > 0 {
			projectLines = append(projectLines, fmt.Sprintf("  • %s (%dA/%dS)", p.Project, p.ActiveBurstCount, p.SessionCount))
		}
	}
	if len(projectLines) > 0 {
		lines = append(lines, "", "Top Projects:")
		lines = append(lines, projectLines...)
	}

	// Tools, Peaks, Host
	var metaLines []string

	var toolParts []string
	for _, tool := range []string{"codex", "claude", "trae", "grok"} {
		if m, ok := snap.CurrentByTool[tool]; ok && (m.ActiveBurstConcurrency > 0 || m.SessionConcurrency > 0) {
			toolParts = append(toolParts, fmt.Sprintf("%s (%dA/%dS)", capitalizeTool(tool), m.ActiveBurstConcurrency, m.SessionConcurrency))
		}
	}
	if len(toolParts) > 0 {
		metaLines = append(metaLines, fmt.Sprintf("Tools: %s", strings.Join(toolParts, " · ")))
	}

	today := snap.HistoricPeaks.Today
	sevenDay := snap.HistoricPeaks.SevenDay
	if today.ActiveBurstConcurrency.Value > 0 || today.SessionConcurrency.Value > 0 ||
		sevenDay.ActiveBurstConcurrency.Value > 0 || sevenDay.SessionConcurrency.Value > 0 {
		metaLines = append(metaLines, fmt.Sprintf("Peaks: Today %dA/%dS · 7-Day %dA/%dS",
			today.ActiveBurstConcurrency.Value,
			today.SessionConcurrency.Value,
			sevenDay.ActiveBurstConcurrency.Value,
			sevenDay.SessionConcurrency.Value,
		))
	}

	if sysRes.Supported {
		var hostParts []string
		if sysRes.CPUPercent > 0 || sysRes.LoadAverage1 > 0 {
			hostParts = append(hostParts, fmt.Sprintf("CPU %.1f%%", sysRes.CPUPercent))
		}
		if sysRes.MemoryTotalBytes > 0 {
			hostParts = append(hostParts, fmt.Sprintf("RAM %s/%s", formatCompactBytes(sysRes.MemoryUsedBytes, ""), formatCompactBytes(sysRes.MemoryTotalBytes, "")))
		}
		if sysRes.DiskTotalBytes > 0 {
			hostParts = append(hostParts, fmt.Sprintf("Disk %s/%s", formatCompactBytes(sysRes.DiskUsedBytes, ""), formatCompactBytes(sysRes.DiskTotalBytes, "")))
		}
		if len(hostParts) > 0 {
			metaLines = append(metaLines, fmt.Sprintf("Host: %s", strings.Join(hostParts, " · ")))
		}
	}

	metaParts := []string{fmt.Sprintf("Updated %s", formatTimestamp(snap.GeneratedAt))}
	if snap.TranscriptStats.ScannedFiles > 0 {
		cacheState := "fresh scan"
		if snap.TranscriptStats.Cached {
			cacheState = "cache hit"
		}
		metaParts = append(metaParts, fmt.Sprintf("%d transcripts (%s)", snap.TranscriptStats.ScannedFiles, cacheState))
	}
	metaLines = append(metaLines, strings.Join(metaParts, " · "))

	if len(metaLines) > 0 {
		lines = append(lines, "")
		lines = append(lines, metaLines...)
	}

	return strings.Join(lines, "\n")
}

func formatActiveWindowSeconds(seconds int) string {
	if seconds <= 0 {
		return "configured window"
	}
	if seconds%3600 == 0 {
		return fmt.Sprintf("%dh", seconds/3600)
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%ds", seconds)
}

func formatCompactPeak(window snapshot.PeakWindow) string {
	return fmt.Sprintf("%dA/%dS", window.ActiveBurstConcurrency.Value, window.SessionConcurrency.Value)
}

func formatTimestamp(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "--"
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts.Local().Format("15:04:05")
		}
	}
	return raw
}

func renderStatusIcon(metrics snapshot.CurrentMetrics, loading bool) []byte {
	const (
		width    = 18
		height   = 18
		baseline = 14
	)
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	black := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	drawRect := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= 0 && x < width && y >= 0 && y < height {
					img.SetNRGBA(x, y, black)
				}
			}
		}
	}
	drawRect(2, baseline+1, 16, baseline+2)
	if loading {
		for _, x := range []int{4, 8, 12} {
			drawRect(x, baseline-1, x+2, baseline+1)
		}
	} else {
		values := []int{
			metrics.ActiveBurstConcurrency,
			metrics.SessionConcurrency,
			metrics.PIDConcurrency,
		}
		maxValue := 1
		for _, value := range values {
			if value > maxValue {
				maxValue = value
			}
		}
		for i, value := range values {
			h := 3 + (value*8+maxValue-1)/maxValue
			if value == 0 {
				h = 2
			}
			x := 3 + i*4
			drawRect(x, baseline-h, x+2, baseline)
		}
		drawRect(15, 4, 16, 6)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
