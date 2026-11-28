# MonoNetScan — Technical manual

<!-- solo-md -->
This manual describes how MonoNetScan is made inside: the code structure, scanning, device names, the interface,
the rules to follow when changing it. It is meant for whoever develops or checks the program; for using it see the
[user manual](user-manual.md).

It describes version 1.1.0: about 5,700 lines of Go, tests included, and 22 tests.

It is also available as a PDF: [`technical-manual.pdf`](technical-manual.pdf). The Italian original is
[`../it/manuale-tecnico.md`](../it/manuale-tecnico.md).

## Contents

1. [Principles](#principles)
2. [Code structure](#code-structure)
3. [Building and testing](#building-and-testing)
4. [Scanning](#scanning)
5. [Device names, MAC and type](#device-names-mac-and-type)
6. [Scan history](#scan-history)
7. [Device actions](#device-actions)
8. [Graphical interface](#graphical-interface)
9. [Startup, single instance and log](#startup-single-instance-and-log)
10. [Language and translations](#language-and-translations)
11. [Conventions](#conventions)
12. [Known limits](#known-limits)
<!-- /solo-md -->

## Principles

A few choices run through the whole code and explain many of its parts.

- **nmap does the scanning, the rest is Go.** Host discovery and port analysis use `nmap` with XML output
  (`-oX -`), which the program parses itself. NetBIOS names, UPnP search, ARP table, ping (through the `ping`
  command) and Wake-on-LAN are written in Go, with no external libraries.
- **No root.** Everything works as a normal user: MAC and vendor come from the system ARP table, NetBIOS and UPnP
  requests are ordinary UDP packets. With root only the way nmap discovers hosts changes.
- **The GTK thread never blocks.** Every scan, rescan and ping runs in a goroutine; results go back to the window
  with `glib.IdleAdd`, and a new scan discards those of the previous one.
- **Never a half-written file.** Cached icons, device names and exported reports are written to a temporary file,
  renamed only at the end (`fileutil.WriteAtomic`).
- **The look follows the desktop.** Colours from the active Omarchy theme, text size from Strata, recoloured Lucide
  icons: everything updates by itself when the user changes theme. The style is MonoISO's.

## Code structure

The program follows the layout the Go documentation recommends for a command with supporting packages: `main.go`
in the root and the packages in `internal/`, which no other module can import.

| Path | Contents |
| --- | --- |
| `main.go` | Command-line options, version (`const version`), single instance, embedded app icon |
| `internal/ui` | GTK 4 window: list, details, actions, dialogs, theme, icons, log |
| `internal/scanner` | nmap, names (mDNS, DNS, NetBIOS, UPnP), MAC and vendor, ping, Wake-on-LAN, export |
| `internal/cli` | Terminal scan (`--scan`): compact summary on stdout, progress on stderr |
| `internal/history` | Saved scans and comparison: new and absent devices, ports opened or closed |
| `internal/aliases` | Names given by the user to devices, by MAC |
| `internal/lang` | System language, English translations, decimal numbers |
| `internal/fileutil` | Safe file writing |
| `compila.sh`, `dipendenze.sh` | Build, tests, installation, manuals; system packages per distribution. The `Makefile` calls `compila.sh` |
| `docs/` | Manuals in Italian (`docs/it`) and English (`docs/en`) with their pictures; PDF generator (`docs/pdf`, a separate module, not in git) |

![Package layers](images/packages.svg "Dependencies go in one direction only: each package uses only those further down, and only ui uses GTK.")

## Building and testing

### Commands

```bash
./compila.sh                 # builds ./mononetscan
./compila.sh --dipendenze    # first installs the system packages
./compila.sh --test          # go vet (demo included) and go test, then builds
./compila.sh --installa      # program, .desktop and icon in ~/.local (PREFISSO=…)
./compila.sh --disinstalla
./compila.sh --manuali       # only the four PDF manuals
LANG=C LANGUAGE= go test ./...   # tests with the system in English
```

Options can be combined (`--dipendenze --test --installa`); the `Makefile` calls `compila.sh`.

`dipendenze.sh` recognises the distribution from `/etc/os-release` (`ID` and `ID_LIKE`) and installs nmap, GTK 4
with development files, gobject-introspection, avahi, pkg-config and gcc with `pacman`, `apt`, `dnf` or `zypper`.
Go 1.25 or later and GTK 4.10 or later (for `UriLauncher`) are needed.

The first build takes a few minutes because the GTK bindings (gotk4) are large. Only `ui` needs them: the other
packages build and test in a few seconds, even without GTK installed. The `conflicting types for built-in function
'free'` warnings come from gotk4 and are harmless.

### The tests

| Package | What they check |
| --- | --- |
| `scanner` | Parsing nmap's XML and sorting by IP; CSV and text export; ARP table; vendor from the MAC (9, 7 and 6 digit blocks, local MACs); install command per distribution; NetBIOS request and reply; SSDP reply and UPnP description; a fake UPnP device on `127.0.0.1` for the whole `DiscoverUPnP` path; `ping` summary; Wake-on-LAN packet and broadcast address |
| `ui` | Sorting the list by IP, name and ports; recolourable logo colour |
| `cli` | Summary table (names, ports, marks, total, absent); progress only on a terminal |
| `lang` | Every string has its English translation, no translation is unused; order of the language variables; decimal comma; date and time |
| `history` | Saving, reading back from the most recent, 50-scan limit, damaged files or files of another format skipped; comparison: new devices (also with a changed IP), absent ones with the date, ports opened and closed, no port comparison between different analyses, first scan |
| `aliases` | Saving and reading back names, removed name, damaged file |
| `fileutil` | Writing and overwriting, permissions, no temporary file left |

No test uses the real network; those of `scanner` set Italian in `TestMain`.

## Scanning

![Scan phases](images/scan.svg "The phases of scanner.Run. The UPnP search runs in parallel and each host waits for it only at the end of its own analysis.")

`scanner.Run` receives the options (`Options`: subnet, top ports or all, service versions, parallel hosts) and two
functions, `OnDiscovered` and `OnHost`, called from other goroutines: whoever receives them must go back to the GTK
thread with `glib.IdleAdd`.

1. **Discovery.** `Discover` runs `nmap -sn` on the subnet and sorts the hosts by IP (`CompareIP`, which compares
   addresses as numbers). The subnet is checked first: a valid prefix or address.
2. **MAC.** `FillMACs` reads `/proc/net/arp` and the MACs of the computer's own cards (which do not appear in its
   own ARP table) and derives the vendor. Then `OnDiscovered` shows the list.
3. **UPnP**, in parallel: `DiscoverUPnP` starts with the list of IPs found and lasts about 3 seconds.
4. **For each host**, at most `Parallel` at a time, `scanHost` looks up the name, runs
   `nmap -Pn -T4 --open --top-ports N` (or `-p-`, plus `-sV --version-light` if requested) and only at the end
   waits for the UPnP search (`sync.OnceValue`) and applies its results. `OnHost` updates the row.

Cancellation goes through the `context`: `exec.CommandContext` stops nmap, UDP waits are interrupted with
`context.AfterFunc`, and closing the window cancels everything. External programs start from `command`: a new
session with no terminal (`Setsid`) and `Pdeathsig`, which stops them if MonoNetScan ends in any way. With
`--noninteractive`, in addition, nmap does not open `/dev/tty`: before, when the program was launched from a
terminal, leftover nmap processes left it without echo. `ScanHost` does the same for a single device (the rescan
from the details) and keeps the name given by the user.

## Device names, MAC and type

### Names

`ResolveName` tries three sources in order, each with a time limit:

| Source | How | Time |
| --- | --- | --- |
| mDNS | `avahi-resolve -a`, looked up in the PATH only once | 3 s |
| Reverse DNS | `net.DefaultResolver.LookupAddr` | 2 s |
| NetBIOS | NBSTAT request on UDP 137 (`netbios.go`), first unique name with suffix 0x00 | 1.5 s |

UPnP comes after: the device's "friendly" name (for example "Living room TV") only counts if the other sources
found none. UPnP vendor and model end up in `Host.Model`, the type (`MediaRenderer`, `InternetGatewayDevice`…) in
`Host.UPnPType`.

### UPnP search

`ssdpLocations` sends `M-SEARCH` to the multicast address `239.255.255.250:1900` and also to each IP found. The
second sending is needed with a firewall such as ufw, active on Omarchy: the replies to a multicast request match
no outgoing connection and are dropped, while those to a request sent to that very device get through. Of each
reply `LOCATION` is kept, preferring the one of the root device (`upnp:rootdevice`).

The description is downloaded only if the address is on the same IP that replied (`sameHost`), without following
redirects, with a limit of 2 seconds and 256 KB: a device cannot make the program download pages from others.

### MAC and vendor

The vendor comes from `nmap-mac-prefixes` (in `/usr/share/nmap` or `/usr/local/share/nmap`), read only once. The
smallest blocks (9 and 7 digits) are tried first, then those of 6. A MAC with the "locally administered" bit, if
nmap doesn't know it, is shown as "Local MAC (random or virtual)": phones with a private MAC, Docker, bridges.

### Type

`deviceKind` (in `ui`) estimates the type: first the type declared via UPnP, then the open ports (53 with 80/443 is
a router, 631/9100 a printer, 3389/135 a Windows PC, 445 with 22 a NAS…). `kindLabel` and `deviceIcon` give its
name and icon.

## Scan history

At the end of a scan (only if completed) `recordScan` (`ui/history.go`) creates a `history.Snapshot`, reads the
previous ones of the same subnet, compares them with `history.Compare` and saves the new one. The comparison is
made before saving, so the current scan is not compared with itself.

- **Files.** One per scan, in `$XDG_DATA_HOME/mononetscan/scansioni/<subnet>/` (usually `~/.local/share/…`), with
  the UTC date in the name: alphabetical order is chronological order. `Save` writes with `fileutil.WriteAtomic`
  and keeps the last `MaxSnapshots` (50). The `formato` field makes it possible to change the structure in the
  future: `Load` skips unreadable files or files of an unknown format instead of failing.
- **Identity.** A device is recognised by its MAC, or by its IP if the MAC is missing (`history.Key`): a computer
  that changes IP stays the same.
- **New** devices are those never seen in any saved scan. If there are none (`Diff.First`), nothing is new.
- **Ports.** They are compared with the last scan that contained the device *and* analysed the same ports
  (`PortScope`: all, or the same number of top ports). The ports of a host whose analysis failed are not saved,
  so they don't appear closed.
- **Absent** devices are those seen before and not now, with the date of the last scan in which they were present.

In the window each host has a `mark` (new, absent, ports opened and closed), in `w.marks`, aligned with `w.hosts`.
Absent devices are added at the end of `w.hosts` by `addAbsentRows`; `presentHosts` returns the others, and it is
what export, total of ports and summary use. The `absent` field of `filter` makes absent devices appear only in
the "Absent" filter (`matches`). The demo (`-tags demo`) turns history off and makes one up, so as not to read or
write real scans.

## Device actions

The buttons in the details header are created by `appendHostActions` (`actions.go`).

| Action | How |
| --- | --- |
| Open in browser | `gtk.UriLauncher`, which goes through the desktop portal; the address comes from the first web port |
| Rescan | `scanner.ScanHost` in a goroutine, with a `context` cancelled if a full scan starts (`rescans`) |
| Ping | `ping -n -c 4 -i 0.3 -W 1` command with `LC_ALL=C`; `parsePing` reads the summary |
| SSH | `xdg-terminal-exec ssh IP`, then `$TERMINAL -e`, then the most common terminals; `cmd.Wait` in a goroutine avoids zombie processes |
| Wake-on-LAN | 6 bytes `0xFF` and the MAC 16 times, on UDP 9, to `255.255.255.255` and to the subnet broadcast |
| Name | dialog; `aliases.Store.Set` immediately saves `~/.config/mononetscan/nomi.json` |

## Graphical interface

### Structure

`ui.New` builds the window from `buildHeader`, `buildSidebar`, `buildHostColumn`, `buildPreview` and
`buildFooter`.

- **Filters.** They are a table (`newFilters`): icon, name, short name in the top path and condition. The panel,
  the counts, the list title and the path all read from it.
- **List.** A `GtkListBox` with a filter and sort function. Sorting moves the rows, so the position no longer
  matches the index in `w.hosts`: the index is written in the row's name and `rowHost` reads it. `row.Changed()`
  re-evaluates filter and order when a host changes.
- **Details.** `showHost` rebuilds the panel from scratch at every change.
- **Dialogs.** `newDialog` (`dialog.go`) creates a modal window without decorations, tied to the main one, which
  the compositor centres; Esc closes it. The scan options stay in memory and are only hidden, the name window is
  destroyed.

### Rules

- **Don't block the GTK thread.** Scans, rescans and ping run in goroutines; GTK is only touched inside
  `glib.IdleAdd`. `w.generation` grows at every scan and discards the results of old ones.
- **Icons.** Each Lucide icon is created with `addIcon` in one of three lists: `w.icons` for permanent ones,
  `w.rowIcons` for the rows and `w.previewIcons` for the details. The last two are emptied together with the rows
  and the panel; otherwise every update would pile them up. `themeChanged` redraws them all.

### Theme

Colours come from `~/.local/state/omarchy/current/theme/colors.toml` (Tokyo Night if missing), the text size from
`~/.config/strata/settings.toml`. `style.css` uses only named colours, defined by `cssWithTheme` with
`@define-color`; two `GFileMonitor`s reload it when theme or settings change.

For text, `muted`, `yellow`, `red` and the other theme colours, also meant for borders, are not used directly:
`addTextColors` derives `dim`, `text_warn`, `text_error` and the other `text_*` from them, moved towards black (or
white, on dark themes) until the contrast with the backgrounds reaches 4.5:1 (WCAG AA).

The icons are Lucide 1.35.0 SVGs, Strata's version, recoloured by replacing `currentColor` and kept in
`~/.cache/mononetscan/icons/` with a fingerprint of the drawing in the name; in memory `iconPaths` remembers the
file of each icon and colour. The logo is the app icon recoloured in the same way (`logoColor`, `TestLogoColor`);
it sits in the root next to the `.desktop`, so `main.go` embeds it and passes it to `ui.SetAppIcon`.

## Startup, single instance and log

`main.go` reads the options (`--scan`, `--gui`, subnet, `--version`) to show help, version and errors on the
terminal of whoever runs the command; `--version` prints the `version` constant and exits without starting GTK.

`--scan` without `--gui` doesn't start GTK: it calls `cli.Scan` (`internal/cli`), with a `context` cancelled by
Ctrl+C or SIGTERM. The scan is the same as in the window, with the default options; user-given names and history
(`history.Store.Record`, the same as the window's) apply here too. If stdout is a terminal, `WriteBoxed`
(`box.go`) draws the boxes with Unicode characters and ANSI colours (not with `NO_COLOR` or `TERM=dumb`),
computing widths on the text without colour codes; otherwise `WriteSummary` writes a plain table with
`text/tabwriter`. In both cases the total comes from `Diff.Summary`; progress goes to stderr only if it is a
terminal, rewritten on the same line. It exits with 0, 1 for an error or 130 if interrupted.

Otherwise `main.go` starts a `GtkApplication` `it.solla.mononetscan` with `HandlesCommandLine`. Launching the
program again passes the options to the window already open: the `command-line` handler reads them again, brings
the window to the front and possibly starts the scan (`--scan --gui`). `cl.Done()` must be called explicitly: in
Go the command-line object is freed by the garbage collector, who knows when, and without `Done` the second launch
would keep waiting.

At the end of a scan, if the window is not in front, `notify` sends a notification with the `app.show` action,
which brings it back to the front.

gotk4 sends GLib and GTK messages to `slog`, which by default also prints informational ones (dozens of lines from
the Vulkan loader at every start). `SetupLog` shows only warnings and errors and drops known harmless ones;
`G_MESSAGES_DEBUG` turns everything back on.

## Language and translations

Strings are in Italian in the code and go through `lang.Tr` and `lang.Trf`, which every package calls with two
local aliases, `tr` and `trf` (file `tr.go`). The `english` map in `internal/lang/english.go` contains the
translations.

`TestTranslations` finds with a regular expression all the `tr` and `trf` calls in `main.go` and in the packages
of `internal/`, and fails if a string has no translation, if the `%` placeholders don't match or if a translation
is no longer used. For this reason only string literals are passed to the two functions, and no example calls are
written in comments. The columns of the exported CSV are the same in both languages.

The language follows gettext's order: `LANGUAGE`, then `LC_ALL`, `LC_MESSAGES`, `LANG`. Only Italian and English:
other languages use English. `lang.Decimal` writes numbers with a decimal comma in Italian.

## Conventions

- **Code language.** Comments in Italian; type and function names in English, as in the rest of the Go ecosystem.
  Names in the code are quoted here as they are.
- **Licence.** GPL-3.0-or-later. Every new file starts with the short SPDX header. Lucide icons keep their ISC
  licence (`internal/ui/icons/LICENSE`).
- **Documentation.** Two READMEs to keep aligned, `README.md` (English) and `README.it.md` (Italian);
  `CHANGELOG.md` for visible changes, in Italian, in the Keep a Changelog format.

### How to make the most common changes

| What | How |
| --- | --- |
| A string | `tr("…")` or `trf("…", …)` with a literal, plus the translation in the `english` map |
| An icon | SVG from `lucide-static` 1.35.0 in `internal/ui/icons/`, created with `addIcon` in the right list |
| A filter | One row in `newFilters`: icon, name, name in the path, condition |
| A device type | A `kind` constant, a rule in `deviceKind`, name in `kindLabel`, icon in `deviceIcon` |
| A dialog | `newDialog`, then `appendDialogButtons` with `dialogButton` |
| A manual | Fix the Markdown in Italian and in English, then `./compila.sh --manuali` |

### The manuals

They are in Italian (the originals, in `docs/it/`) and in English (`docs/en/`), with the same chapters and figures,
and are updated together. In the English text the interface labels are those of the `english` map.

```bash
./compila.sh --manuali                              # the four PDFs
DATA_MANUALI="dicembre 2026" ./compila.sh --manuali # another date (VERSIONE= another version)
```

They are generated by `docs/pdf`, MonoISO's manual generator: a separate Go module, not in git, which adds cover,
contents and captions and has Chromium print the PDF; `-lingua en` translates the fixed labels. The parts between
`solo-md` and `/solo-md` stay in the Markdown only. A PDF whose text has not changed is restored from git: Chromium
changes its metadata anyway.

Screenshots are taken in `Xvfb` (`GDK_SCALE=2`, then halved) with the Catppuccin Latte theme and the made-up
network of `internal/ui/demo.go` (`-tags demo`; `MONONETSCAN_DEMO_DIALOG=opzioni|nome`,
`MONONETSCAN_DEMO_FILTER=novita|assenti`), which has English names with `LANGUAGE=en` (`demoText`).

## Known limits

- **IPv4 only.** Subnet, ARP table, NetBIOS and Wake-on-LAN are IPv4; devices reachable only over IPv6 don't
  appear.
- **TCP ports only.** UDP services (DNS, SNMP, mDNS…) are not analysed: nmap's UDP scan needs root and is very
  slow.
- **Silent devices.** As a normal user nmap discovers hosts with TCP requests; a device that ignores them all may
  be missing. As root discovery uses ARP and finds them almost always.
- **History is per subnet.** The same network scanned with two different subnets (for example `/24` and a single
  IP) has two separate histories. A rescan of a single device does not update the history.
- **The type is an estimate.** `deviceKind` deduces the type from ports and UPnP; a device with unusual ports may
  end up in "Other".
- The test screenshots don't cover clicks: the actions that open browser and terminal must be tried on the
  desktop.

---

MonoNetScan · Copyright © 2026 Giuseppe Solla (zeroviger) · free software released under the GNU GPL version 3 or
later.
