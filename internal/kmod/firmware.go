package kmod

import (
	"path"
	"strings"
)

// Firmware is one file a module may request from the kernel's firmware
// loader, as listed by modinfo ("firmware:" lines).
type Firmware struct {
	Name string // as listed: "amdgpu/navi12_gpu_info.bin"; may hold * ? [ wildcards
	Path string // where it was found; "" if missing
}

// firmwareSuffixes: the loader also finds compressed files (Ubuntu ships
// linux-firmware compressed with zstd).
var firmwareSuffixes = []string{"", ".zst", ".xz"}

// FirmwareDirs are the directories the kernel's firmware loader searches,
// in order (drivers/base/firmware_loader/main.c, without the optional
// firmware_class.path).
func FirmwareDirs(release string) []string {
	return []string{
		"/lib/firmware/updates/" + release,
		"/lib/firmware/updates",
		"/lib/firmware/" + release,
		"/lib/firmware",
	}
}

// FindFirmware looks for each of module's firmware files in the loader's
// directories. A wildcard entry counts as present if any file matches.
// Most drivers for many chips list the files of all of them, so missing
// files are normal; see FirmwareMentioned for the ones that matter.
func (s *Source) FindFirmware(module string, names []string, release string) ([]Firmware, Op) {
	op := Op{
		Desc: "Firmware files of " + module,
		Cmd:  `for f in $(modinfo -F firmware ` + module + `); do ls /lib/firmware/$f* >/dev/null 2>&1 || echo "missing: $f"; done`,
	}
	var dirs []string
	for _, d := range FirmwareDirs(release) {
		if s.exists(d) {
			dirs = append(dirs, d)
		}
	}
	out := make([]Firmware, 0, len(names))
	for _, n := range names {
		out = append(out, Firmware{Name: n, Path: s.findFirmware(dirs, n)})
	}
	return out, op
}

func (s *Source) findFirmware(dirs []string, name string) string {
	glob := strings.ContainsAny(name, "*?[")
	for _, d := range dirs {
		if !glob {
			for _, suf := range firmwareSuffixes {
				if p := path.Join(d, name+suf); s.exists(p) {
					return p
				}
			}
			continue
		}
		dir, pattern := path.Split(path.Join(d, name))
		entries, err := s.readDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			for _, suf := range firmwareSuffixes {
				base, ok := strings.CutSuffix(e.Name(), suf)
				if m, _ := path.Match(pattern, base); ok && m {
					return path.Join(dir, e.Name())
				}
			}
		}
	}
	return ""
}

// FirmwareMentioned returns the files of missing that kernel messages
// name: a missing file the kernel asked for this boot failed to load
// ("Direct firmware load for amdgpu/x.bin failed with error -2").
func FirmwareMentioned(missing []string, lines []LogLine) []string {
	var out []string
	for _, f := range missing {
		for _, l := range lines {
			if strings.Contains(l.Msg, f) {
				out = append(out, f)
				break
			}
		}
	}
	return out
}
