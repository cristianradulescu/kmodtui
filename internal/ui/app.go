// Package ui is the gocui front-end: views, layout, focus and keybindings.
// All data comes from internal/kmod; every read is echoed to the command
// log with its CLI equivalent.
package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jesseduffield/gocui"

	"github.com/cristianradulescu/gocuikit"

	"github.com/cristianradulescu/kmodtui/internal/kmod"
)

// View names.
const (
	viewStatus  = "status"
	viewModules = "modules"
	viewBoot    = "boot"
	viewChanges = "changes"
	viewDetails = "details"
	viewLog     = "log"
	viewOptions = "options"
	viewFilter  = "filter"
	viewHelp    = "help"
	viewConfirm = "confirm"
	viewParams  = "params"
	viewValue   = "value"
	viewMessage = "message"
)

// allViews lists every view that has keybindings.
var allViews = []string{viewStatus, viewModules, viewBoot, viewChanges, viewDetails, viewLog, viewFilter, viewHelp, viewConfirm, viewParams, viewValue, viewMessage}

// panelOrder is the Tab cycle.
var panelOrder = []string{viewStatus, viewModules, viewBoot, viewChanges, viewDetails, viewLog}

// Tabs of the Modules panel.
const (
	tabModules = iota
	tabDevices
)

const maxLogLines = 2000

// moduleInfo caches the slow per-module reads (modinfo and parameters).
type moduleInfo struct {
	info      kmod.ModInfo
	infoErr   error
	params    []kmod.Param
	paramsErr error
	firmware  []kmod.Firmware // modinfo's firmware files, found or not
	fwCmd     string
}

// App is the TUI state. All fields are only touched on the gocui goroutine.
type App struct {
	g   *gocui.Gui
	src *kmod.Source
	// background runs work off the UI goroutine and then runs the function
	// it returns on the UI goroutine. Tests make it synchronous.
	background gocuikit.Background

	// Data, replaced by reload.
	status     kmod.Status
	statusOps  []kmod.Op
	loaded     []kmod.Module
	loadedErr  error
	idx        *kmod.DepIndex
	idxErr     error
	devices    []kmod.Device
	devicesErr error
	devByMod   map[string][]kmod.Device
	boot       []kmod.BootEntry
	bootErr    error
	aliases    *kmod.AliasIndex
	allConf    []kmod.BootEntry // every modprobe.d / modules-load.d entry
	allConfErr error
	mounts     map[string][]string
	fwupd      []kmod.FwupdDevice // nil until loaded, and when fwupd is unavailable
	initramfs  bool               // /etc/modprobe.d changed after the initramfs was built
	info       map[string]*moduleInfo
	pending    map[string]bool
	klog       map[string]*kernelLog // kernel messages per module or device

	// exec runs kmodtui-helper through pkexec; tests use a fake.
	exec executor
	euid int // effective user id kmodtui runs as; 0 shows the root warning

	// UI state.
	showAll      bool
	tab          int
	mods         *gocuikit.List[kmod.Entry]
	devs         *gocuikit.List[kmod.Device]
	bootList     *gocuikit.List[kmod.BootEntry]
	allList      *gocuikit.List[kmod.BootEntry] // Boot config panel, "All files" tab
	bootTab      int
	changes      *gocuikit.List[change]
	filters      map[string]string // per list, see listKey
	context      string            // left panel whose selection Details shows
	popups       *gocuikit.Stack   // open popups, see popups.go
	filterPrompt *gocuikit.Prompt
	valuePrompt  *gocuikit.Prompt
	help         *gocuikit.Popup
	act          *action // the action the confirm popup offers
	params       *gocuikit.List[paramRow]
	paramModule  string
	valueErr     string // why the last value typed in the value prompt was refused
	message      string // text of the message popup
	logLines     []string
	keys         *gocuikit.Keymap
	ready        bool // views exist and have been rendered once
	detailsDirty bool
	size         [2]int
}

// New returns an App reading from src.
func New(src *kmod.Source) *App {
	a := &App{
		src:     src,
		euid:    os.Geteuid(),
		context: viewModules,
		info:    map[string]*moduleInfo{},
		pending: map[string]bool{},
		klog:    map[string]*kernelLog{},
		filters: map[string]string{},
	}
	a.mods = gocuikit.NewList(func(e kmod.Entry) string { return e.Name }, matchModule)
	a.devs = gocuikit.NewList(func(d kmod.Device) string { return d.Bus + d.Addr }, matchDevice)
	a.bootList = gocuikit.NewList(
		func(e kmod.BootEntry) string { return fmt.Sprintf("%s:%d", e.File, e.Line) },
		func(e kmod.BootEntry, q string) bool { return strings.Contains(e.Module, q) },
	)
	a.allList = gocuikit.NewList(
		func(e kmod.BootEntry) string { return fmt.Sprintf("%s:%d", e.File, e.Line) },
		func(e kmod.BootEntry, q string) bool {
			return strings.Contains(strings.ToLower(e.Kind.String()+" "+e.Module+" "+e.Args+" "+e.File), q) ||
				strings.Contains(kmod.Normalize(strings.ToLower(e.Module)), kmod.Normalize(q))
		},
	)
	a.changes = gocuikit.NewList(func(c change) string { return c.key }, nil)
	a.params = gocuikit.NewList(func(r paramRow) string { return r.name }, nil)
	return a
}

// matchModule and the other match functions get a lower-cased, trimmed,
// non-empty query.
func matchModule(e kmod.Entry, q string) bool {
	return strings.Contains(strings.ToLower(e.Name), kmod.Normalize(q))
}

func matchDevice(d kmod.Device, q string) bool {
	fields := []string{d.Addr, d.Vendor, d.Product, d.ClassName}
	if d.VendorID != "" {
		fields = append(fields, d.VendorID+":"+d.ProductID)
	}
	fields = append(fields, d.Drivers()...)
	fields = append(fields, d.Candidates()...)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// Run starts the terminal UI and blocks until the user quits.
func (a *App) Run() error {
	g, err := gocui.NewGui(gocui.NewGuiOpts{OutputMode: gocui.OutputTrue})
	if err != nil {
		return fmt.Errorf("starting the terminal UI: %w", err)
	}
	defer g.Close()
	a.background = gocuikit.NewBackground(g)
	a.exec = pkexecExecutor{g: g}
	if err := a.init(g); err != nil {
		return err
	}
	if err := g.MainLoop(); err != nil && !errors.Is(err, gocui.ErrQuit) {
		return err
	}
	return nil
}

func (a *App) init(g *gocui.Gui) error {
	a.g = g
	g.Highlight = true
	g.SelFrameColor = gocui.ColorGreen
	g.SelFgColor = gocui.ColorGreen | gocui.AttrBold
	g.ShowListFooter = true
	a.initPopups(g)
	g.SetManagerFunc(a.layout)
	a.reload()
	if err := a.registerBindings(); err != nil {
		return err
	}
	if a.euid == 0 {
		return a.warnRoot()
	}
	return nil
}

// warnRoot says at startup that kmodtui does not need to run as root.
func (a *App) warnRoot() error {
	a.logOps(kmod.Op{Desc: "kmodtui runs as root, which it does not need", Cmd: "id -u"})
	// The popup must open over laid-out views, so the focus it returns to
	// on close is the Modules panel.
	if err := a.g.ForceLayoutAndRedraw(); err != nil {
		return err
	}
	return a.showMessage(yellow("kmodtui is running as root, which it does not need.") + "\n\n" +
		"Run it as your normal user. Changes go through pkexec and\n" +
		"kmodtui-helper either way, and polkit then asks for your password\n" +
		"before each one. As root, polkit approves every change without\n" +
		"asking, and everything kmodtui reads and runs has full privileges.")
}

// reload reads everything except per-module details, which load lazily.
func (a *App) reload() {
	a.status, a.statusOps = a.src.Status()
	a.logOps(a.statusOps...)

	var op kmod.Op
	a.loaded, op = a.src.LoadedModules()
	a.loadedErr = op.Err
	a.logOps(op)

	var ops []kmod.Op
	a.idx, ops = a.src.LoadDepIndex(a.status.Release)
	a.idxErr = firstErr(ops)
	a.logOps(ops...)

	a.aliases, op = a.src.LoadAliasIndex(a.status.Release)
	a.logOps(op)
	a.devices, ops = a.src.Devices(a.aliases)
	a.devicesErr = firstErr(ops)
	a.devByMod = kmod.DevicesByModule(a.devices)
	a.logOps(ops...)

	a.boot, op = a.src.BootConfig()
	a.bootErr = op.Err
	a.logOps(op)
	a.allConf, op = a.src.AllConfig()
	a.allConfErr = op.Err
	a.logOps(op)

	a.mounts, op = a.src.Mounts()
	a.logOps(op)
	a.loadFwupd()
	a.initramfs, op = a.src.InitramfsPending(a.status.Release)
	a.logOps(op)

	a.info = map[string]*moduleInfo{}
	a.klog = map[string]*kernelLog{}
	a.mods.Set(kmod.Entries(a.loaded, a.idx, a.showAll))
	a.devs.Set(a.devices)
	a.bootList.Set(a.boot)
	a.allList.Set(a.allConf)
	a.changes.Set(a.computeChanges())
}

// loadFwupd asks fwupd about device firmware in the background. Without
// fwupdmgr, Details shows nothing about it and the log says so once.
func (a *App) loadFwupd() {
	a.background(func() func() error {
		devs, op := a.src.FwupdDevices()
		return func() error {
			a.fwupd = devs
			switch {
			case errors.Is(op.Err, kmod.ErrNoFwupd):
				a.appendLog(dim("Device firmware versions are not shown: " + op.Err.Error()))
			default:
				a.logOps(op)
			}
			a.detailsDirty = true
			return nil
		}
	})
}

func firstErr(ops []kmod.Op) error {
	for _, op := range ops {
		if op.Err != nil {
			return op.Err
		}
	}
	return nil
}

// layout positions every view; gocui calls it before each redraw.
func (a *App) layout(g *gocui.Gui) error {
	maxX, maxY := g.Size()
	resized := a.size != [2]int{maxX, maxY}
	a.size = [2]int{maxX, maxY}

	h := maxY - 1 // the last row is the key-hint bar
	lw := leftWidth(maxX)
	statusH, changesH := 5, 3
	bootH := min(max(a.bootList.Len(), 1)+2, 6)
	if a.context == viewBoot {
		bootH = max(bootH, (h-statusH-changesH)/2)
	}
	modulesH := max(h-statusH-bootH-changesH, 3)
	detailsH := max(h*2/3, 3)

	rects := []struct {
		name string
		gocuikit.Rect
	}{
		{viewStatus, gocuikit.Rect{X0: 0, Y0: 0, X1: lw - 1, Y1: statusH - 1}},
		{viewModules, gocuikit.Rect{X0: 0, Y0: statusH, X1: lw - 1, Y1: statusH + modulesH - 1}},
		{viewBoot, gocuikit.Rect{X0: 0, Y0: statusH + modulesH, X1: lw - 1, Y1: statusH + modulesH + bootH - 1}},
		{viewChanges, gocuikit.Rect{X0: 0, Y0: statusH + modulesH + bootH, X1: lw - 1, Y1: h - 1}},
		{viewDetails, gocuikit.Rect{X0: lw, Y0: 0, X1: maxX - 1, Y1: detailsH - 1}},
		{viewLog, gocuikit.Rect{X0: lw, Y0: detailsH, X1: maxX - 1, Y1: h - 1}},
		// Frameless one-line views: content starts at x0+1, y0+1.
		{viewOptions, gocuikit.Rect{X0: -1, Y0: maxY - 2, X1: maxX, Y1: maxY}},
	}
	for _, r := range rects {
		v, created, err := gocuikit.SetView(g, r.name, r.Rect)
		if err != nil {
			return err
		}
		if created {
			a.configure(v)
		}
	}

	if err := a.popups.Layout(g); err != nil {
		return err
	}

	if !a.ready {
		a.ready = true
		if _, err := g.SetCurrentView(viewModules); err != nil {
			return err
		}
		a.renderAll()
	} else if resized {
		// List columns and wrapped text depend on the panel widths.
		a.renderAll()
	}
	if a.detailsDirty {
		a.renderDetails()
	}
	return nil
}

// leftWidth is the width of the left column: 40% of the screen (device names
// are long), at least 40 columns on narrow terminals, at most 70.
func leftWidth(maxX int) int {
	return min(max(maxX*2/5, min(40, maxX/2)), 70)
}

var roundedFrame = []rune{'─', '│', '╭', '╮', '╰', '╯'}

func (a *App) configure(v *gocui.View) {
	v.FrameRunes = roundedFrame
	switch v.Name() {
	case viewStatus:
		v.TitlePrefix, v.Title = "[1]", "Status"
	case viewModules:
		v.TitlePrefix = "[2]"
		v.Tabs = []string{"Modules", "Devices"}
		v.SelFgColor = gocui.ColorGreen | gocui.AttrBold // active tab
		v.SelBgColor = gocui.ColorBlue
		v.InactiveViewSelBgColor = gocui.ColorDefault // bold only when unfocused
	case viewBoot:
		v.TitlePrefix = "[3]"
		v.Tabs = []string{"Boot config", "All files"}
		v.SelFgColor = gocui.ColorGreen | gocui.AttrBold // active tab
		v.SelBgColor = gocui.ColorBlue
		v.InactiveViewSelBgColor = gocui.ColorDefault
	case viewChanges:
		v.TitlePrefix, v.Title = "[4]", "Changes"
		v.SelBgColor = gocui.ColorBlue
		v.InactiveViewSelBgColor = gocui.ColorDefault
	case viewDetails:
		v.TitlePrefix, v.Title = "[0]", "Details"
		v.Wrap = true
	case viewLog:
		v.Title = "Command log"
		v.Wrap = true
		v.Autoscroll = true
	case viewOptions:
		v.Frame = false
	case viewHelp:
		v.Subtitle = "esc to close"
	case viewConfirm, viewMessage:
		v.Wrap = true
	case viewParams:
		v.SelBgColor = gocui.ColorBlue
		v.Highlight = true
	case viewFilter:
		v.Frame = false
	}
}

// currentView returns the focused view's name, or "".
func (a *App) currentView() string {
	if v := a.g.CurrentView(); v != nil {
		return v.Name()
	}
	return ""
}

func (a *App) focusHandler(name string) func() error {
	return func() error { return a.focus(name) }
}

func (a *App) focus(name string) error {
	if _, err := a.g.SetCurrentView(name); err != nil {
		return err
	}
	switch name {
	case viewStatus, viewModules, viewBoot, viewChanges:
		if a.context != name {
			a.context = name
			a.renderDetails()
		}
	}
	// The log follows new entries unless the user is reading it.
	if v, err := a.g.View(viewLog); err == nil {
		v.Autoscroll = name != viewLog
		if name == viewLog {
			v.FocusPoint(0, max(v.ViewLinesHeight()-1, 0), true)
		}
	}
	for _, n := range []string{viewModules, viewBoot, viewChanges} {
		if v, err := a.g.View(n); err == nil {
			v.HighlightInactive = n != name
		}
	}
	a.renderBar()
	return nil
}

func (a *App) cycleFocus(delta int) error {
	i := 0
	for j, n := range panelOrder {
		if n == a.currentView() {
			i = j
		}
	}
	return a.focus(panelOrder[(i+delta+len(panelOrder))%len(panelOrder)])
}

// move moves the selection in list panels and scrolls the other views.
func (a *App) move(delta int) error {
	switch cur := a.currentView(); cur {
	case viewModules, viewBoot, viewChanges, viewParams:
		return a.moveList(delta)
	case viewHelp:
		a.help.Scroll(delta)
	default:
		v, err := a.g.View(cur)
		if err != nil {
			return nil
		}
		if delta > 0 {
			v.ScrollDown(delta)
		} else {
			v.ScrollUp(-delta)
		}
	}
	return nil
}

// moveList moves the selection of the focused list: Modules/Devices (also
// while the filter prompt is focused), Boot config, Changes or Parameters.
func (a *App) moveList(delta int) error {
	cur := a.currentView()
	if cur == viewFilter {
		cur = a.popups.Before() // the panel the filter was opened from
	}
	switch cur {
	case viewBoot:
		a.bootPanelList().Move(delta)
		a.syncBootSelection()
	case viewChanges:
		a.changes.Move(delta)
		a.syncChangesSelection()
	case viewParams:
		a.params.Move(delta)
		a.renderParams() // the description below the table follows the selection
		return nil
	default:
		if a.tab == tabModules {
			a.mods.Move(delta)
		} else {
			a.devs.Move(delta)
		}
		a.syncModulesSelection()
	}
	a.renderDetails()
	return nil
}

func (a *App) pageSize() int {
	if v := a.g.CurrentView(); v != nil {
		return max(v.InnerHeight()-1, 1)
	}
	return 10
}

func (a *App) switchTab(delta int) error {
	if a.currentView() == viewBoot {
		a.bootTab = (a.bootTab + delta + 2) % 2
		a.renderBoot()
	} else {
		a.tab = (a.tab + delta + 2) % 2
		a.renderModules()
	}
	a.renderDetails()
	a.renderBar()
	return nil
}

// listKey names the list a panel shows right now; filters are kept per list.
func (a *App) listKey(view string) string {
	switch {
	case view == viewBoot && a.bootTab == 1:
		return "allconf"
	case view == viewBoot:
		return "boot"
	case a.tab == tabDevices:
		return "devices"
	}
	return "modules"
}

func (a *App) toggleAll() error {
	a.showAll = !a.showAll
	a.mods.Set(kmod.Entries(a.loaded, a.idx, a.showAll))
	if a.showAll {
		a.logOps(kmod.Op{
			Desc: "List all available modules",
			Cmd:  "find " + kmod.ModuleDir(a.status.Release) + " -name '*.ko*'; cat " + kmod.ModuleDir(a.status.Release) + "/modules.builtin",
		})
	}
	a.renderModules()
	a.renderDetails()
	a.renderBar()
	return nil
}

func (a *App) refresh() error {
	a.reload()
	a.renderAll()
	return nil
}

// gotoDeviceModule jumps from a device to the module driving it (or the
// first candidate module for an unbound device).
func (a *App) gotoDeviceModule() error {
	d, ok := a.devs.Selected()
	if !ok {
		return nil
	}
	targets := d.Drivers()
	if len(targets) == 0 {
		targets = d.Candidates()
	}
	for _, t := range targets {
		t = kmod.Normalize(t)
		a.tab = tabModules
		a.filters["modules"] = ""
		a.mods.SetFilter("")
		if !a.mods.SelectKey(t) && !a.showAll {
			a.showAll = true
			a.mods.Set(kmod.Entries(a.loaded, a.idx, true))
		}
		if a.mods.SelectKey(t) {
			break
		}
	}
	a.renderModules()
	a.renderDetails()
	a.renderBar()
	return nil
}
