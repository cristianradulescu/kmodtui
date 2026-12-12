# Test fixtures

`root/` is a miniature filesystem root used through `kmod.Source{Root: ...}`.
`modinfo/` holds `modinfo <name>` output keyed by module name.

Captured verbatim (then trimmed) from Ubuntu 26.04.1, kernel
`7.0.0-38-generic`, on an AMD laptop:

- `root/proc/modules`: real lines for the modules the fixture devices use.
- `root/proc/mounts`: real lines (root, /boot, EFI, a FUSE and a snap mount).
- `root/etc/modprobe.d/{blacklist,iwlwifi,alsa-base}.conf`,
  `root/usr/lib/modprobe.d/{aliases,fbdev-blacklist,systemd}.conf`,
  `root/etc/modules`, `root/etc/modules-load.d/cups-filters.conf` (and
  `modules.conf -> ../modules`), `root/usr/lib/modules-load.d/*.conf`: real
  files, trimmed.
- `root/sys/...`: real attribute files; symlinks keep their original
  relative targets (they dangle here; the code only reads the link name).
- `root/lib/modules/7.0.0-38-generic/modules.{dep,alias,builtin}`: real
  lines, filtered to the fixture modules.
- `root/usr/share/misc/{pci,usb}.ids`: real entries for the fixture devices
  (some devices are intentionally absent, as they are upstream).
- `modinfo/*.txt`: real output; long `alias:`/`firmware:` lists cut short.
- `root/lib/firmware`: empty placeholders named after real files, for the
  `firmware:` lines of `modinfo/{amdgpu,mt7925e}.txt` that exist on the
  machine (`amdgpu/cyan_skillfish_gpu_info.bin` does not). Only the names
  matter.
- Serio devices (`root/sys/bus/serio`, `root/sys/module/psmouse`, the
  `psmouse` line of `root/proc/modules`, and the `psmouse`, `serio_raw`,
  `atkbd`, `i8042`, `libps2` and `serio` lines of `modules.*`): captured
  later, on kernel `7.0.0-48-generic`, and added to the `7.0.0-38-generic`
  files. `serio1` is a Synaptics touchpad, `serio6` the TrackPoint behind
  its pass-through port, `serio0` the keyboard.

- `root/var/lib/kmodtui-fixture/fwupdmgr-get-devices.json`: `fwupdmgr
  get-devices --json` (fwupd 2.1.6) from the kernel `7.0.0-48-generic`
  machine, trimmed to five devices; `Serial` fields removed, and the System
  Firmware release list cut to two. It stands in for fwupdmgr, which cannot
  describe a fixture root.

Crafted to cover cases this machine does not have:

- `vboxdrv`, `vboxnetflt`, `vboxnetadp` (out-of-tree, unsigned, taint `OE`),
  and `root/proc/sys/kernel/tainted` = 12288 (O + E) to match.
- `0000:c3:00.1` (NPU) has its `driver` link removed, so it is an unbound
  device whose module (`amdxdna`) is found through `modules.alias`.
- `root/etc/*/kmodtui.conf` (kmodtui-managed boot config).
- The last two entries of the fwupd file match fixture devices: "WD PC
  SN7100S" (the NVMe at `0000:bf:00.0`, with a newer release flagged
  `is-upgrade`) and "Integrated Camera" `174F:1826` (not updatable).
- `root/etc/modprobe.d/fbdev-blacklist.conf`: same name as the packaged file
  in `/usr/lib`, so it must hide it.
- `root/lib/modprobe.d/aliases.conf`: same name as `/usr/lib`'s, so it must
  be ignored (merged /usr: `/lib` is `/usr/lib`).
- `root/etc/modprobe.d/bluetooth-local.conf`: a softdep (Ubuntu ships none).
- `root/etc/modprobe.d/README`: not a `.conf` file, so it must be ignored.
