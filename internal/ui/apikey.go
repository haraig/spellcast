package ui

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Events of the "Set API key" window.
const (
	EventKeyState  = "apikey:state"  // Go -> frontend, payload: KeyStatePayload
	EventKeySave   = "apikey:save"   // frontend -> Go, payload: {provider, key}
	EventKeyResult = "apikey:result" // Go -> frontend, payload: KeyResultPayload
)

// The window grows with the list of providers. A longer list scrolls.
const (
	keyWindowWidth   = 460
	keyWindowHeight  = 400
	keyWindowRow     = 24
	keyWindowMaxRows = 5
)

// KeyProvider is one provider whose key can be set.
type KeyProvider struct {
	Name        string `json:"name"`
	Type        string `json:"type"`        // as in the config
	BaseURL     string `json:"baseURL"`     // "" for the official API
	Source      string `json:"source"`      // "", "credential store" or the environment variable
	KeyRequired bool   `json:"keyRequired"` // false for a server on this computer
}

// KeyStatePayload tells the window which providers the config uses.
type KeyStatePayload struct {
	Providers []KeyProvider `json:"providers"`
	Selected  string        `json:"selected"`
	Store     string        `json:"store"` // full name of the credential store
}

// KeyResultPayload is the outcome of a save. The key must never appear in Message.
type KeyResultPayload struct {
	Provider string `json:"provider"`
	Saved    bool   `json:"saved"`
	Verified bool   `json:"verified"` // the check worked too: the window can close
	Message  string `json:"message"`
}

// SaveKeyFunc checks and stores the key of a provider.
type SaveKeyFunc func(provider, key string) KeyResultPayload

// APIKeyWindow is the small window with the password field.
type APIKeyWindow struct {
	app *application.App
	win *application.WebviewWindow
}

// NewAPIKeyWindow creates the window, hidden until Show. save runs in the
// background, so the window stays responsive during the check.
func NewAPIKeyWindow(app *application.App, save SaveKeyFunc) *APIKeyWindow {
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          "apikey",
		Title:         "Spellcast: API key",
		Width:         keyWindowWidth,
		Height:        keyWindowHeight,
		DisableResize: true,
		Hidden:        true,
		URL:           "/?view=apikey",
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel() // reused: closing only hides it
		win.Hide()
	})

	app.Event.On(EventKeySave, func(e *application.CustomEvent) {
		provider, key := keyFromEvent(e.Data)
		go func() {
			res := save(provider, key)
			if !res.Saved {
				slog.Warn("API key not saved", "provider", provider) // never log the key
			}
			app.Event.Emit(EventKeyResult, res)
		}()
	})
	return &APIKeyWindow{app: app, win: win}
}

// Show opens the window for the providers in state.
func (w *APIKeyWindow) Show(state KeyStatePayload) {
	w.app.Event.Emit(EventKeyState, state)
	w.win.SetSize(keyWindowWidth, keyWindowHeightFor(state))
	w.win.Center()
	w.win.Show()
	w.win.Focus()
}

func keyWindowHeightFor(state KeyStatePayload) int {
	rows := max(1, min(len(state.Providers), keyWindowMaxRows))
	return keyWindowHeight + (rows-1)*keyWindowRow
}

// keyFromEvent reads the event payload {provider: "...", key: "..."}.
func keyFromEvent(data any) (provider, key string) {
	m := eventMap(data)
	provider, _ = m["provider"].(string)
	key, _ = m["key"].(string)
	return provider, key
}
