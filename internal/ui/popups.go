package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jesseduffield/gocui"

	"github.com/cristianradulescu/gocuikit"

	"github.com/cristianradulescu/kmodtui/internal/kmod"
)

// Popups share one gocuikit.Stack: the filter prompt, the keybindings help,
// the confirmation dialog, the parameters list, the value prompt and
// messages. The topmost popup has the focus; closing the last one
// refocuses the view that was focused before the first one opened.

func (a *App) initPopups(g *gocui.Gui) {
	a.popups = gocuikit.NewStack(g)
	a.popups.Refocus = func(view string) error {
		if view == "" {
			view = viewModules
		}
		return a.focus(view)
	}
	a.filterPrompt = &gocuikit.Prompt{
		Name: viewFilter, Stack: a.popups, Configure: a.configure,
		// One line in the key-hint bar, right after the "Filter:" label.
		Place: func(maxX, maxY int) gocuikit.Rect {
			return gocuikit.Rect{X0: len("Filter: ") - 1, Y0: maxY - 2, X1: maxX, Y1: maxY}
		},
		OnChange: func(text string) { a.applyFilter(a.popups.Before(), strings.TrimSpace(text)) },
	}
	a.valuePrompt = &gocuikit.Prompt{Name: viewValue, Stack: a.popups, Configure: a.configure}
	a.help = &gocuikit.Popup{Name: viewHelp, Title: "Keybindings", Stack: a.popups, Configure: a.configure}
}

func (a *App) topPopup() string { return a.popups.Top() }

func (a *App) openPopup(c gocuikit.Component) error {
	if err := a.popups.Open(c); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

func (a *App) closePopup() error {
	if err := a.popups.CloseTop(); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

func (a *App) closeAllPopups() error {
	if err := a.popups.CloseAll(); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

// panel is one of kmodtui's own popups (confirm, params, message): a
// centered box sized by popupSize, filled by fillPopup when created.
func (a *App) panel(name string) *gocuikit.Custom {
	return &gocuikit.Custom{Name: name, Draw: func(g *gocui.Gui) error {
		maxX, maxY := g.Size()
		w, h := a.popupSize(name, maxX, maxY)
		x0, y0 := (maxX-w)/2, (maxY-h)/2
		v, created, err := gocuikit.SetView(g, name, gocuikit.Rect{X0: x0, Y0: y0, X1: x0 + w, Y1: y0 + h})
		if err != nil {
			return err
		}
		if created {
			a.configure(v)
			a.fillPopup(v)
		}
		return nil
	}}
}

func (a *App) popupSize(name string, maxX, maxY int) (int, int) {
	w := min(maxX-4, 88)
	lines := 10
	switch name {
	case viewConfirm:
		lines = strings.Count(a.confirmText(w-1), "\n") + 1
	case viewParams:
		lines = a.params.Len() + 4 // header, rows, blank, two description lines
	case viewMessage:
		lines = strings.Count(a.message, "\n") + 2
	}
	return w, min(maxY-4, lines+1)
}

func (a *App) fillPopup(v *gocui.View) {
	switch v.Name() {
	case viewConfirm:
		a.renderConfirm()
	case viewParams:
		v.Title = "Parameters of " + a.paramModule
		a.renderParams()
	case viewMessage:
		v.Title = "kmodtui"
		fmt.Fprint(v, a.message)
	}
}

// Filter prompt.

func (a *App) openFilter() error {
	if err := a.filterPrompt.Open(a.filters[a.listKey(a.currentView())]); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

// applyFilter filters the list the given panel shows right now.
func (a *App) applyFilter(view, f string) {
	key := a.listKey(view)
	a.filters[key] = f
	switch key {
	case "modules":
		a.mods.SetFilter(f)
	case "devices":
		a.devs.SetFilter(f)
	case "boot":
		a.bootList.SetFilter(f)
	case "allconf":
		a.allList.SetFilter(f)
	}
	if view == viewBoot {
		a.renderBoot()
	} else {
		a.renderModules()
	}
	a.renderDetails()
}

func (a *App) closeFilter() error { return a.closePopup() }

func (a *App) cancelFilter() error {
	a.applyFilter(a.popups.Before(), "")
	return a.closePopup()
}

func (a *App) clearFilter() error {
	a.applyFilter(a.currentView(), "")
	a.renderBar()
	return nil
}

// Help and messages.

func (a *App) openHelp() error {
	if err := a.help.Open(a.helpText()); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

func (a *App) closeHelp() error { return a.closePopup() }

func (a *App) showMessage(text string) error {
	a.message = text
	if a.topPopup() == viewMessage {
		if err := a.closePopup(); err != nil {
			return err
		}
	}
	return a.openPopup(a.panel(viewMessage))
}

// Confirmation dialog.

func (a *App) confirm(act *action) error {
	a.act = act
	return a.openPopup(a.panel(viewConfirm))
}

func (a *App) renderConfirm() {
	v := a.view(viewConfirm)
	if v == nil || a.act == nil {
		return
	}
	v.Title = a.act.title
	v.Clear()
	fmt.Fprint(v, a.confirmText(v.InnerWidth()))
}

// confirmText shows exactly what will run, what it does, the dry run and
// any warnings.
func (a *App) confirmText(width int) string {
	act := a.act
	if act == nil {
		return ""
	}
	d := &details{width: width}
	d.line(bold("kmodtui will run"))
	for _, args := range act.runs() {
		d.line("  " + cyan("$ pkexec "+HelperPath+" "+strings.Join(args, " ")))
	}
	d.line(bold("which does"))
	for _, c := range act.effects() {
		d.line("  " + c)
	}
	if act.param != nil {
		d.line("")
		d.line(bold("Apply"))
		d.line("  " + checkbox(act.param.now, act.param.canNow) + " 1  now: write /sys/module/" + kmod.Normalize(act.param.module) + "/parameters/" + act.param.name)
		if !act.param.canNow {
			d.line("        " + dim(act.param.whyNotNow))
		}
		d.line("  " + checkbox(act.param.boot, true) + " 2  at next load: options line in " + kmod.ModprobeConf)
	}
	if act.preview != "" || act.previewErr != nil {
		d.line("")
		d.line(bold("Dry run") + dim("  "+act.previewCmd))
		for _, l := range strings.Split(act.preview, "\n") {
			if l != "" {
				d.line("  " + l)
			}
		}
		if act.previewErr != nil {
			d.line("  " + yellow(errText(act.previewErr)))
		}
	}
	if len(act.warnings) > 0 {
		d.line("")
		d.line(red(bold("Careful")))
		for _, w := range act.warnings {
			d.line("  " + red("! ") + w)
		}
	}
	for i, n := range act.notes {
		if i == 0 {
			d.line("")
		}
		d.line(dim(n))
	}
	d.line("")
	switch err := a.exec.available(); {
	case err != nil:
		d.line(red(errText(err)))
		d.line(dim("esc: close"))
	case !act.ready():
		d.line(dim("Choose at least one of 1 / 2.  esc: cancel"))
	case len(act.warnings) > 0:
		d.line(bold("y") + ": run anyway   " + bold("esc") + ": cancel")
	default:
		d.line(bold("enter") + ": run   " + bold("esc") + ": cancel")
	}
	return strings.TrimRight(d.String(), "\n")
}

func checkbox(on, enabled bool) string {
	switch {
	case !enabled:
		return dim("[-]")
	case on:
		return green("[x]")
	}
	return "[ ]"
}

func (a *App) cancelConfirm() error {
	a.act = nil
	return a.closePopup()
}

// runConfirmed runs the confirmed action. With warnings, Enter is refused
// and only 'y' runs it, so a reflexive Enter cannot unload the disk driver.
func (a *App) runConfirmed(explicit bool) error {
	act := a.act
	if act == nil || a.exec.available() != nil || !act.ready() || (len(act.warnings) > 0 && !explicit) {
		return nil
	}
	if err := a.closeAllPopups(); err != nil {
		return err
	}
	a.act = nil
	return a.run(act)
}

func (a *App) toggleParamMode(boot bool) error {
	if a.act == nil || a.act.param == nil {
		return nil
	}
	p := a.act.param
	if boot {
		p.boot = !p.boot
	} else if p.canNow {
		p.now = !p.now
	}
	a.renderConfirm()
	a.renderBar()
	return nil
}

// Parameters popup and value prompt.

// paramRow is one parameter in the parameters popup.
type paramRow struct {
	name, desc string
	value      string // current value, if the module is loaded
	hasValue   bool
	writable   bool   // can change at runtime
	boot       string // value set in kmodtui's options line, if any
}

// initial is the value the prompt starts with.
func (r paramRow) initial() string {
	switch {
	case r.boot != "":
		return r.boot
	case r.hasValue:
		return r.value
	}
	return ""
}

func (a *App) paramRows(e kmod.Entry, mi *moduleInfo) []paramRow {
	rows := map[string]*paramRow{}
	for _, p := range mi.info.Params {
		desc := p.Desc
		if p.Type != "" {
			desc = strings.TrimSpace(desc + " [" + p.Type + "]")
		}
		rows[p.Name] = &paramRow{name: p.Name, desc: desc}
	}
	for _, p := range mi.params {
		r := rows[p.Name]
		if r == nil {
			r = &paramRow{name: p.Name}
			rows[p.Name] = r
		}
		r.hasValue = p.Unreadable == ""
		r.value = p.Value
		r.writable = p.Writable
	}
	for _, opt := range kmod.Options(a.boot, e.Name) {
		name, value, _ := strings.Cut(opt, "=")
		if r := rows[name]; r != nil {
			r.boot = value
		} else {
			rows[name] = &paramRow{name: name, boot: value}
		}
	}
	out := make([]paramRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(x, y paramRow) int { return strings.Compare(x.name, y.name) })
	return out
}

func (a *App) openParams() error {
	e, ok := a.selectedModule()
	if !ok {
		return nil
	}
	mi := a.moduleInfo(e.Name)
	switch {
	case mi == nil:
		return a.showMessage("modinfo for " + e.Name + " is still loading; try again in a moment.")
	case mi.infoErr != nil:
		return a.showMessage("Cannot list the parameters of " + e.Name + ":\n" + errText(mi.infoErr))
	}
	rows := a.paramRows(e, mi)
	if len(rows) == 0 {
		return a.showMessage(e.Name + " has no parameters.")
	}
	a.paramModule = e.Name
	a.params.Set(rows)
	return a.openPopup(a.panel(viewParams))
}

func (a *App) renderParams() {
	v := a.view(viewParams)
	if v == nil {
		return
	}
	v.Clear()
	nameW, valueW := 0, 0
	for i := 0; i < a.params.Len(); i++ {
		r := a.params.At(i)
		nameW = max(nameW, gocuikit.StringWidth(r.name))
		valueW = max(valueW, gocuikit.StringWidth(r.value))
	}
	nameW, valueW = min(nameW, 28), min(valueW, 12)
	var sb strings.Builder
	sb.WriteString(dim(gocuikit.PadRight("parameter", nameW)+"  "+gocuikit.PadRight("now", valueW)+"  at next load") + "\n")
	for i := 0; i < a.params.Len(); i++ {
		r := a.params.At(i)
		now := dim("—")
		if r.hasValue {
			now = r.value
			if now == "" {
				now = dim(`""`)
			}
		}
		boot := dim("—")
		if r.boot != "" {
			boot = cyan(r.boot)
		}
		ro := ""
		if r.hasValue && !r.writable {
			ro = dim("  read-only now")
		}
		sb.WriteString(gocuikit.PadRight(r.name, nameW) + "  " + gocuikit.PadRight(now, valueW) + "  " + gocuikit.PadRight(boot, 12) + ro + "\n")
	}
	// The selected parameter's description, below the table.
	if r, ok := a.params.Selected(); ok && r.desc != "" {
		sb.WriteString("\n" + gocuikit.IndentWrap(dim(r.desc), v.InnerWidth(), 0) + "\n")
	}
	fmt.Fprint(v, sb.String())
	a.syncParamsSelection()
}

// syncParamsSelection highlights the selected parameter; row 0 is the header.
func (a *App) syncParamsSelection() {
	if v := a.view(viewParams); v != nil {
		v.FocusPoint(0, a.params.Index()+1, true)
		v.Footer = a.params.Footer()
	}
	a.renderBar()
}

func (a *App) editParam() error {
	r, ok := a.params.Selected()
	if !ok {
		return nil
	}
	a.valueErr = ""
	a.valuePrompt.Title = a.paramModule + "." + r.name + " ="
	if err := a.valuePrompt.Open(r.initial()); err != nil {
		return err
	}
	a.renderBar()
	return nil
}

func (a *App) submitValue() error {
	r, ok := a.params.Selected()
	if !a.valuePrompt.Active() || !ok {
		return nil
	}
	value := strings.TrimSpace(a.valuePrompt.Text())
	if err := kmod.ValidParamValue(value); err != nil {
		a.valueErr = err.Error()
		a.renderBar()
		return nil
	}
	return a.confirm(a.setParamAction(r, value))
}

func (a *App) clearParamBoot() error {
	r, ok := a.params.Selected()
	if !ok || r.boot == "" {
		return nil
	}
	return a.confirm(a.clearParamAction(r))
}
