package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// trayShutdownTimeout bounds the graceful HTTP shutdown during tray exit.
const trayShutdownTimeout = 5 * time.Second

type trayLoop struct {
	name string
	done <-chan struct{}
}

func (a *trayApp) refreshContext() context.Context {
	a.shutdownMu.Lock()
	defer a.shutdownMu.Unlock()
	if a.shutdownCtx == nil {
		a.shutdownCtx, a.shutdownCancel = context.WithCancel(context.Background())
	}
	return a.shutdownCtx
}

// Register each worker separately. In particular, the menu and paint recorder
// both have to finish before the last lifecycle event is written.
func (a *trayApp) startLoop(name string, run func()) <-chan struct{} {
	a.shutdownMu.Lock()
	defer a.shutdownMu.Unlock()
	if a.shutdownCtx != nil && a.shutdownCtx.Err() != nil {
		return nil
	}
	done := make(chan struct{})
	a.loops = append(a.loops, trayLoop{name, done})
	go func() {
		defer close(done)
		defer recoverBackgroundPanic("tray " + name)
		run()
	}()
	return done
}

func (a *trayApp) markClosing() {
	a.lastMu.Lock()
	a.closing = true
	a.pendingSlot = ""
	a.lastMu.Unlock()
}

func (a *trayApp) isClosing() bool {
	if a == nil {
		return true
	}
	a.lastMu.RLock()
	defer a.lastMu.RUnlock()
	return a.closing
}

func (a *trayApp) stopTrayLoops() {
	a.refreshContext() // Initialize cancellation even when exiting before the first refresh.
	a.shutdownMu.Lock()
	defer a.shutdownMu.Unlock()
	a.shutdownCancel()
	if a.stopCh != nil {
		close(a.stopCh)
	}
}

func (a *trayApp) waitForTrayLoops() error {
	a.shutdownMu.Lock()
	loops := a.loops
	a.shutdownMu.Unlock()

	deadline := time.NewTimer(trayShutdownTimeout)
	defer deadline.Stop()
	for _, loop := range loops {
		select {
		case <-loop.done:
		case <-deadline.C:
			return fmt.Errorf("tray %s did not stop within %s", loop.name, trayShutdownTimeout)
		}
	}
	return nil
}

func (a *trayApp) onExit() {
	// sync.Once also joins concurrent callers until all cleanup has returned.
	a.shutdownOnce.Do(a.performShutdown)
}

func (a *trayApp) performShutdown() {
	nativePopoverSetPaintCallback(nil)
	var shutdownErr error
	runBackgroundStep("tray shutdown begin", func() {
		a.recordLifecycle(lifecycleEvent{Event: "shutdown_begin"})
	})
	a.markClosing()
	runBackgroundStep("tray shutdown signal", a.stopTrayLoops)
	// Refresh/menu loops must stop before their shared evidence and sampler
	// owners are released. This closes the cancellation chain at its source and
	// prevents shutdown_complete from racing an in-flight refresh.
	runBackgroundStep("tray shutdown background loops", func() {
		if err := a.waitForTrayLoops(); err != nil {
			shutdownErr = err
		}
	})
	// Isolate each release so a failing owner cannot skip the rest of shutdown.
	runBackgroundStep("tray shutdown popover", func() {
		nativePopoverSetPaintCallback(nil)
		nativePopoverHide()
		nativePopoverInstallStatusClickFallback("")
		nativePopoverConfigureDashboard("")
	})
	ctx, cancel := context.WithTimeout(context.Background(), trayShutdownTimeout)
	defer cancel()
	runBackgroundStep("tray shutdown http server", func() {
		if a.server == nil {
			return
		}
		if err := a.server.Shutdown(ctx); err != nil && !errors.Is(err, net.ErrClosed) {
			shutdownErr = errors.Join(shutdownErr, err)
			if a.logger != nil {
				a.logger.Printf("server shutdown failed: %v", err)
			}
		}
	})
	runBackgroundStep("tray shutdown live token rate", func() {
		if a.liveTokenRate != nil {
			a.liveTokenRate.stopSampler()
		}
	})
	runBackgroundStep("tray shutdown archive", func() {
		if a.observer != nil && a.observer.evidenceIndex != nil {
			a.observer.evidenceIndex.setEvidenceChangeCallback(nil)
		}
		if a.archiveDone != nil {
			<-a.archiveDone
		}
	})
	runBackgroundStep("tray shutdown trajectory", func() {
		if a.trajectory != nil {
			if err := a.trajectory.Close(); err != nil {
				shutdownErr = errors.Join(shutdownErr, err)
			}
		}
	})
	runBackgroundStep("tray shutdown evidence index", func() {
		if a.observer != nil && a.observer.evidenceIndex != nil {
			a.observer.evidenceIndex.stopIndex()
		}
	})
	runBackgroundStep("tray shutdown system resources", stopSystemResourceSampler)
	event := lifecycleEvent{Event: "shutdown_complete"}
	if shutdownErr != nil {
		event.Error = shutdownErr.Error()
	}
	runBackgroundStep("tray shutdown complete record", func() { a.recordLifecycle(event) })
}
