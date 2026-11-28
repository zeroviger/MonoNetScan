# MonoNetScan

**English** · [Italiano](README.it.md)

Lists the devices on your local network with their **name, MAC and vendor, open ports and running services**.
A Go + GTK 4 app with the same look as MonoISO: colours from the **active Omarchy theme** (Tokyo Night if there is
none), Lucide icons and the text size of [Strata](https://github.com/lgse/strata). When you switch theme in
Omarchy, the window updates by itself, light themes included. The interface is in English or Italian, following the
system language.

![The MonoNetScan window](docs/en/images/main.png)

The [user manual](docs/en/user-manual.md) ([PDF](docs/en/user-manual.pdf)) explains everything in detail; the
[technical manual](docs/en/technical-manual.md) ([PDF](docs/en/technical-manual.pdf)) describes the code for whoever
changes it. The Italian originals are in [`docs/it/`](docs/it/).

## Requirements

- Go ≥ 1.25 (the version in `go.mod`)
- `nmap`, GTK 4.14 with development files, gobject-introspection (for gotk4), `pkg-config` and `gcc`;
  optionally avahi for `.local` names

```bash
./compila.sh --dipendenze   # system packages: Arch/Omarchy, Debian/Ubuntu/Mint, Fedora, openSUSE
./compila.sh                # builds; the first gotk4 build takes about 5 minutes
./compila.sh --installa     # binary, app launcher entry and icon in ~/.local (PREFISSO=... to change it)
./compila.sh --test         # go vet and tests, then builds
./compila.sh --manuali      # regenerates the PDF manuals
```

`./compila.sh --disinstalla` removes what `--installa` copied; options can be combined and `--aiuto` lists them.
If you prefer `make`, the `Makefile` does the same (`make`, `make install`, `make manuali`…).

## Usage

```bash
./mononetscan                      # opens the window (subnet detected automatically)
./mononetscan --scan               # scans and prints a compact summary in the terminal, no window
./mononetscan --scan 10.0.0.0/24   # same, for a specific subnet
./mononetscan --scan --gui         # opens the window and starts scanning there
./mononetscan --version            # prints the version
```

`--scan` alone needs no display, so it also works over SSH or in a script. On a terminal the summary is drawn in
boxes, with the "new" and "changed" marks in colour (no colours with `NO_COLOR`); redirected to a file or a pipe it is
a plain table. Progress goes to stderr, Ctrl+C stops the scan, and the history is updated as from the window.

There is a single window: launching the program again brings it to the front and, with `--scan --gui`, starts a scan
in it. When a scan ends while the window is not in front, a notification appears.

MAC and vendor show up without `sudo`: they come from the system ARP table, which host discovery fills in, and from
nmap's vendor list. MACs chosen by the system rather than the manufacturer (phones with a private MAC, virtual
interfaces) are shown as "Local MAC". Run as root, nmap discovers hosts with ARP and also finds those that don't
answer ping.

| Key      | Action                                 |
|----------|----------------------------------------|
| Ctrl+R   | Start / stop scanning                  |
| Esc      | Stop scanning, close the filter        |
| Ctrl+F   | Filter by IP, name, port, service      |
| Ctrl+E   | Export a report (`.csv` or `.txt`)     |
| Ctrl+B   | Show/hide the sidebar                  |

The menu above the list sorts it by IP, name or number of open ports. The options (subnet, number of ports, all
ports, service versions, parallel hosts) are behind the ⚙ icon.

### Device names

Each device's name is looked up, in this order, with mDNS (avahi, `.local` names), reverse DNS and NetBIOS (Windows
PCs and NAS boxes with Samba). UPnP devices (TVs, routers, printers, NAS, media players) also declare name, vendor
and model, which appear in the details and help tell their type. The UPnP search works even with Omarchy's firewall
(ufw) enabled, because the request is also sent to each device found.

### Scan history

Every completed scan is saved in `~/.local/share/mononetscan/scansioni/` (the last 50 per network) and compared with
the previous scans of the same network: devices never seen before are marked "new", those with ports opened or
closed "changed", and those seen before but not now appear under the "Absent" filter, with the date they were last
seen (and Wake-on-LAN to power them on). The "What's new" filter gathers new and changed devices.

### Device actions

The buttons in the details header:

| Icon        | Action                                                                                          |
|-------------|-------------------------------------------------------------------------------------------------|
| ⟳           | Rescan just this device, with the current options                                               |
| 〜          | Ping: replies and average time in the status bar                                                |
| terminal    | Opens `ssh` in a terminal (only if port 22 is open); uses `xdg-terminal-exec`, then `$TERMINAL` |
| power       | Wake-on-LAN (only if the MAC is known)                                                          |
| pencil      | Names the device, tied to its MAC: the name stays even if the IP changes                        |
| copy        | Copies the IP address                                                                           |

Device names are stored in `~/.config/mononetscan/nomi.json`; they appear in the list, in search and in exported
reports (`nome` and `modello` columns at the end of the CSV).

## Development

- `it.solla.mononetscan.svg` and `.desktop` — app icon (M and N, like MonoISO) and launcher entry; `main.go` embeds
  the icon, which takes the theme's accent colour in the title bar.
- `internal/lang` — language choice (`LANGUAGE`, `LC_ALL`, `LC_MESSAGES`, `LANG`) and English translations. Strings
  are written in Italian in the code and go through `tr`/`trf`; `TestTranslations` checks that every string has a
  translation with the same placeholders, and that no unused translation is left.
- `internal/scanner` — host discovery, port scanning (nmap `-oX`), names (mDNS, DNS, NetBIOS, UPnP), MACs from the
  ARP table, ping, Wake-on-LAN, CSV/text export. No GTK dependency; tested.
- `internal/cli` — terminal scan (`--scan`), no GTK.
- `internal/history` — saved scans and comparison (new, absent, ports opened or closed). No GTK dependency; tested.
- `internal/aliases` — user-given device names, by MAC.
- `internal/fileutil` — safe file writing (temporary file, then rename), used for cached icons, device names and
  exported reports.
- `internal/ui` — GTK 4 window; `theme.go` reads `~/.local/state/omarchy/current/theme/colors.toml` and reloads it
  on theme change, `style.css` uses only named colours, `icons.go` recolours the Lucide icons in `icons/` (ISC
  licence in `icons/LICENSE`). `demo.go`, built only with `-tags demo`, fills the window with a made-up network for
  the manuals' pictures (with `LANGUAGE=en`, English names).

Code comments are in Italian. The manuals are in Italian (the originals, in `docs/it/`) and English (`docs/en/`)
and are updated together. After changing the Markdown, rebuild the four PDFs with `./compila.sh --manuali`. The generator is
MonoISO's, in `docs/pdf` (a separate Go module using goldmark, not in git): it converts the Markdown, adds the cover,
the table of contents and captioned figures, and has Chromium print the PDF. The version on the cover comes from
`const version` in `main.go`, to update at every release together with `CHANGELOG.md`; `DATA_MANUALI=` changes the
date. `<!-- solo-md -->…<!-- /solo-md -->` blocks (the hand-written
index) stay in the Markdown only.

Only use it on networks you own or are authorised to analyse.

## License

Copyright (C) 2026 Giuseppe Solla.

Released under the **[GNU GPL v3](https://www.gnu.org/licenses/gpl-3.0.html)** or, at your option, any later
version (`GPL-3.0-or-later`). The full text is in the `LICENSE` file.
