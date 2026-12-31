package main

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"spellcast"
	"spellcast/internal/config"
	"spellcast/internal/llm"
	"spellcast/internal/platform"
	"spellcast/internal/usage"
)

// notifier shows desktop notifications for events the user must see
// (for example "no API key").
type notifier struct {
	svc *notifications.NotificationService
}

func newNotifier() *notifier {
	return &notifier{svc: notifications.New()}
}

// Notify shows a notification. Failures are logged, never fatal.
func (n *notifier) Notify(id, title, body string) {
	err := n.svc.SendNotification(notifications.NotificationOptions{ID: id, Title: title, Body: body})
	if err != nil {
		slog.Warn("notification failed", "id", id, "title", title, "err", err)
	}
}

// NotifyNoKey tells the user that requests to a provider cannot work yet.
func (n *notifier) NotifyNoKey(provider string, err error) {
	id := "no-api-key-" + provider
	if errors.Is(err, llm.ErrNoAPIKey) {
		n.Notify(id, fmt.Sprintf("Spellcast: no API key for %q", provider), "Use the tray menu: Set API key…")
		return
	}
	n.Notify(id, fmt.Sprintf("Spellcast: cannot read the API key for %q", provider), err.Error())
}

// firstStartText tells where Spellcast lives and how to use it.
func firstStartText(l platform.Labels) string {
	return fmt.Sprintf("Spellcast is running in the %s. Select text and press %s1.", l.Home, l.HotkeyPrefix)
}

// noAnswerText is shown for "Show last answer" before the first answer.
func noAnswerText(l platform.Labels) string {
	return fmt.Sprintf("There is no answer yet. Select text and press %s.", l.HotkeyHint)
}

// tray owns the tray icon and its menu.
type tray struct {
	app          *application.App
	icon         *application.SystemTray
	onShowLast   func()
	onSetAPIKey  func()
	onOpenConfig func()
	onReload     func()
	onOpenLog    func()
	onAbout      func()
	onRemove     func()
	onAccess     func()
	labels       platform.Labels

	// mu guards cfg and the usage texts, and serializes menu rebuilds: tray
	// clicks, the usage tracker and the key window call in from different goroutines.
	mu  sync.Mutex
	cfg *config.Config

	// hasKey reports whether requests can work: every provider that the config
	// uses has a key, or needs none. If not, "Set API key…" comes first.
	hasKey func() bool

	// accessMissing reports whether the user must still allow Spellcast to
	// read the selection. If so, the entry for it comes first.
	accessMissing func() bool

	// Running totals, shown as read-only entries once there are any.
	usageToday, usageMonth string

	// Start with the OS: autostart reports the current state, onAutostart changes it.
	autostart   func() bool
	onAutostart func(enabled bool)
}

func newTray(app *application.App, l platform.Labels) *tray {
	t := &tray{app: app, labels: l, icon: app.SystemTray.New()}
	if spellcast.TrayIconIsTemplate {
		t.icon.SetTemplateIcon(spellcast.TrayIcon)
	} else {
		t.icon.SetIcon(spellcast.TrayIcon)
	}
	t.icon.SetTooltip("Spellcast")
	// A left-click opens the same menu as a right-click.
	open := func() {
		t.refreshBeforeOpen()
		t.icon.OpenMenu()
	}
	t.icon.OnClick(open)
	t.icon.OnRightClick(open)
	return t
}

// menuItem is one entry of the tray menu, independent of Wails (unit-tested).
type menuItem struct {
	Label     string
	ID        string // what a click does, see tray.handler
	Bold      bool   // Wails menus have no bold entries; the order alone marks it
	Disabled  bool
	Checkbox  bool
	Checked   bool
	Separator bool
	Sub       []menuItem
}

// actionLine is one configured hotkey for the read-only overview.
type actionLine struct{ Key, Name string }

// menuState is everything the menu depends on.
type menuState struct {
	Actions                []actionLine
	HasKey                 bool
	AccessMissing          bool
	UsageToday, UsageMonth string
	Autostart              *bool // nil if the platform cannot start with the OS
}

var separator = menuItem{Separator: true}

// buildMenu returns the tray menu for s with the texts of l.
func buildMenu(l platform.Labels, s menuState) []menuItem {
	var m []menuItem
	if s.AccessMissing {
		m = append(m, menuItem{Label: "Allow Accessibility…", ID: "access"})
	}
	if !s.HasKey {
		m = append(m, menuItem{Label: "Set API key…", ID: "set-key-top", Bold: true})
	}
	if len(m) > 0 {
		m = append(m, separator)
	}
	if len(s.Actions) == 0 {
		m = append(m, menuItem{Label: "No actions configured", Disabled: true})
	}
	for _, a := range s.Actions {
		m = append(m, menuItem{Label: fmt.Sprintf("%s%s   %s", l.HotkeyPrefix, a.Key, a.Name), Disabled: true})
	}
	m = append(m, separator, menuItem{Label: "Show last answer", ID: "show-last"})
	if s.UsageToday != "" {
		m = append(m, menuItem{Label: "Usage", Sub: []menuItem{
			{Label: s.UsageToday, Disabled: true},
			{Label: s.UsageMonth, Disabled: true},
		}})
	}
	settings := []menuItem{
		{Label: "Set API key…", ID: "set-key"},
		{Label: "Open config", ID: "open-config"},
		{Label: "Reload config", ID: "reload"},
	}
	if s.Autostart != nil {
		settings = append(settings, menuItem{Label: l.Autostart, ID: "autostart", Checkbox: true, Checked: *s.Autostart})
	}
	return append(m, separator,
		menuItem{Label: "Settings", Sub: settings},
		menuItem{Label: "Help", Sub: []menuItem{
			{Label: "Open log", ID: "open-log"},
			{Label: "About Spellcast", ID: "about"},
			{Label: l.RemoveEntry, ID: "remove"},
		}},
		separator,
		menuItem{Label: "Quit", ID: "quit"},
	)
}

// SetConfig rebuilds the menu with the actions of cfg.
func (t *tray) SetConfig(cfg *config.Config) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cfg = cfg
	t.rebuildLocked()
}

// Refresh rebuilds the menu, for example after the API key changed.
func (t *tray) Refresh() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rebuildLocked()
}

// refreshBeforeOpen rebuilds the menu for a click on the icon, because the
// autostart state can change outside Spellcast (Task Manager). It runs on the
// UI thread and must not wait for t.mu: a rebuild on another goroutine holds it
// while it waits for the UI thread. The menu then opens as it is.
func (t *tray) refreshBeforeOpen() {
	if !t.mu.TryLock() {
		return
	}
	defer t.mu.Unlock()
	t.rebuildLocked()
}

// rebuildLocked builds the menu from the current state. t.mu must be held.
func (t *tray) rebuildLocked() {
	if t.cfg == nil {
		return
	}
	s := menuState{
		HasKey:        t.hasKey == nil || t.hasKey(),
		AccessMissing: t.accessMissing != nil && t.accessMissing(),
		UsageToday:    t.usageToday, UsageMonth: t.usageMonth,
	}
	for _, k := range t.cfg.ActionKeys() {
		a, _ := t.cfg.Action(k)
		s.Actions = append(s.Actions, actionLine{Key: k, Name: a.Name})
	}
	if t.autostart != nil {
		on := t.autostart()
		s.Autostart = &on
	}
	menu := t.app.NewMenu()
	t.render(menu, buildMenu(t.labels, s))
	t.icon.SetMenu(menu)
}

func (t *tray) render(menu *application.Menu, items []menuItem) {
	for _, it := range items {
		switch {
		case it.Separator:
			menu.AddSeparator()
		case it.Sub != nil:
			t.render(menu.AddSubmenu(it.Label), it.Sub)
		case it.Checkbox:
			menu.AddCheckbox(it.Label, it.Checked).OnClick(func(ctx *application.Context) {
				slog.Info("tray menu", "entry", it.ID, "enabled", ctx.IsChecked())
				if t.onAutostart != nil {
					t.onAutostart(ctx.IsChecked())
				}
			})
		case it.Disabled:
			menu.Add(it.Label).SetEnabled(false)
		default:
			menu.Add(it.Label).OnClick(click(it.ID, t.handler(it.ID)))
		}
	}
}

// handler returns what a click on the entry with this id does.
func (t *tray) handler(id string) func() {
	switch id {
	case "access":
		return t.onAccess
	case "set-key-top", "set-key":
		return t.onSetAPIKey
	case "show-last":
		return t.onShowLast
	case "open-config":
		return t.onOpenConfig
	case "reload":
		return t.onReload
	case "open-log":
		return t.onOpenLog
	case "about":
		return t.onAbout
	case "remove":
		return t.onRemove
	case "quit":
		return t.app.Quit
	}
	return nil
}

// SetUsage updates the running totals in the menu. The numbers are estimates.
func (t *tray) SetUsage(s usage.Summary) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.usageToday, t.usageMonth = s.Texts()
	t.rebuildLocked()
}

func click(name string, f func()) func(*application.Context) {
	return func(*application.Context) {
		slog.Info("tray menu", "entry", name)
		if f != nil {
			f()
		}
	}
}
