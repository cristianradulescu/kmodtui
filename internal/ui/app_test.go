package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jesseduffield/gocui"

	"github.com/cristianradulescu/kmodtui/internal/kmod"
)

// The kmod fixtures double as UI fixtures.
const (
	fixtureRoot    = "../kmod/testdata/root"
	fixtureModinfo = "../kmod/testdata/modinfo"
)

// fixtureRunner answers modinfo from the kmod fixtures; anything else
// behaves like a missing binary.
type fixtureRunner struct{}

// LookPath: optional tools are looked up on the live system only; a
// fixture root keeps their output in files instead.
func (fixtureRunner) LookPath(name string) (string, error) {
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func (fixtureRunner) Run(name string, args ...string) ([]byte, error) {
	if name == "journalctl" {
		// Real lines from the machine the fixtures come from.
		pattern := args[len(args)-1]
		switch {
		case strings.Contains(pattern, "nvme"):
			return []byte("2026-10-31T07:48:02+02:00 crimson-labs-01 kernel: nvme nvme0: 16/0/0 default/read/poll queues\n" +
				"2026-10-24T18:24:08+03:00 crimson-labs-01 kernel: nvme 0000:bf:00.0: platform quirk: setting simple suspend\n"), nil
		case strings.Contains(pattern, `cyan_skillfish_gpu_info`):
			// Crafted, in firmware_class's format: the fixture machine has
			// no failed firmware load.
			return []byte("2026-10-24T18:24:09+03:00 crimson-labs-01 kernel: amdgpu 0000:c2:00.0: Direct firmware load for amdgpu/cyan_skillfish_gpu_info.bin failed with error -2\n"), nil
		case strings.Contains(pattern, `0000:c2:00\.0`):
			return []byte("2026-10-24T18:24:10+03:00 crimson-labs-01 kernel: amdgpu 0000:c2:00.0: enabling device (0006 -> 0007)\n"), nil
		}
		return []byte("-- No entries --\n"), errors.New("journalctl: exit status 1")
	}
	if name == "modprobe" && slices.Contains(args, "-n") {
		mod := args[len(args)-1]
		if slices.Contains(args, "-r") {
			return []byte("rmmod " + mod + "\n"), nil
		}
		return []byte("insmod /lib/modules/7.0.0-38-generic/kernel/" + mod + ".ko.zst\n"), nil
	}
	if name == "modinfo" && len(args) > 0 {
		mod := args[len(args)-1]
		b, err := os.ReadFile(filepath.Join(fixtureModinfo, mod+".txt"))
		if err != nil {
			return nil, fmt.Errorf("modinfo: exit status 1: modinfo: ERROR: Module %s not found.", mod)
		}
		return b, nil
	}
	return nil, &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// fakeExecutor records helper invocations instead of running pkexec.
type fakeExecutor struct {
	unavailable error
	calls       [][]string
	output      string
	err         error
	onRun       func(args []string) // simulates the helper's effect on the root
}

func (f *fakeExecutor) available() error { return f.unavailable }

func (f *fakeExecutor) run(args []string) (string, error) {
	f.calls = append(f.calls, args)
	if f.onRun != nil {
		f.onRun(args)
	}
	return f.output, f.err
}

// newTestApp renders the app headlessly. gocui keeps the screen in a package
// global, so these tests must not run in parallel.
func newTestApp(t *testing.T, root string, w, h int) *App {
	t.Helper()
	return newTestAppAs(t, root, w, h, 1000)
}

// newTestAppAs is newTestApp running as the given effective user id, so
// tests behave the same whether or not they run as root.
func newTestAppAs(t *testing.T, root string, w, h, euid int) *App {
	t.Helper()
	g, err := gocui.NewGui(gocui.NewGuiOpts{OutputMode: gocui.OutputTrue, Headless: true, Width: w, Height: h})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Close)
	a := New(&kmod.Source{Root: root, Runner: fixtureRunner{}})
	a.background = func(work func() func()) { work()() }
	a.exec = &fakeExecutor{}
	a.euid = euid
	if err := a.init(g); err != nil {
		t.Fatal(err)
	}
	a.redraw(t)
	return a
}

func (a *App) redraw(t *testing.T) {
	t.Helper()
	if err := a.g.ForceLayoutAndRedraw(); err != nil {
		t.Fatal(err)
	}
}

// press dispatches a key through the binding table the way gocui does:
// the focused view's binding first; if it declines (ErrKeybindingNotHandled),
// the first global binding for the key. Whatever error is left goes through
// the Gui's ErrorHandler, as gocui's event loop does, and a non-nil result
// is what would end MainLoop.
func (a *App) press(t *testing.T, key any) error {
	t.Helper()
	cur := a.currentView()
	var err error
	handled := false
	for _, global := range []bool{false, true} {
		for _, b := range a.bindings {
			if (b.views == nil) != global || !slices.Contains(b.keys, key) {
				continue
			}
			if !global && !slices.Contains(b.views, cur) {
				continue
			}
			err = a.wrap(b)(a.g, a.g.CurrentView())
			handled = !errors.Is(err, gocui.ErrKeybindingNotHandled)
			break
		}
		if handled {
			break
		}
	}
	if err != nil && !errors.Is(err, gocui.ErrQuit) && a.g.ErrorHandler != nil {
		err = a.g.ErrorHandler(err)
	}
	a.redraw(t)
	return err
}

// typeText feeds runes to the focused editable view through its editor.
func (a *App) typeText(t *testing.T, s string) {
	t.Helper()
	v := a.g.CurrentView()
	for _, ch := range s {
		v.Editor.Edit(v, 0, ch, gocui.ModNone)
	}
	a.redraw(t)
}

func (a *App) screen() string { return a.g.Snapshot() }

func (a *App) viewText(t *testing.T, name string) string {
	t.Helper()
	v, err := a.g.View(name)
	if err != nil {
		t.Fatalf("view %s: %v", name, err)
	}
	return v.Buffer()
}

// logText is the command log before wrapping.
func (a *App) logText() string { return stripSGR(strings.Join(a.logLines, "\n")) }

// flat collapses whitespace so assertions survive word wrapping.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

func assertContains(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(flat(text), flat(w)) {
			t.Errorf("%s: missing %q in:\n%s", what, w, text)
		}
	}
}

func assertNotContains(t *testing.T, what, text string, unwanted ...string) {
	t.Helper()
	for _, w := range unwanted {
		if strings.Contains(flat(text), flat(w)) {
			t.Errorf("%s: unexpected %q in:\n%s", what, w, text)
		}
	}
}

func TestStartupScreen(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := newTestApp(t, fixtureRoot, size[0], size[1])
			screen := a.screen()
			assertContains(t, "screen", screen,
				"[1]─Status", "[2]─Modules - Devices", "[3]─Boot config - All files", "[4]─Changes", "[0]─Details", "Command log",
				"7.0.0-38-generic", "disabled (setup mode)", "OE (12288)",
				"amdgpu", "1 of 29",
				"╭", "╯",
				"Filter: /",
			)
			if a.currentView() != viewModules {
				t.Errorf("focus = %q, want modules", a.currentView())
			}
			// Details of the first module, with modinfo loaded.
			assertContains(t, "details", a.viewText(t, viewDetails),
				"amdgpu", "AMD GPU", "signed by Build time autogenerated kernel key", "pci c2:00.0", "Parameters (97)",
				"aspm", "= -1", "$ modinfo amdgpu")
			assertContains(t, "log", a.logText(),
				"$ uname -r", "$ lsmod  # List loaded modules", "$ lspci -nnk", "$ modinfo amdgpu")
		})
	}
}

func TestEmptyRootShowsErrors(t *testing.T) {
	a := newTestApp(t, t.TempDir(), 120, 40)
	assertContains(t, "modules", a.viewText(t, viewModules), "Cannot list modules", "no such file or directory")
	assertContains(t, "status", a.viewText(t, viewStatus), "Kernel      unknown", "not supported", "Taint       unknown")
	assertContains(t, "boot", a.viewText(t, viewBoot), "No entries managed by kmodtui")
	assertContains(t, "log", a.logText(), "/proc/modules: no such file or directory")
	if err := a.press(t, ']'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "devices", a.viewText(t, viewModules), "Cannot list devices")
	if err := a.press(t, '1'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "status details", a.viewText(t, viewDetails), "no such file or directory")
}

func TestNavigationAndFocus(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	if err := a.press(t, 'j'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "2 of 29")
	assertContains(t, "details", a.viewText(t, viewDetails), "amdxcp")

	if err := a.press(t, 'G'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "29 of 29")
	assertContains(t, "details", a.viewText(t, viewDetails), "videobuf2_common", "modinfo: exit status 1")
	if err := a.press(t, 'g'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "1 of 29")

	// Out-of-tree, unsigned, tainting module.
	a.mods.selectKey("vboxdrv")
	a.syncModulesSelection()
	a.renderDetails()
	assertContains(t, "details", a.viewText(t, viewDetails), "vboxdrv", "unsigned", "out-of-tree", "Taint        OE",
		"Used by      vboxnetadp, vboxnetflt", "Needed by    2, any depth: vboxnetadp, vboxnetflt")
	assertContains(t, "modules", a.viewText(t, viewModules), "vboxdrv OE")

	tests := []struct {
		key     any
		focus   string
		details string
	}{
		{'1', viewStatus, "Tainted by"},
		{'3', viewBoot, "blacklist pcspkr"},
		// The fixture blacklists uvcvideo while it is loaded: a pending change.
		{'4', viewChanges, "uvcvideo is blacklisted but loaded"},
		{'0', viewDetails, "uvcvideo is blacklisted but loaded"}, // Details keeps the last left panel
		{gocui.KeyTab, viewLog, "uvcvideo is blacklisted but loaded"},
		{gocui.KeyTab, viewStatus, "Tainted by"},
		{gocui.KeyBacktab, viewLog, "Tainted by"},
		{'2', viewModules, "vboxdrv"},
	}
	for _, tt := range tests {
		if err := a.press(t, tt.key); err != nil {
			t.Fatal(err)
		}
		if a.currentView() != tt.focus {
			t.Fatalf("after %v: focus = %q, want %q", tt.key, a.currentView(), tt.focus)
		}
		assertContains(t, fmt.Sprintf("details after %v", tt.key), a.viewText(t, viewDetails), tt.details)
	}
}

func TestBootPanel(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	assertContains(t, "boot", a.viewText(t, viewBoot), "blacklist", "pcspkr", "load at boot", "vboxdrv")
	if err := a.press(t, '3'); err != nil {
		t.Fatal(err)
	}
	if err := a.press(t, 'j'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "details", a.viewText(t, viewDetails),
		"blacklist uvcvideo", "/etc/modprobe.d/kmodtui.conf (line 3)", "$ modprobe --showconfig | grep -w uvcvideo")
	assertContains(t, "screen", a.screen(), "2 of 3")
}

func TestFilter(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	if err := a.press(t, '/'); err != nil {
		t.Fatal(err)
	}
	if a.currentView() != viewFilter {
		t.Fatalf("focus = %q, want filter", a.currentView())
	}
	a.typeText(t, "nvme-c")
	// "nvme-c" is normalized to "nvme_c": only nvme_core matches.
	assertContains(t, "screen", a.screen(), "Filter: nvme-c", "filter: nvme-c · 1 of 1", "[2]─Modules - Devices")
	assertContains(t, "modules", a.viewText(t, viewModules), "nvme_core")
	assertNotContains(t, "modules", a.viewText(t, viewModules), "amdgpu", "nvme_auth")

	// Enter keeps the filter; Esc in the list clears it.
	if err := a.press(t, gocui.KeyEnter); err != nil {
		t.Fatal(err)
	}
	if a.currentView() != viewModules {
		t.Fatalf("focus = %q, want modules", a.currentView())
	}
	assertContains(t, "screen", a.screen(), "filter: nvme-c", "Clear filter: esc")
	if err := a.press(t, gocui.KeyEsc); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "of 29")
	assertNotContains(t, "screen", a.screen(), "filter:")

	// Esc in the prompt cancels.
	if err := a.press(t, '/'); err != nil {
		t.Fatal(err)
	}
	a.typeText(t, "zzz")
	assertContains(t, "modules", a.viewText(t, viewModules), "No modules match the filter")
	if err := a.press(t, gocui.KeyEsc); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "1 of 29")
}

// A filter that matches only modules the loaded-only view leaves out says
// so, and A shows them.
func TestFilterHintsAtAllModules(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	a.mustPress(t, '/')
	a.typeText(t, "r8169")
	assertContains(t, "modules", flat(a.viewText(t, viewModules)),
		"No loaded module matches the filter.", "1 more in all modules: press A")
	a.mustPress(t, gocui.KeyEnter, 'A')
	if e, ok := a.mods.selected(); !ok || e.Name != "r8169" {
		t.Errorf("selected %q, want r8169", e.Name)
	}
	// Matching nothing anywhere keeps the plain message.
	a.mustPress(t, 'A', '/')
	a.typeText(t, "zzz")
	assertNotContains(t, "modules", a.viewText(t, viewModules), "press A")
}

func TestShowAllModules(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	assertContains(t, "bar", a.viewText(t, viewOptions), "All modules: A")
	if err := a.press(t, 'A'); err != nil {
		t.Fatal(err)
	}
	// 28 loaded + 3 available + 4 built-in.
	assertContains(t, "screen", a.screen(), "all · 1 of 41")
	assertContains(t, "bar", a.viewText(t, viewOptions), "Loaded only: A")
	modules := a.viewText(t, viewModules)
	assertContains(t, "modules", modules, "○ e1000e", "■ ext4", "built-in", "● amdgpu")

	a.mods.selectKey("e1000e")
	a.syncModulesSelection()
	a.renderDetails()
	assertContains(t, "details", a.viewText(t, viewDetails), "not loaded", "$ modprobe --show-depends e1000e")
	assertNotContains(t, "details", a.viewText(t, viewDetails), "/sys/module/e1000e/parameters")
	assertContains(t, "log", a.logText(), "List all available modules")
}

func TestDevicesTab(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	if err := a.press(t, ']'); err != nil {
		t.Fatal(err)
	}
	devices := a.viewText(t, viewModules)
	assertContains(t, "devices", devices, "c2:00.0", "Krackan [Radeon", "amdgpu", "amdxdna?", "usb 1-1", "Integrated Cam", "uvcvideo", "snd_hda_intel")
	assertContains(t, "bar", a.viewText(t, viewOptions), "Go to module: enter")
	assertNotContains(t, "bar", a.viewText(t, viewOptions), "All modules: A")

	// Unbound NPU: candidates from modules.alias and the resolve-alias command.
	a.devs.selectKey("pci0000:c3:00.1")
	a.syncModulesSelection()
	a.renderDetails()
	assertContains(t, "details", a.viewText(t, viewDetails), "none bound", "amdxdna (from modules.alias)",
		"$ modprobe --resolve-alias", "pci:v00001022d000017F0sv000017AAsd00003820bc11sc80i00")

	// Enter on an unbound device whose module is not loaded switches to "all".
	if err := a.press(t, gocui.KeyEnter); err != nil {
		t.Fatal(err)
	}
	if a.tab != tabModules || !a.showAll {
		t.Fatalf("tab=%d showAll=%v, want modules tab with all modules", a.tab, a.showAll)
	}
	if e, _ := a.mods.selected(); e.Name != "amdxdna" {
		t.Errorf("selected %q, want amdxdna", e.Name)
	}

	// USB device details list each interface.
	if err := a.press(t, ']'); err != nil {
		t.Fatal(err)
	}
	a.devs.selectKey("usb1-1")
	a.renderDetails()
	assertContains(t, "usb details", a.viewText(t, viewDetails),
		"1-1:1.0  Video     uvcvideo (loaded)", "1-1:1.4  class fe  none bound", "usb:v174Fp1826d1010dcEFdsc02dp01icFEisc01ip01in04",
		"$ lsusb -d 174f:1826")
}

func TestHelpPopup(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	if err := a.press(t, '?'); err != nil {
		t.Fatal(err)
	}
	if a.currentView() != viewHelp {
		t.Fatalf("focus = %q, want help", a.currentView())
	}
	assertContains(t, "help", a.viewText(t, viewHelp), "Global", "Focus Status", "Toggle loaded / all modules", "Filter prompt")
	// Global keys are inert while the popup is open; q closes it.
	if err := a.press(t, '1'); err != nil {
		t.Fatal(err)
	}
	if a.currentView() != viewHelp {
		t.Fatalf("'1' moved focus to %q while help was open", a.currentView())
	}
	if err := a.press(t, 'q'); err != nil {
		t.Fatalf("q in help should close it, got %v", err)
	}
	if a.currentView() != viewModules {
		t.Errorf("focus = %q, want modules", a.currentView())
	}
	if err := a.press(t, 'q'); !errors.Is(err, gocui.ErrQuit) {
		t.Errorf("q outside help = %v, want ErrQuit", err)
	}

	// Closing help returns to the view it was opened from, not the left panel.
	for _, key := range []any{'0', '?', gocui.KeyEsc} {
		if err := a.press(t, key); err != nil {
			t.Fatal(err)
		}
	}
	if a.currentView() != viewDetails {
		t.Errorf("focus after closing help = %q, want details", a.currentView())
	}
}

func TestRefreshKeepsSelection(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 120, 40)
	if err := a.press(t, 'j'); err != nil {
		t.Fatal(err)
	}
	if err := a.press(t, 'R'); err != nil {
		t.Fatal(err)
	}
	assertContains(t, "screen", a.screen(), "2 of 29")
	if n := strings.Count(a.logText(), "$ lsmod"); n != 2 {
		t.Errorf("lsmod logged %d times, want 2", n)
	}
}

// Tiny terminals degrade (panels overlap or fall off screen) but never fail.
func TestTinyTerminal(t *testing.T) {
	for _, size := range [][2]int{{10, 3}, {20, 6}, {40, 10}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := newTestApp(t, fixtureRoot, size[0], size[1])
			for _, key := range []any{']', 'j', '?', gocui.KeyEsc, '/', gocui.KeyEsc, '0', 'j'} {
				if err := a.press(t, key); err != nil {
					t.Fatalf("key %v: %v", key, err)
				}
			}
		})
	}
}

// A device whose product string contains escape sequences and a newline must
// render as one inert row, keeping rows and list items aligned.
func TestHostileDeviceStringsStayOnOneRow(t *testing.T) {
	root := t.TempDir()
	dev := filepath.Join(root, "sys/bus/usb/devices/2-1")
	if err := os.MkdirAll(dev, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"idVendor": "dead\n", "idProduct": "beef\n", "product": "Evil\x1b[2J\nFake row\n",
	} {
		if err := os.WriteFile(filepath.Join(dev, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newTestApp(t, root, 120, 40)
	if err := a.press(t, ']'); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimRight(a.viewText(t, viewModules), "\n"), "\n")
	if len(rows) != 1 || !strings.Contains(rows[0], "Evil�[2J�Fake") {
		t.Errorf("device rows = %q, want one row with the escape neutralized", rows)
	}
}

// Started as root, kmodtui says once that it does not need to be; as a
// normal user it opens straight on the Modules panel.
func TestRootWarning(t *testing.T) {
	a := newTestAppAs(t, fixtureRoot, 140, 45, 0)
	if a.currentView() != viewMessage {
		t.Fatalf("focus = %q, want the message popup", a.currentView())
	}
	assertContains(t, "message", flat(stripSGR(a.viewText(t, viewMessage))),
		"kmodtui is running as root, which it does not need.",
		"Run it as your normal user.", "polkit approves every change without asking")
	assertContains(t, "log", a.logText(), "$ id -u  # kmodtui runs as root, which it does not need")
	a.mustPress(t, gocui.KeyEsc)
	if a.currentView() != viewModules || a.topPopup() != "" {
		t.Errorf("after closing: focus %q, popups %v; want modules, none", a.currentView(), a.popups)
	}
}

func TestNoRootWarningForNormalUser(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 140, 45)
	if a.currentView() != viewModules || a.topPopup() != "" {
		t.Errorf("focus %q, popups %v; want modules, none", a.currentView(), a.popups)
	}
	if strings.Contains(a.logText(), "id -u") {
		t.Error("the root check was logged for a normal user")
	}
}

// The PS/2 touchpad is a serio device: listed with its input name, with
// Details from sysfs, and enter opens psmouse.
func TestSerioTouchpad(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 140, 45)
	a.mustPress(t, ']')
	assertContains(t, "devices", a.viewText(t, viewModules), "serio serio1", "SynPS/2 Synaptics", "psmouse", "serio serio0", "atkbd")

	a.devs.selectKey("serioserio1")
	a.syncModulesSelection()
	a.renderDetails()
	assertContains(t, "details", flat(stripSGR(a.viewText(t, viewDetails))),
		"Address serio serio1", "Port i8042 AUX port", "Input SynPS/2 Synaptics TouchPad",
		"Driver psmouse", "Modalias serio:ty01pr00id00ex00",
		"$ grep -H . /sys/bus/serio/devices/serio1/description /sys/bus/serio/devices/serio1/input/*/name",
		"$ readlink /sys/bus/serio/devices/serio1/driver",
		`--grep '\b(?:serio1)\b'`)
	assertNotContains(t, "details", a.viewText(t, viewDetails), "Vendor")

	a.mustPress(t, gocui.KeyEnter)
	if e, _ := a.mods.selected(); a.tab != tabModules || e.Name != "psmouse" {
		t.Fatalf("tab=%d selected %q, want psmouse in the modules tab", a.tab, e.Name)
	}
	// Unloading it takes the touchpad and the TrackPoint: only y runs it.
	a.mustPress(t, 'u')
	assertContains(t, "confirm", flat(stripSGR(a.viewText(t, viewConfirm))),
		"drives input device serio serio1 (SynPS/2 Synaptics TouchPad)",
		"drives input device serio serio6 (TPPS/2 Elan TrackPoint)", "y: run anyway")
}

// Firmware files: present ones are counted; a missing one is red when the
// kernel log shows the kernel asked for it, plain otherwise.
func TestFirmwareInDetails(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 140, 60)
	a.selectModule(t, "mt7925e")
	assertContains(t, "details", flat(stripSGR(a.viewText(t, viewDetails))), "Firmware 2 files, all present",
		`$ for f in $(modinfo -F firmware mt7925e); do ls /lib/firmware/$f* >/dev/null 2>&1 || echo "missing: $f"; done`)
}

func TestMissingFirmwareInDetails(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixtureRoot)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "lib/firmware/amdgpu/navi12_gpu_info.bin.zst")); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, root, 140, 60)
	a.selectModule(t, "amdgpu")
	text := flat(stripSGR(a.viewText(t, viewDetails)))
	assertContains(t, "details", text, "Firmware 3 files, 2 missing",
		"amdgpu/cyan_skillfish_gpu_info.bin missing, and the kernel asked for it this boot",
		"amdgpu/navi12_gpu_info.bin missing, not in this boot's kernel log",
		`--grep '\b(?:amdgpu/cyan_skillfish_gpu_info\.bin|amdgpu/navi12_gpu_info\.bin)\b'`)
	assertNotContains(t, "details", text, "arcturus")
	assertContains(t, "log", a.logText(), "# Firmware files of amdgpu")
}

func (a *App) selectDevice(t *testing.T, key string) string {
	t.Helper()
	if a.tab != tabDevices {
		a.mustPress(t, ']')
	}
	if !a.devs.selectKey(key) {
		t.Fatalf("device %s not in the list", key)
	}
	a.syncModulesSelection()
	a.renderDetails()
	return flat(stripSGR(a.viewText(t, viewDetails)))
}

// Device firmware from fwupd, matched by vendor and product ID.
func TestFwupdInDeviceDetails(t *testing.T) {
	a := newTestApp(t, fixtureRoot, 140, 60)
	assertContains(t, "log", a.logText(), "$ fwupdmgr get-devices --json  # Device firmware known to fwupd")

	assertContains(t, "nvme", a.selectDevice(t, "pci0000:bf:00.0"),
		"Firmware 7615M0WD (fwupd: WD PC SN7100S)", "update available: 7618M0WD (per fwupd's local metadata)",
		"$ fwupdmgr get-devices --json", "$ fwupdmgr update crafted0nvme0000000000000000000000000000")
	assertContains(t, "camera", a.selectDevice(t, "usb1-1"), "Firmware 10.10 (fwupd: Integrated Camera)", "not updatable through fwupd")
	assertNotContains(t, "gpu", a.selectDevice(t, "pci0000:c2:00.0"), "fwupd")
}

// Without fwupdmgr nothing about device firmware is shown; the log says why.
func TestFwupdNotAvailable(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixtureRoot)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, kmod.FwupdFixture)); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, root, 140, 60)
	assertContains(t, "log", a.logText(), "Device firmware versions are not shown: fwupdmgr is not installed (Ubuntu package: fwupd)")
	assertNotContains(t, "log", a.logText(), "$ fwupdmgr")
	text := a.selectDevice(t, "pci0000:bf:00.0")
	assertNotContains(t, "nvme", text, "fwupd", "Firmware")
}
