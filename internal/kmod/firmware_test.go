package kmod

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindFirmwareFixture(t *testing.T) {
	src, _ := fixtureSource(t)
	names := []string{ // modinfo amdgpu (trimmed fixture)
		"amdgpu/cyan_skillfish_gpu_info.bin",
		"amdgpu/navi12_gpu_info.bin",
		"amdgpu/arcturus_gpu_info.bin",
	}
	fw, op := src.FindFirmware("amdgpu", names, release)
	assertEqual(t, "cmd", op.Cmd,
		`for f in $(modinfo -F firmware amdgpu); do ls /lib/firmware/$f* >/dev/null 2>&1 || echo "missing: $f"; done`)
	assertEqual(t, "firmware", fw, []Firmware{
		{Name: "amdgpu/cyan_skillfish_gpu_info.bin"},
		{Name: "amdgpu/navi12_gpu_info.bin", Path: "/lib/firmware/amdgpu/navi12_gpu_info.bin.zst"},
		{Name: "amdgpu/arcturus_gpu_info.bin", Path: "/lib/firmware/amdgpu/arcturus_gpu_info.bin.zst"},
	})
}

// The loader's search order, compression suffixes and wildcard entries
// (brcmfmac lists "brcm/brcmfmac*-pcie.*.bin").
func TestFindFirmwareSearch(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{
		"lib/firmware/a.bin",
		"lib/firmware/updates/a.bin.zst", // updates/ wins over the base directory
		"lib/firmware/r/only-for-release.bin.xz",
		"lib/firmware/brcm/brcmfmac4350-pcie.Apple Inc.-MacBookPro11,1.bin.zst",
	} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := &Source{Root: root}
	fw, _ := src.FindFirmware("m", []string{
		"a.bin", "only-for-release.bin", "brcm/brcmfmac*-pcie.*.bin", "brcm/brcmfmac*-sdio.*.bin", "nope.bin",
	}, "r")
	assertEqual(t, "firmware", fw, []Firmware{
		{Name: "a.bin", Path: "/lib/firmware/updates/a.bin.zst"},
		{Name: "only-for-release.bin", Path: "/lib/firmware/r/only-for-release.bin.xz"},
		{Name: "brcm/brcmfmac*-pcie.*.bin", Path: "/lib/firmware/brcm/brcmfmac4350-pcie.Apple Inc.-MacBookPro11,1.bin.zst"},
		{Name: "brcm/brcmfmac*-sdio.*.bin"},
		{Name: "nope.bin"},
	})

	// No /lib/firmware at all (containers): everything is missing, no error.
	fw, op := emptySource(t).FindFirmware("m", []string{"a.bin"}, "r")
	assertEqual(t, "empty root", fw, []Firmware{{Name: "a.bin"}})
	if op.Err != nil {
		t.Errorf("err = %v", op.Err)
	}
}

func TestFirmwareMentioned(t *testing.T) {
	// The first line is crafted in firmware_class's format
	// (drivers/base/firmware_loader); the second is real, from a driver that
	// reports the failure itself (Ubuntu 26.04, kernel 7.0.0-48).
	lines := []LogLine{
		{Msg: "amdgpu 0000:c2:00.0: Direct firmware load for amdgpu/cyan_skillfish_gpu_info.bin failed with error -2"},
		{Msg: "xhci-pci-renesas 0000:06:00.0: failed to load firmware renesas_usb_fw.mem, fallback to ROM"},
	}
	got := FirmwareMentioned([]string{"amdgpu/navi12_gpu_info.bin", "renesas_usb_fw.mem", "amdgpu/cyan_skillfish_gpu_info.bin"}, lines)
	assertEqual(t, "mentioned", got, []string{"renesas_usb_fw.mem", "amdgpu/cyan_skillfish_gpu_info.bin"})
	assertEqual(t, "no lines", FirmwareMentioned([]string{"a.bin"}, nil), []string(nil))
}
