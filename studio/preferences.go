package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/trogonengine/core"
)

// Settings belong to the user, never to the project being opened.
type Settings struct {
	AutoUpdate     bool `json:"auto_update"`
	CheckMinutes   int  `json:"check_minutes"`
	AutoRestart    bool `json:"auto_restart"`
	RestartSeconds int  `json:"restart_seconds"`
	LiveReload     bool `json:"live_reload"`
	Autosave       bool `json:"autosave"`
	SaveSeconds    int  `json:"save_seconds"`
	RestoreSession bool `json:"restore_session"`
	GridSnap       bool `json:"grid_snap"`
	MoveCM         int  `json:"move_cm"`
	OrbitPercent   int  `json:"orbit_percent"`
	ShortcutHints  bool `json:"shortcut_hints"`
}

var checkMinutes = []int{15, 30, 60, 120, 360, 720, 1440}
var intervals = []int{15, 30, 60, 120, 300, 600, 900, 1800}
var distances = []int{1, 5, 10, 25, 50, 100}
var speeds = []int{25, 50, 75, 100, 125, 150, 200}

func DefaultSettings() Settings {
	return Settings{AutoUpdate: true, CheckMinutes: 60, AutoRestart: true, RestartSeconds: 60, LiveReload: true,
		Autosave: true, SaveSeconds: 300, RestoreSession: true, GridSnap: true, MoveCM: 25, OrbitPercent: 100, ShortcutHints: true}
}

func (s Settings) validate() error {
	if !slices.Contains(checkMinutes, s.CheckMinutes) || !slices.Contains(intervals, s.RestartSeconds) || !slices.Contains(intervals, s.SaveSeconds) ||
		!slices.Contains(distances, s.MoveCM) || !slices.Contains(speeds, s.OrbitPercent) {
		return errors.New("invalid Studio timer, move step or orbit speed")
	}
	return nil
}

func SettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("expected an absolute configuration directory")
	}
	return filepath.Join(dir, "Trogon", "Studio", "settings.json"), nil
}

func ReadSettings(path string) (Settings, error) {
	s := DefaultSettings()
	data, err := os.ReadFile(path)
	if path != "" && errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		ptr := &s
		err = json.Unmarshal(data, &ptr)
		if err == nil && ptr == nil {
			err = errors.New("expected Studio settings")
		}
	}
	if err == nil {
		err = s.validate()
	}
	if err != nil {
		// A damaged preferences file must never silently re-enable writes.
		s = DefaultSettings()
		s.AutoUpdate, s.Autosave, s.RestoreSession = false, false, false
		return s, err
	}
	return s, nil
}

func (s Settings) Write(path string) error {
	if err := s.validate(); err != nil {
		return err
	}
	if path == "" {
		return errors.New("no user settings directory")
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return core.WriteFileAtomic(path, append(data, '\n'))
}

// Feeds are replaced when an update or live reload preference changes.
type Feeds struct {
	Ready <-chan string
	Live  <-chan LiveChange
}

type preferences struct {
	prefs              *Settings
	apply              func(Settings) (Feeds, error)
	panelOpen          bool
	page               int
	prefsMessage       string
	prefsFailed        bool
	saveDue, lastInput time.Time
}

func (e *studio) options() Settings {
	if e.prefs == nil {
		return DefaultSettings()
	}
	return *e.prefs
}

func (e *studio) stepSize() float32 { return float32(e.options().MoveCM) / 100 }

func (e *studio) setIdle() {
	e.idle = 0
	if s := e.options(); s.AutoUpdate && s.AutoRestart {
		e.idle = time.Duration(s.RestartSeconds) * time.Second
	}
	e.quietSince = time.Time{}
}

func (e *studio) change(s Settings) {
	e.painted = image.Point{}
	if e.apply == nil {
		return
	}
	old := e.options()
	feeds, err := e.apply(s)
	if err != nil {
		e.prefsFailed = true
		e.prefsMessage = fmt.Sprintf("Could not save settings. %v", err)
		return
	}
	e.prefsFailed = false
	e.prefsMessage = "Changes saved"
	e.prefs = &s
	e.setIdle()
	if old.Autosave != s.Autosave || old.SaveSeconds != s.SaveSeconds {
		e.saveDue = time.Time{}
	}
	if old.AutoUpdate != s.AutoUpdate || old.LiveReload != s.LiveReload || old.CheckMinutes != s.CheckMinutes {
		e.updateReady, e.live = feeds.Ready, feeds.Live
	}
	if !s.AutoUpdate {
		e.updateVersion = ""
	}
	if old.LiveReload != s.LiveReload {
		if e.base == nil {
			e.initLive()
		}
		if !s.LiveReload {
			e.applyLive(LiveChange{})
		}
	}
}

// autoSave leaves a short quiet period after typing, even when a save is overdue.
func (e *studio) autoSave(now time.Time, input bool) {
	if input {
		e.lastInput = now
	}
	if e.prefs == nil || !e.prefs.Autosave || !e.unsaved() {
		e.saveDue = time.Time{}
		return
	}
	if e.saveDue.IsZero() {
		e.saveDue = now.Add(time.Duration(e.prefs.SaveSeconds) * time.Second)
	}
	if now.Before(e.saveDue) || e.busy() || now.Sub(e.lastInput) < 2*time.Second {
		return
	}
	e.saveDue = time.Time{}
	if err := e.saveAll(true); err != nil {
		e.fail(fmt.Errorf("Autosave paused: %w", err))
	} else {
		e.status = "All changes saved"
	}
	e.refresh(e.current().id)
	e.redraw()
}
