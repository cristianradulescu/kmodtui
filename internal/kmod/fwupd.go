package kmod

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/cristianradulescu/gocuikit/termsafe"
)

// FwupdDevice is one device fwupd knows, from `fwupdmgr get-devices --json`.
type FwupdDevice struct {
	ID          string // fwupd's DeviceId, for `fwupdmgr update <id>`
	Name        string
	Vendor      string
	Version     string // current firmware version
	InstanceIDs []string
	Flags       []string // "updatable", "internal", "needs-reboot", ...
	Problems    []string // why an update cannot run now ("require-ac-power", ...)
	Upgrades    []string // versions of known releases newer than Version
}

// Updatable reports whether fwupd can update the device.
func (d FwupdDevice) Updatable() bool { return slices.Contains(d.Flags, "updatable") }

// FwupdFixture is where a fixture root keeps captured `fwupdmgr get-devices
// --json` output: fwupd has no way to describe another root, and kmodtui
// never shows the live machine's devices next to a fixture's.
const FwupdFixture = "/var/lib/kmodtui-fixture/fwupdmgr-get-devices.json"

// ErrNoFwupd means fwupdmgr is not installed: kmodtui then shows nothing
// about device firmware.
var ErrNoFwupd = errors.New("fwupdmgr is not installed (Ubuntu package: fwupd)")

// FwupdDevices lists the devices fwupd knows, with their firmware versions
// and the releases its local metadata offers; it never downloads anything
// (that is `fwupdmgr refresh`). It works as a regular user. When fwupdmgr
// is not installed the error is ErrNoFwupd.
func (s *Source) FwupdDevices() ([]FwupdDevice, Op) {
	op := Op{Desc: "Device firmware known to fwupd", Cmd: "fwupdmgr get-devices --json"}
	var out []byte
	var err error
	if s.Live() {
		if _, err := s.Runner.LookPath("fwupdmgr"); err != nil {
			op.Err = ErrNoFwupd
			return nil, op
		}
		out, err = s.Runner.Run("fwupdmgr", "get-devices", "--json")
	} else {
		out, err = s.readFile(FwupdFixture)
		if errors.Is(err, fs.ErrNotExist) {
			err = ErrNoFwupd
		}
	}
	if err != nil {
		op.Err = err
		return nil, op
	}
	devs, err := ParseFwupdDevices(out)
	op.Err = err
	return devs, op
}

// ParseFwupdDevices parses `fwupdmgr get-devices --json`. A release counts
// as an upgrade when fwupd flags it "is-upgrade".
func ParseFwupdDevices(b []byte) ([]FwupdDevice, error) {
	var doc struct {
		Devices []struct {
			DeviceID    string `json:"DeviceId"`
			Name        string
			Vendor      string
			Version     string
			InstanceIDs []string `json:"InstanceIds"`
			Flags       []string
			Problems    []string
			Releases    []struct {
				Version string
				Flags   []string
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, errors.New("cannot parse fwupdmgr output: " + err.Error())
	}
	devs := make([]FwupdDevice, 0, len(doc.Devices))
	for _, d := range doc.Devices {
		fd := FwupdDevice{
			ID:          termsafe.String(d.DeviceID),
			Name:        termsafe.String(d.Name),
			Vendor:      termsafe.String(d.Vendor),
			Version:     termsafe.String(d.Version),
			InstanceIDs: cleanAll(d.InstanceIDs),
			Flags:       cleanAll(d.Flags),
			Problems:    cleanAll(d.Problems),
		}
		for _, r := range d.Releases {
			if slices.Contains(r.Flags, "is-upgrade") {
				fd.Upgrades = append(fd.Upgrades, termsafe.String(r.Version))
			}
		}
		devs = append(devs, fd)
	}
	return devs, nil
}

func cleanAll(ss []string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, termsafe.String(s))
	}
	return out
}

// FwupdFor returns the fwupd devices that are d, matched by vendor and
// product ID: fwupd's instance IDs PCI\VEN_1022&DEV_15DF, USB\VID_13D3&
// PID_5406, and NVME\VEN_1344&DEV_5405 for the NVMe controller at that PCI
// function. Serio devices have no IDs and never match.
func FwupdFor(d Device, fw []FwupdDevice) []FwupdDevice {
	if d.VendorID == "" || d.ProductID == "" {
		return nil
	}
	v, p := strings.ToUpper(d.VendorID), strings.ToUpper(d.ProductID)
	var keys []string
	switch d.Bus {
	case "pci":
		keys = []string{`PCI\VEN_` + v + `&DEV_` + p, `NVME\VEN_` + v + `&DEV_` + p}
	case "usb":
		keys = []string{`USB\VID_` + v + `&PID_` + p}
	}
	var out []FwupdDevice
	for _, f := range fw {
		if slices.ContainsFunc(f.InstanceIDs, func(id string) bool {
			return slices.ContainsFunc(keys, func(k string) bool { return id == k || strings.HasPrefix(id, k+"&") })
		}) {
			out = append(out, f)
		}
	}
	return out
}
