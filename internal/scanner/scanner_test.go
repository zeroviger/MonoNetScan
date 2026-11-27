package scanner

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"mononetscan/internal/lang"
)

const sampleXML = `<?xml version="1.0"?>
<nmaprun>
<host><status state="up"/>
<address addr="192.168.1.10" addrtype="ipv4"/>
<address addr="AA:BB:CC:DD:EE:FF" addrtype="mac" vendor="Acme"/>
<hostnames><hostname name="nas.lan" type="PTR"/></hostnames>
<ports>
<port protocol="tcp" portid="443"><state state="open"/><service name="https" product="nginx" version="1.24"/></port>
<port protocol="tcp" portid="22"><state state="open"/><service name="ssh" product="OpenSSH" version="9.6" extrainfo="Ubuntu"/></port>
<port protocol="tcp" portid="23"><state state="closed"/><service name="telnet"/></port>
</ports>
</host>
<host><status state="up"/><address addr="192.168.1.2" addrtype="ipv4"/></host>
</nmaprun>`

func TestParseNmapXML(t *testing.T) {
	hosts, err := ParseNmapXML([]byte(sampleXML))
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 2 {
		t.Fatalf("attesi 2 host, trovati %d", len(hosts))
	}
	h := hosts[0]
	if h.IP != "192.168.1.10" || h.Hostname != "nas.lan" || h.MAC != "AA:BB:CC:DD:EE:FF" || h.Vendor != "Acme" {
		t.Errorf("host errato: %+v", h)
	}
	if len(h.Ports) != 2 || h.Ports[0].Number != 22 || h.Ports[1].Number != 443 {
		t.Fatalf("porte errate: %+v", h.Ports)
	}
	if h.Ports[0].Version != "OpenSSH 9.6 Ubuntu" {
		t.Errorf("versione errata: %q", h.Ports[0].Version)
	}

	SortHosts(hosts)
	if hosts[0].IP != "192.168.1.2" {
		t.Errorf("ordinamento per IP errato: %s", hosts[0].IP)
	}
}

func TestExport(t *testing.T) {
	hosts, _ := ParseNmapXML([]byte(sampleXML))
	var csvBuf, txtBuf bytes.Buffer
	if err := WriteCSV(&csvBuf, hosts); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(csvBuf.String(), "\n"); n != 4 { // header + 2 porte + 1 host senza porte
		t.Errorf("righe CSV attese 4, trovate %d:\n%s", n, csvBuf.String())
	}
	if err := WriteText(&txtBuf, hosts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txtBuf.String(), "22/tcp") || !strings.Contains(txtBuf.String(), "Totale dispositivi: 2") {
		t.Errorf("report testo inatteso:\n%s", txtBuf.String())
	}
}

func TestParseARP(t *testing.T) {
	arp := `IP address       HW type     Flags       HW address            Mask     Device
192.168.1.105    0x1         0x0         00:00:00:00:00:00     *        br0
192.168.1.5      0x1         0x2         e6:12:34:56:78:9a     *        br0
192.168.1.9      0x1         0x6         00:11:32:aa:bb:cc     *        br0
`
	m := parseARP(strings.NewReader(arp))
	if len(m) != 2 || m["192.168.1.5"] != "E6:12:34:56:78:9A" || m["192.168.1.9"] != "00:11:32:AA:BB:CC" {
		t.Errorf("tabella ARP letta male: %v", m)
	}
}

func TestVendor(t *testing.T) {
	prefixesOnce.Do(func() {}) // niente file di nmap: si usa la mappa di prova
	old := prefixes
	t.Cleanup(func() { prefixes = old })
	prefixes = parseMACPrefixes(strings.NewReader("# commento\n001132 Synology Incorporated\n0050C2 IEEE Registration Authority\n0050C2123 Piccolo Costruttore\n"))
	for mac, want := range map[string]string{
		"00:11:32:aa:bb:cc": "Synology Incorporated",
		"00:50:C2:12:34:56": "Piccolo Costruttore", // il blocco da 9 cifre vince su quello da 6
		"00:50:C2:99:34:56": "IEEE Registration Authority",
		"E6:12:34:56:78:9A": randomMACVendor(),
		"00:99:99:00:00:00": "",
		"non-un-mac":        "",
	} {
		if got := Vendor(mac); got != want {
			t.Errorf("Vendor(%s) = %q, atteso %q", mac, got, want)
		}
	}
}

func TestInstallHint(t *testing.T) {
	for osr, want := range map[string]string{
		"ID=omarchy\nID_LIKE=arch\n":                "sudo pacman -S nmap",
		"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n": "sudo apt install nmap",
		"ID=fedora\n": "sudo dnf install nmap",
		"ID=\"opensuse-tumbleweed\"\nID_LIKE=suse\n": "sudo zypper install nmap",
	} {
		if got := installHint(osr, []string{"nmap"}); got != want {
			t.Errorf("%q → %q, atteso %q", osr, got, want)
		}
	}
}

// I test controllano le scritte in italiano, qualunque sia la lingua del
// sistema che li esegue.
func TestMain(m *testing.M) {
	lang.SetItalian(true)
	os.Exit(m.Run())
}
