package ui

import (
	"strings"

	"github.com/jesseduffield/gocui"

	"github.com/cristianradulescu/gocuikit"

	"github.com/cristianradulescu/kmodtui/internal/kmod"
)

// defineBindings is the single source of truth for keys: the keymap
// registers them with gocui, shows their hints in the bottom bar and lists
// them in the keybindings popup.
func (a *App) defineBindings() []gocuikit.Binding {
	nav := []string{viewModules, viewBoot, viewStatus, viewChanges, viewDetails, viewLog, viewHelp, viewConfirm, viewParams, viewMessage}
	onModulesTab := func() bool { return a.tab == tabModules }
	onDevicesTab := func() bool { return a.tab == tabDevices }
	loadedModule := a.modulePred(func(e kmod.Entry) bool { return e.State == kmod.Loaded })
	availableModule := a.modulePred(func(e kmod.Entry) bool { return e.State == kmod.Available })
	knownModule := a.modulePred(func(kmod.Entry) bool { return true })
	toggleHint := func(kind kmod.BootKind, on, off string) func() string {
		return func() string {
			if e, ok := a.selectedModule(); ok && a.inBoot(kind, e.Name) {
				return off
			}
			return on
		}
	}
	act := func() *action { return a.act }
	canRun := func() bool { return a.act != nil && a.exec.available() == nil && a.act.ready() }

	bs := []gocuikit.Binding{
		{Keys: []any{'1'}, Label: "1", Description: "Focus Status", Handler: a.focusHandler(viewStatus)},
		{Keys: []any{'2'}, Label: "2", Description: "Focus Modules / Devices", Handler: a.focusHandler(viewModules)},
		{Keys: []any{'3'}, Label: "3", Description: "Focus Boot config", Handler: a.focusHandler(viewBoot)},
		{Keys: []any{'4'}, Label: "4", Description: "Focus Changes", Handler: a.focusHandler(viewChanges)},
		{Keys: []any{'0'}, Label: "0", Description: "Focus Details", Handler: a.focusHandler(viewDetails)},
		{Keys: []any{gocui.KeyTab}, Label: "tab", Description: "Next panel", Handler: func() error { return a.cycleFocus(1) }},
		{Keys: []any{gocui.KeyBacktab}, Label: "shift+tab", Description: "Previous panel", Handler: func() error { return a.cycleFocus(-1) }},
		{Keys: []any{'R'}, Label: "R", Description: "Refresh", Hint: "Refresh: R", Handler: a.refresh},
		{Keys: []any{'?'}, Label: "?", Description: "Keybindings", Hint: "Keybindings: ?", Handler: a.openHelp},
		{Keys: []any{'q'}, Label: "q", Description: "Quit", Hint: "Quit: q", Handler: quit},
		{Keys: []any{gocui.KeyCtrlC}, Label: "ctrl+c", Description: "Quit", InPopup: true, Handler: quit},

		{Views: nav, Keys: []any{'j', gocui.KeyArrowDown}, Label: "j/↓", Description: "Down", Handler: func() error { return a.move(1) }},
		{Views: nav, Keys: []any{'k', gocui.KeyArrowUp}, Label: "k/↑", Description: "Up", Handler: func() error { return a.move(-1) }},
		{Views: nav, Keys: []any{gocui.KeyPgdn}, Label: "pgdn", Description: "Page down", Handler: func() error { return a.move(a.pageSize()) }},
		{Views: nav, Keys: []any{gocui.KeyPgup}, Label: "pgup", Description: "Page up", Handler: func() error { return a.move(-a.pageSize()) }},
		{Views: nav, Keys: []any{'g', gocui.KeyHome}, Label: "g/home", Description: "Top", Handler: func() error { return a.move(-bigMove) }},
		{Views: nav, Keys: []any{'G', gocui.KeyEnd}, Label: "G/end", Description: "Bottom", Handler: func() error { return a.move(bigMove) }},

		{Views: []string{viewModules}, Keys: []any{gocui.KeyEnter}, Label: "enter", Description: "Go to the device's module",
			Hint: "Go to module: enter", When: onDevicesTab, Handler: a.gotoDeviceModule},
		{Views: []string{viewModules, viewBoot}, Keys: []any{'/'}, Label: "/", Description: "Filter the list",
			Hint: "Filter: /", Handler: a.openFilter},
		{Views: []string{viewModules, viewBoot}, Keys: []any{gocui.KeyEsc}, Label: "esc", Description: "Clear the filter",
			Hint: "Clear filter: esc",
			When: func() bool { return a.filters[a.listKey(a.currentView())] != "" }, Handler: a.clearFilter},
		{Views: []string{viewModules}, Keys: []any{'A'}, Label: "A", Description: "Toggle loaded / all modules",
			HintFunc: func() string {
				if a.showAll {
					return "Loaded only: A"
				}
				return "All modules: A"
			}, When: onModulesTab, Handler: a.toggleAll},
		{Views: []string{viewModules, viewBoot}, Keys: []any{'['}, Label: "[", Description: "Previous tab", Handler: func() error { return a.switchTab(-1) }},
		{Views: []string{viewModules, viewBoot}, Keys: []any{']'}, Label: "]", Description: "Next tab",
			Hint: "Tabs: [ ]", Handler: func() error { return a.switchTab(1) }},

		// Writes: each opens the confirmation dialog first.
		{Views: []string{viewModules}, Keys: []any{'u'}, Label: "u", Description: "Unload the module",
			Hint: "Unload: u", When: loadedModule, Handler: a.unloadSelected},
		{Views: []string{viewModules}, Keys: []any{'l'}, Label: "l", Description: "Load the module",
			Hint: "Load: l", When: availableModule, Handler: a.loadSelected},
		{Views: []string{viewModules}, Keys: []any{'b'}, Label: "b", Description: "Blacklist / remove the blacklist entry",
			HintFunc: toggleHint(kmod.BootBlacklist, "Blacklist: b", "Unblacklist: b"), When: knownModule, Handler: a.toggleBlacklist},
		{Views: []string{viewModules}, Keys: []any{'p'}, Label: "p", Description: "Parameters",
			Hint: "Params: p", When: knownModule, Handler: a.openParams},
		{Views: []string{viewModules}, Keys: []any{'a'}, Label: "a", Description: "Load at boot / stop loading at boot",
			HintFunc: toggleHint(kmod.BootLoad, "Boot load: a", "No boot load: a"), When: knownModule, Handler: a.toggleBootLoad},

		{Views: []string{viewBoot}, Keys: []any{'d'}, Label: "d", Description: "Remove the selected entry (kmodtui's files only)",
			Hint: "Remove: d",
			When: func() bool { e, ok := a.bootPanelList().Selected(); return ok && a.ownedByKmodtui(e) }, Handler: a.removeSelectedBootEntry},
		{Views: []string{viewChanges}, Keys: []any{gocui.KeyEnter}, Label: "enter", Description: "Fix the selected item",
			Hint: "Fix: enter",
			When: func() bool { c, ok := a.changes.Selected(); return ok && c.fix != nil }, Handler: a.fixSelectedChange},

		{Views: []string{viewConfirm}, Keys: []any{gocui.KeyEnter}, Label: "enter", Description: "Run (when there is no warning)",
			Hint: "Run: enter",
			When: func() bool { return canRun() && len(act().warnings) == 0 }, Handler: func() error { return a.runConfirmed(false) }},
		{Views: []string{viewConfirm}, Keys: []any{'y'}, Label: "y", Description: "Run, also despite warnings",
			Hint: "Run anyway: y",
			When: func() bool { return canRun() && len(act().warnings) > 0 }, Handler: func() error { return a.runConfirmed(true) }},
		{Views: []string{viewConfirm}, Keys: []any{'1'}, Label: "1", Description: "Toggle: apply now",
			Hint: "Now: 1",
			When: func() bool { return act() != nil && act().param != nil && act().param.canNow }, Handler: func() error { return a.toggleParamMode(false) }},
		{Views: []string{viewConfirm}, Keys: []any{'2'}, Label: "2", Description: "Toggle: apply at next load",
			Hint: "At next load: 2",
			When: func() bool { return act() != nil && act().param != nil }, Handler: func() error { return a.toggleParamMode(true) }},
		{Views: []string{viewConfirm}, Keys: []any{gocui.KeyEsc, 'n'}, Label: "esc/n", Description: "Cancel",
			Hint: "Cancel: esc", Handler: a.cancelConfirm},

		{Views: []string{viewParams}, Keys: []any{gocui.KeyEnter}, Label: "enter", Description: "Change the selected parameter",
			Hint: "Change: enter", Handler: a.editParam},
		{Views: []string{viewParams}, Keys: []any{'x'}, Label: "x", Description: "Remove its at-next-load value",
			Hint: "Remove at-next-load value: x",
			When: func() bool { r, ok := a.params.Selected(); return ok && r.boot != "" }, Handler: a.clearParamBoot},
		{Views: []string{viewParams}, Keys: []any{gocui.KeyEsc, 'q'}, Label: "esc", Description: "Close", Hint: "Close: esc", Handler: a.closePopup},

		{Views: []string{viewValue}, Keys: []any{gocui.KeyEnter}, Label: "enter", Description: "Use this value",
			Hint: "Set: enter", Handler: a.submitValue},
		{Views: []string{viewValue}, Keys: []any{gocui.KeyEsc}, Label: "esc", Description: "Cancel",
			Hint: "Cancel: esc", Handler: a.closePopup},

		{Views: []string{viewMessage}, Keys: []any{gocui.KeyEsc, gocui.KeyEnter, 'q'}, Label: "esc", Description: "Close", Hint: "Close: esc", Handler: a.closePopup},

		{Views: []string{viewFilter}, Keys: []any{gocui.KeyEnter, gocui.KeyTab}, Label: "enter", Description: "Keep filter", Handler: a.closeFilter},
		{Views: []string{viewFilter}, Keys: []any{gocui.KeyEsc}, Label: "esc", Description: "Clear filter", Handler: a.cancelFilter},
		{Views: []string{viewFilter}, Keys: []any{gocui.KeyArrowDown}, Label: "↓", Description: "Down (while filtering)", Handler: func() error { return a.moveList(1) }},
		{Views: []string{viewFilter}, Keys: []any{gocui.KeyArrowUp}, Label: "↑", Description: "Up (while filtering)", Handler: func() error { return a.moveList(-1) }},

		{Views: []string{viewHelp}, Keys: []any{gocui.KeyEsc, 'q', '?'}, Label: "esc", Description: "Close", Hint: "Close: esc", Handler: a.closeHelp},
	}
	return bs
}

const bigMove = 1 << 30

func quit() error { return gocui.ErrQuit }

// registerBindings fills the keymap and installs it. Keymap.Apply also
// wraps the Gui's ErrorHandler: a view binding whose When is false declines
// the key so a global binding can take it, and when none does, the key
// does nothing instead of ending MainLoop.
func (a *App) registerBindings() error {
	a.keys = &gocuikit.Keymap{Modal: a.popups.Active}
	bs := a.defineBindings()
	for i := range bs {
		bs[i].Section = helpGroup(bs[i].Views)
	}
	a.keys.Add(bs...)
	return a.keys.Apply(a.g)
}

// hints renders the bottom bar: the focused view's bindings, then globals
// (hidden while a popup is open).
func (a *App) hints() string {
	return strings.Join(a.keys.Hints(a.currentView()), dim(" | "))
}

// helpGroups are the keybindings-popup sections, in order.
var helpGroups = []string{"Global", "Lists, details and log", "Modules / Devices panel", "Boot config panel", "Changes panel", "Parameters", "Confirmation dialog", "Filter prompt"}

// helpGroup is the keybindings-popup section of a binding on views.
func helpGroup(views []string) string {
	switch {
	case len(views) == 0:
		return "Global"
	case len(views) > 1:
		return "Lists, details and log"
	case views[0] == viewModules:
		return "Modules / Devices panel"
	case views[0] == viewBoot:
		return "Boot config panel"
	case views[0] == viewChanges:
		return "Changes panel"
	case views[0] == viewFilter:
		return "Filter prompt"
	case views[0] == viewConfirm:
		return "Confirmation dialog"
	case views[0] == viewParams || views[0] == viewValue:
		return "Parameters"
	}
	return "" // the help and message popups' own keys
}

// helpText lists every binding, grouped by where it applies.
func (a *App) helpText() string {
	bySection := map[string][]gocuikit.Binding{}
	for _, s := range a.keys.Sections(append([]string{""}, allViews...)...) {
		bySection[s.Name] = s.Bindings
	}
	var sb strings.Builder
	for i, group := range helpGroups {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(bold(group) + "\n")
		for _, b := range bySection[group] {
			sb.WriteString("  " + cyan(gocuikit.Fit(b.Label, 10)) + " " + b.Description + "\n")
		}
	}
	sb.WriteString("\n" + dim("Every change is confirmed first and runs through pkexec "+HelperPath+"."))
	return sb.String()
}
