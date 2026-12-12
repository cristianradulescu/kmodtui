package kmod

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFwupdDevicesFixture(t *testing.T) {
	src, _ := fixtureSource(t)
	fw, op := src.FwupdDevices()
	if op.Err != nil {
		t.Fatal(op.Err)
	}
	assertEqual(t, "cmd", op.Cmd, "fwupdmgr get-devices --json")
	byName := map[string]FwupdDevice{}
	for _, d := range fw {
		if _, dup := byName[d.Name]; !dup {
			byName[d.Name] = d
		}
	}
	// Real entries (Serial removed).
	nvme := byName["MTFDHBA512TDV"]
	assertEqual(t, "nvme version", nvme.Version, "3011P4LN")
	assertEqual(t, "nvme updatable", nvme.Updatable(), true)
	assertEqual(t, "nvme upgrades", nvme.Upgrades, []string(nil)) // its only release is the current one
	sys := byName["System Firmware"]
	assertEqual(t, "system firmware upgrades", sys.Upgrades, []string(nil)) // the other release is a downgrade
	psp := byName["Secure Processor"]
	assertEqual(t, "psp", []any{psp.Version, psp.Updatable(), psp.InstanceIDs}, []any{"00.11.00.85", false, []string{`PCI\VEN_1022&DEV_15DF`}})
	// Crafted for the fixture's NVMe: a newer release in the metadata.
	wd := byName["WD PC SN7100S"]
	assertEqual(t, "wd", []any{wd.ID, wd.Version, wd.Upgrades}, []any{"crafted0nvme0000000000000000000000000000", "7615M0WD", []string{"7618M0WD"}})
}

func TestFwupdFor(t *testing.T) {
	src, _ := fixtureSource(t)
	fw, _ := src.FwupdDevices()
	devs, _ := src.Devices(nil)
	byAddr := map[string]Device{}
	for _, d := range devs {
		byAddr[d.Addr] = d
	}
	names := func(addr string) []string {
		var out []string
		for _, f := range FwupdFor(byAddr[addr], fw) {
			out = append(out, f.Name+" "+f.Version)
		}
		return out
	}
	assertEqual(t, "nvme (NVME\\ instance ID of the PCI function)", names("0000:bf:00.0"), []string{"WD PC SN7100S 7615M0WD"})
	assertEqual(t, "usb camera", names("1-1"), []string{"Integrated Camera 10.10"})
	assertEqual(t, "gpu (fwupd lists no PCI instance ID for it)", names("0000:c2:00.0"), []string(nil))
	assertEqual(t, "serio (no IDs)", names("serio1"), []string(nil))

	// The real camera's USB ID matches a USB device with that ID only.
	cam := Device{Bus: "usb", VendorID: "13d3", ProductID: "5406"}
	assertEqual(t, "real camera", len(FwupdFor(cam, fw)), 1)
	assertEqual(t, "same IDs on PCI", len(FwupdFor(Device{Bus: "pci", VendorID: "13d3", ProductID: "5406"}, fw)), 0)
}

func TestFwupdAvailability(t *testing.T) {
	// Live system with fwupdmgr installed: it is run.
	b, err := os.ReadFile(filepath.Join(fixtureRoot, FwupdFixture))
	if err != nil {
		t.Fatal(err)
	}
	live := &Source{Root: "/", Runner: &fakeRunner{outputs: map[string]string{"fwupdmgr get-devices --json": string(b)}}}
	fw, op := live.FwupdDevices()
	if op.Err != nil || len(fw) == 0 {
		t.Errorf("installed: %d devices, err %v", len(fw), op.Err)
	}

	// Not installed: nothing is run, and the error says so.
	runner := &fakeRunner{}
	fw, op = (&Source{Root: "/", Runner: runner}).FwupdDevices()
	if !errors.Is(op.Err, ErrNoFwupd) || fw != nil || len(runner.calls) != 0 {
		t.Errorf("not installed: devices %v, err %v, calls %v", fw, op.Err, runner.calls)
	}

	// A fixture root without the captured output counts as not installed.
	_, op = emptySource(t).FwupdDevices()
	if !errors.Is(op.Err, ErrNoFwupd) {
		t.Errorf("empty root: err %v, want ErrNoFwupd", op.Err)
	}

	// Garbage output is an error, not a panic.
	if _, err := ParseFwupdDevices([]byte("not json")); err == nil {
		t.Error("want an error for invalid JSON")
	}
}
