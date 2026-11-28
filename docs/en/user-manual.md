# MonoNetScan — User manual

<!-- solo-md -->
MonoNetScan lists the devices connected to the local network: routers, computers, printers, TVs, NAS boxes,
phones. For each one it shows the IP address, name, MAC and network card vendor, open ports and running services.
It tells you who is on the network, helps you recognise an unknown device and shows which services it exposes.

The program uses `nmap` for scanning and needs no administrator privileges. Its look follows the active Omarchy
theme, light or dark, and the system language (English or Italian).

This manual describes version 1.1.0.

It is also available as a PDF: [`user-manual.pdf`](user-manual.pdf). The Italian original is
[`../it/manuale-utente.md`](../it/manuale-utente.md).

## Contents

1. [Installation](#installation)
2. [The window](#the-window)
3. [Scanning](#scanning)
4. [Devices](#devices)
5. [Finding a device](#finding-a-device)
6. [Scan history](#scan-history)
7. [Device actions](#device-actions)
8. [Exporting a report](#exporting-a-report)
9. [Look and language](#look-and-language)
10. [Shortcuts](#shortcuts)
11. [Common problems](#common-problems)
<!-- /solo-md -->

## Installation

You need Go 1.25 or later and a few system packages. From the project folder:

```bash
./compila.sh --dipendenze --installa   # packages, build, installation
```

`--dipendenze` installs nmap, GTK 4, gobject-introspection, avahi, pkg-config and gcc: it recognises the distribution and uses its package manager: `pacman` on Arch and Omarchy, `apt` on
Debian, Ubuntu and Mint, `dnf` on Fedora, `zypper` on openSUSE. The first build takes a few minutes; later ones a
few seconds.

After installation MonoNetScan appears in the application menu. `./compila.sh --disinstalla` removes it;
`./compila.sh --aiuto` lists the other options. Without installing
it, you can start it from the project folder with `./mononetscan`.

## The window

The window has four areas:

- **the top bar**, with the path (network, filter, selected device) and the buttons to search, start the scan,
  export the report, open the options and close;
- **the left panel**, with the filters and information about the network: interface, subnet, privileges;
- **the device list** in the middle;
- **the details** of the selected device on the right: addresses, type, model, open ports and actions.

At the bottom, the status bar recalls the shortcuts and says what is happening.

![The MonoNetScan main window after a scan](images/main.png "The window after a scan: the filters, the device list and the details of the selected device.")

## Scanning

> **Warning.** Only use MonoNetScan on networks you own or are authorised to analyse. Scanning the ports of other
> people's networks may be forbidden.

Press **Ctrl+R** or the ▷ button in the bar. The subnet is detected automatically from the network card with the
default route (for example `192.168.1.0/24`).

The scan has two phases. First MonoNetScan looks for the devices that are switched on: the list fills up in a few
seconds. Then it analyses the ports of each one, a few at a time: while a device is being analysed, a spinner
turns in place of its icon. The status bar shows the progress.

To stop it, press **Esc** or the button again, which turns into a red square during the scan.

If the window is not in front when the scan ends, a desktop notification appears; clicking it brings the window
back to the front.

### Scan options

The ⚙ button opens the options, in the middle of the window:

![The scan options window](images/options.png "The scan options.")

| Option | What it does |
|---|---|
| Subnet | The network to scan. Enter closes the window and starts the scan. |
| Top ports | How many ports to analyse, chosen among the most used (default 100). |
| Parallel hosts | How many devices to analyse at the same time (default 8). |
| All 65535 ports | Analyses every port. It is much slower. |
| Detect service versions | Asks each service for the name and version of its program. |

Esc or "Close" close the window; the options are kept until the program is closed.

### From the command line

```bash
mononetscan                       # opens the window
mononetscan --scan                # scans and prints the summary in the terminal
mononetscan --scan 10.0.0.0/24    # the same, for a specific subnet
mononetscan --scan --gui          # opens the window and starts the scan there
mononetscan --version             # prints the version
```

With `--scan` alone no window opens: at the end of the scan the terminal shows, in a box, one line per device
(address, name, vendor, open ports, a coloured "new" or "changed" mark), the total and the absent devices.
Redirected to a file it is a plain table, with no boxes or colours. It also works over SSH or in a script; Ctrl+C
stops it. The program has a single window: launching it again while it is open brings it to the front and, with
`--scan --gui`, starts the scan there.

## Devices

Each row of the list shows the IP address, the name and the number of open ports. The icon shows the estimated
type: router, printer, Windows PC, server or NAS, TV, camera, device with a web interface.

### Names

The name is looked up in this order:

1. **mDNS**, the `.local` names of Linux, Mac, printers and many home devices;
2. **reverse DNS**, the name the router gives the device;
3. **NetBIOS**, the name of Windows PCs and of NAS boxes with file shares;
4. **UPnP**, the name TVs, routers, printers and media players introduce themselves with (for example
   "Living room TV").

UPnP devices also declare vendor and model, which appear in the details. A device without a name is shown as
"(unknown)".

### MAC and vendor

MAC and vendor appear without `sudo`: MonoNetScan reads them from the system ARP table and from nmap's vendor list.
A "Local MAC (random or virtual)" does not tell the manufacturer: this is the case of phones with the private MAC
turned on and of virtual network cards.

Run as administrator, nmap also finds the devices that don't answer ping; for everything else it is not needed.

### Naming a device

The pencil button in the details opens this window:

![The window to name the device](images/name.png "The device name, tied to its MAC.")

The name stays tied to the MAC, so it still applies when the IP changes. It appears in the list, in the details, in
the search and in reports; the name found on the network stays under "Network name". To remove it, empty the field
and save. Names are stored in `~/.config/mononetscan/nomi.json`.

## Finding a device

**Filters.** The left panel, under "Filters", filters the list: all devices, those with open ports, those without,
those without a name, what's new and the absent ones (see the next chapter). Next to each filter is the number of
devices; the list title and the number beside it show the selected filter.

**Search.** Ctrl+F opens the search field above the list. It searches IP address, names, MAC, vendor, model, port
numbers, services and versions: for example `ssh`, `445` or `samsung`. Esc closes it.

**Sorting.** The menu next to the number of devices sorts the list by IP address, by name (those without a name at
the end) or by number of open ports (those with the most first).

## Scan history

MonoNetScan remembers completed scans, the last 50 per network, in `~/.local/share/mononetscan/scansioni/`, and
compares each one with the previous ones of the same network; stopped scans are not saved. The **"What's new"**
filter gathers new devices and those with changed ports; at the end of the scan the status bar sums them up.

**New.** A device never seen in the previous scans of that network has the "new" mark in the list and, in the
details, the note "New: never seen in previous scans of this network". On the first scan of a network there is
nothing to compare with: the status bar says "first scan of this network" and no device is marked.

**Changed ports.** If a device has ports opened or closed since the last scan in which it was present, it has the
"changed" mark in the list. In the details, recently opened ports have the "new" label and closed ones are listed
below the table. The comparison is only made between scans of the same ports (same number of top ports, or all):
otherwise a port that was not analysed would look closed.

**Absent.** Devices seen in previous scans but not in this one only appear with the "Absent" filter, dimmed, with
the date they were last seen. The actions that don't need them on the network remain: ping, Wake-on-LAN (to power
them on), name and copy of the address.

![The Absent filter](images/absent.png "An absent device: dimmed, with the date it was last seen.")

## Device actions

![The action buttons in the details](images/actions.png "The buttons in the details header.")

| Button | Action |
|---|---|
| Open in browser | Opens the device's web interface; only present if it has an open web port. |
| Circular arrows | Analyses just this device again, with the current options. |
| Pulse | Ping: replies and average time appear in the status bar. |
| Terminal | Opens an SSH session in a terminal; only present if port 22 is open. |
| Power | Sends the Wake-on-LAN signal, which powers on a prepared computer that is off; useful with absent devices. |
| Pencil | Names the device. |
| Copy | Copies the IP address. |

The buttons are in the details header and act on the selected device. Analysing a single device again is not
available while a full scan is running.

## Exporting a report

Ctrl+E (or the floppy disk button) saves the results. The chosen extension decides the format:

- **`.csv`**, one row per port, to open with a spreadsheet. The columns are `ip`, `hostname`, `mac`, `vendor`,
  `porta`, `protocollo`, `servizio`, `versione`, `nome`, `modello` (the same names in both languages);
- **`.txt`**, a readable report with one card per device and the total at the end.

The report describes the scan just made: absent devices are not included.

## Look and language

The colours follow the active Omarchy theme. When you change theme, the window updates by itself, without
restarting. With light themes, secondary text is darkened just enough to stay readable. The text size is the one
set in the Strata file manager, if present.

The language is the system one: Italian if the language is Italian, English otherwise. To try the other language:

```bash
LANGUAGE=it mononetscan
```

## Shortcuts

| Keys | Action |
|---|---|
| Ctrl+R | Starts or stops the scan |
| Esc | Stops the scan, closes the search |
| ↑ ↓ | Moves through the devices |
| Ctrl+F | Opens the search |
| Ctrl+E | Exports the report |
| Ctrl+B | Shows or hides the left panel |

## Common problems

**"nmap not installed".** The status bar gives the command to install it on your distribution, for example
`sudo pacman -S nmap`.

**Some devices are missing.** Some devices don't answer until they are used, others block ping. Repeat the scan
or, if needed, start the program as administrator: ARP discovery almost always finds them.

**No UPnP or NetBIOS name.** Not every device announces them, and UPnP is off on many routers. Omarchy's firewall
is not an obstacle: MonoNetScan sends the request directly to each device found.

**The second launch doesn't open a new window.** This is intended: the program has a single window, which comes
back to the front.

**Wake-on-LAN doesn't power on the computer.** The feature must be enabled in the BIOS and in the network card of
the computer to power on, which must be connected by cable to the same network.
