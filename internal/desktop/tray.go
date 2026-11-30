// Package desktop owns the native desktop shell: tray icon, close-to-tray
// and login-item registration.
package desktop

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// Desktop is bound to the page as `Desktop`; `mygo generate` writes its
// typed client into src/mygo.ts.
type Desktop struct {
	win           *mygo.Window
	tray          *mygo.Tray
	autoStartItem *mygo.MenuItem
	quitting      atomic.Bool

	updateMu      sync.Mutex
	pendingUpdate *mygo.Update
}

// New returns the desktop service, ready to bind before the app runs.
func New() *Desktop { return &Desktop{} }

// Attach installs the tray icon and makes closing the window hide it instead
// of quitting. Call it from App.WhenReady, after the window exists.
func (d *Desktop) Attach(win *mygo.Window, icon []byte) error {
	d.win = win

	d.autoStartItem = &mygo.MenuItem{
		Label:   "开机自启",
		Type:    mygo.MenuItemCheckbox,
		Checked: mygo.App.OpenAtLogin(),
	}
	d.autoStartItem.Click = func(item *mygo.MenuItem, _ *mygo.Window) {
		if err := mygo.App.SetOpenAtLogin(item.Checked); err != nil {
			item.SetChecked(!item.Checked)
		}
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { d.Show() }},
		{Label: "检查更新", Click: func(*mygo.MenuItem, *mygo.Window) { go d.checkUpdatesFromTray() }},
		d.autoStartItem,
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { d.Quit() }},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "jijin",
		Icon:    icon,
		ToolTip: "晴仓 · 个人基金管理助手",
		Menu:    menu,
	})
	if err != nil {
		return err
	}
	d.tray = tray

	// Closing the last window would normally quit the app. Keep it alive in
	// the tray; the tray's "退出" item is the only real quit path.
	win.OnClose(func(e *mygo.CloseEvent) {
		if d.quitting.Load() {
			return
		}
		e.PreventDefault()
		win.Hide()
	})

	d.runAutoStartProbe()
	return nil
}

// runAutoStartProbe is the S3 acceptance hook: with JIJIN_S3_AUTOSTART=on or
// off, change the login item, record the result in %TEMP%, then quit. It is
// inert in normal launches.
func (d *Desktop) runAutoStartProbe() {
	mode := os.Getenv("JIJIN_S3_AUTOSTART")
	if mode != "on" && mode != "off" {
		return
	}
	enabled := mode == "on"
	err := mygo.App.SetOpenAtLogin(enabled)
	msg := fmt.Sprintf("mode=%s set=%v openAtLogin=%v err=%v", mode, enabled, mygo.App.OpenAtLogin(), err)
	_ = os.WriteFile(filepath.Join(os.TempDir(), "jijin-s3-autostart.txt"), []byte(msg+"\n"), 0o644)
	go func() {
		time.Sleep(300 * time.Millisecond)
		d.Quit()
	}()
}

// Show brings the main window back from the tray.
func (d *Desktop) Show() {
	if d.win == nil {
		return
	}
	d.win.Show()
	d.win.Focus()
}

// Quit exits the app even though closing the window only hides it.
func (d *Desktop) Quit() {
	d.quitting.Store(true)
	mygo.App.Quit()
}

// OpenURL opens an http(s) link in the system browser instead of navigating
// the trusted application WebView.
func (d *Desktop) OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("desktop: unsupported url %q", raw)
	}
	return mygo.Shell.OpenExternal(raw)
}

// AutoStart reports whether jijin starts when the user logs in.
func (d *Desktop) AutoStart() bool {
	return mygo.App.OpenAtLogin()
}

// SetAutoStart turns the login item on or off. The tray checkbox follows.
func (d *Desktop) SetAutoStart(enabled bool) error {
	if err := mygo.App.SetOpenAtLogin(enabled); err != nil {
		return err
	}
	if d.autoStartItem != nil {
		d.autoStartItem.SetChecked(enabled)
	}
	return nil
}
