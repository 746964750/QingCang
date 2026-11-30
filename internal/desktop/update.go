package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
)

// UpdateStatus is what the settings panel and tray need to know about the
// current update channel.
type UpdateStatus struct {
	Enabled        bool   `json:"enabled"`
	Available      bool   `json:"available"`
	CurrentVersion string `json:"currentVersion"`
	Version        string `json:"version"`
	Notes          string `json:"notes"`
}

// CheckForUpdates asks the configured update source for a newer version.
// A disabled updater is not an error: development builds and package-managed
// installs simply have nothing to check.
func (d *Desktop) CheckForUpdates() (UpdateStatus, error) {
	status := UpdateStatus{
		Enabled:        mygo.Updater.Enabled(),
		CurrentVersion: mygo.App.Version(),
	}
	if !status.Enabled {
		return status, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	update, err := mygo.Updater.Check(ctx)
	if err != nil {
		return status, fmt.Errorf("desktop: check updates: %w", err)
	}
	if update == nil {
		return status, nil
	}
	d.updateMu.Lock()
	d.pendingUpdate = update
	d.updateMu.Unlock()
	status.Available = true
	status.Version = update.Version
	status.Notes = update.Notes
	return status, nil
}

// InstallUpdate downloads and installs the pending update, then relaunches
// the app. It re-checks when the user clicks install without a prior check.
func (d *Desktop) InstallUpdate() error {
	d.updateMu.Lock()
	pending := d.pendingUpdate
	d.updateMu.Unlock()
	if pending == nil {
		status, err := d.CheckForUpdates()
		if err != nil {
			return err
		}
		if !status.Available {
			return fmt.Errorf("desktop: 没有可安装的更新")
		}
		d.updateMu.Lock()
		pending = d.pendingUpdate
		d.updateMu.Unlock()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := pending.Install(ctx, nil); err != nil {
		return fmt.Errorf("desktop: install update: %w", err)
	}
	mygo.App.Relaunch()
	return nil
}

// checkUpdatesFromTray reports the result as a notification, since the tray
// menu has no dialog of its own.
func (d *Desktop) checkUpdatesFromTray() {
	status, err := d.CheckForUpdates()
	title := "检查更新"
	var body string
	switch {
	case err != nil:
		body = "检查失败：" + err.Error()
	case !status.Enabled:
		body = "当前构建未启用自动更新"
	case status.Available:
		body = fmt.Sprintf("发现新版本 %s，点击打开窗口安装", status.Version)
	default:
		body = "已是最新版本 " + status.CurrentVersion
	}
	_ = d.Notify(title, body, "")
}
