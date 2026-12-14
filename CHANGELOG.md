# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- The generic UI pieces (keymap, popup stack, prompts, filterable lists,
  text helpers) and the escaping of untrusted strings moved to the shared
  gocuikit library.
- Control characters in text from sysfs, modinfo, config files and command
  output show as visible escapes (`\x1b`) instead of `�`; Unicode format
  characters such as bidi overrides are escaped too.
- Columns and wrapped text are measured in terminal cells, so wide
  characters in device names no longer push columns out of line.
- When a refresh removes the selected item, the selection stays where it
  was instead of jumping to the top of the list.
- The keybindings popup is as wide as its content, so its last line is no
  longer cut.

### Fixed

- ↓/↑ in the filter prompt of the Boot config panel moved the Modules list
  instead of the list being filtered.

## [0.2.0] - 2026-12-12

### Added

- Device firmware from fwupd in device Details, when fwupd is installed:
  the firmware version and whether fwupd's local metadata has a newer
  release, with the `fwupdmgr update` command. Nothing is shown without
  fwupd.
- Firmware check in module Details: how many of the module's firmware files
  are missing from `/lib/firmware`, with the ones the kernel failed to load
  this boot (from the kernel log) in red.
- Serio devices on the Devices tab: the PS/2 keyboard, touchpad and
  TrackPoint of most laptops, with their driver, or `psmouse?` when nothing
  is bound. Unloading the module that drives one (such as `psmouse`) now
  warns that it drives an input device, and only `y` runs it.
- A filter that matches no loaded module, but some not-loaded or built-in
  ones, says how many and that `A` shows them, instead of "No modules match
  the filter".
- A warning at startup when kmodtui runs as root: it does not need to, and
  polkit then approves every change without asking for a password.

### Fixed

- The kernel log of a module also finds messages that spell its name with
  dashes (`xhci-pci-renesas` for `xhci_pci_renesas`).
- After unloading a module from the loaded-only list, the list switches to
  all modules and keeps the module selected, so it can be loaded again with
  `l` (it used to vanish and the selection jumped to the top).

## [0.1.0] - 2026-10-31

First release: a lazygit-style TUI for Linux kernel modules on Ubuntu LTS and
newer, shipped as a single static binary.

### Added

- Browsing of loaded and available modules, modinfo, parameter values, the
  depmod index (modules.dep, modules.builtin, modules.alias), PCI/USB devices
  with their drivers and modules, Secure Boot state and taint flags.
- Panels for Status, Modules/Devices (filter, all-modules toggle, jump from a
  device to its module), Boot config, Changes and Details, plus a command log,
  context-sensitive key hints and a keybindings popup (`?`).
- The equivalent CLI command for every read and action, shown in Details and
  in the command log.
- Write actions on the Modules tab: unload (`u`), load (`l`), blacklist on/off
  (`b`), load at boot on/off (`a`) and parameters (`p`: now via sysfs, at next
  load via an options line, or both). Boot config: remove an entry (`d`).
  Changes: fix an item with Enter ("initramfs update needed", a blacklisted
  module that is still loaded, a boot-load module that is not loaded).
- A confirmation dialog before every change with the exact pkexec command, the
  plain commands it amounts to and a modprobe dry run. Warnings for modules in
  use, driving storage/network/display/wireless/input devices (also through
  dependent modules) or providing a mounted filesystem; with warnings only `y`
  runs the change.
- `kmodtui-helper`, the only part that runs as root, started through `pkexec`
  with a polkit policy. It takes no flags, accepts a fixed set of subcommands
  (load, unload, set-param, blacklist, unblacklist, boot-load, boot-unload,
  update-initramfs), runs only `/usr/sbin/modprobe` and
  `/usr/sbin/update-initramfs`, and writes only `/etc/modprobe.d/kmodtui.conf`
  and `/etc/modules-load.d/kmodtui.conf`, atomically, keeping lines it does
  not own.
- "All files" tab in the Boot config panel: every modprobe.d and
  modules-load.d file, read with modprobe's override rules, including
  install, remove, softdep and alias lines. Read-only for files kmodtui does
  not manage; filterable with `/`.
- Module Details list every config entry about the module with file and line;
  blacklisting notes when another file already blacklists it.
- "Why loaded" in Details: the device a module drives, a load-at-boot entry, a
  softdep, a mounted filesystem, or the loaded modules that need it and what
  those are for.
- Kernel log in Details: the last 20 kernel messages of the current boot for
  the selected module or device (`journalctl -k --grep`).
- Makefile targets for static builds (`make build`), checks (`make check`)
  and installation (`make install`, which refuses a `bin/` built for another
  `PREFIX`).

### Security

- The polkit policy uses `auth_admin`: every change asks for a password, so an
  authorization cannot be reused for other helper subcommands.
- The helper validates module names (no leading `-`) and requires them in the
  running kernel's modules.dep; parameter names and values are validated too.
- Control characters and invalid UTF-8 in text from sysfs, modinfo, the depmod
  index, ID databases, config files and command output are replaced, so a
  device-supplied string cannot restyle the UI or split a list row.

[Unreleased]: https://github.com/cristianradulescu/kmodtui/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/cristianradulescu/kmodtui/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/cristianradulescu/kmodtui/releases/tag/v0.1.0
