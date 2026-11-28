//go:build demo

/*
 * SPDX-License-Identifier: GPL-3.0-or-later
 * Copyright (C) 2026 Giuseppe Solla
 */

package ui

// Dati di esempio per le immagini del manuale: una rete inventata, così
// nelle immagini non finiscono indirizzi e MAC di una rete vera. Si compila
// solo con -tags demo; MONONETSCAN_DEMO_DIALOG=opzioni oppure nome apre
// anche la finestra corrispondente, MONONETSCAN_DEMO_FILTER=novita oppure
// assenti sceglie quel filtro. Lo storico è inventato anch'esso: la demo non
// legge né scrive le scansioni salvate.

import (
	"os"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"

	"mononetscan/internal/history"
	"mononetscan/internal/lang"
	"mononetscan/internal/scanner"
)

func init() {
	demoHook = func(w *Window) {
		w.SetSubnet("192.168.1.0/24")
		w.ifaceLabel.SetText("eth0")
		w.privLabel.SetText(tr("utente"))
		hosts := []scanner.Host{
			{IP: "192.168.1.1", Hostname: "router.lan", MAC: "A4:F3:3B:12:34:56", Vendor: "zte",
				Model: "ZTE H388X", UPnPType: "InternetGatewayDevice",
				Ports: []scanner.Port{port(53, "domain", "dnsmasq 2.89"), port(80, "http", "lighttpd"), port(443, "https", "lighttpd")}},
			{IP: "192.168.1.10", Hostname: "nas.lan", MAC: "00:11:32:AB:CD:EF", Vendor: "Synology Incorporated",
				Ports: []scanner.Port{
					port(22, "ssh", "OpenSSH 9.6 (protocol 2.0)"),
					port(139, "netbios-ssn", "Samba smbd 4"),
					port(445, "microsoft-ds", "Samba smbd 4"),
					port(5000, "http", "nginx"),
					port(5001, "ssl/http", "nginx"),
				}},
			{IP: "192.168.1.21", Hostname: demoText("UFFICIO-PC", "OFFICE-PC"), MAC: "18:60:24:11:22:33", Vendor: "Hewlett Packard",
				Ports: []scanner.Port{port(135, "msrpc", "Microsoft Windows RPC"), port(445, "microsoft-ds", ""), port(3389, "ms-wbt-server", "Microsoft Terminal Services")}},
			{IP: "192.168.1.30", Hostname: demoText("Stampante ufficio", "Office printer"), MAC: "3C:2A:F4:44:55:66", Vendor: "Brother Industries",
				Model: "Brother HL-L2350DW", UPnPType: "Printer",
				Ports: []scanner.Port{port(80, "http", "Debut embedded httpd 1.20"), port(631, "ipp", ""), port(9100, "jetdirect", "")}},
			{IP: "192.168.1.42", Hostname: demoText("TV soggiorno", "Living room TV"), MAC: "F4:7B:09:77:88:99", Vendor: "Samsung Electronics",
				Model: "Samsung Electronics UE55AU7172", UPnPType: "MediaRenderer",
				Ports: []scanner.Port{port(8001, "http", ""), port(9197, "upnp", "")}},
			{IP: "192.168.1.57", MAC: "DA:A1:19:5E:0B:42", Vendor: tr("MAC locale (casuale o virtuale)")},
		}
		for i := range hosts {
			hosts[i].Scanned = true
		}
		w.onDiscovered(hosts)
		for i, h := range hosts {
			w.onHost(i, h)
		}
		w.history = nil
		w.onFinished(nil)
		// Un nome dato dall'utente, senza scriverlo nel file dei nomi.
		w.hosts[1].Alias = demoText("NAS di casa", "Home NAS")

		// Storico inventato: la TV è nuova, il NAS ha aperto una porta e
		// chiuso un'altra, un portatile non c'è.
		w.marks[4].isNew = true
		w.marks[1].opened = []string{"5001/tcp"}
		w.marks[1].closed = []string{"8080/tcp"}
		for i := range w.rows {
			w.refreshRow(i)
		}
		w.addAbsentRows(history.Diff{Absent: []history.Absent{{
			Device: history.Device{IP: "192.168.1.64", MAC: "3C:22:FB:9A:10:7E", Vendor: "Apple",
				Hostname: demoText("portatile.lan", "laptop.lan"), Ports: []scanner.Port{port(22, "ssh", "OpenSSH 9.7")}},
			LastSeen: time.Date(2026, 11, 24, 21, 15, 0, 0, time.Local),
		}}})
		w.hostList.SelectRow(w.rows[1].row)
		w.setStatus(trf("Completata · %d dispositivi · %d porte aperte", len(hosts), w.totalPorts())+
			" · "+trf("nuovi: %d", 1)+" · "+trf("porte cambiate: %d", 1)+" · "+trf("assenti: %d", 1), false)

		switch os.Getenv("MONONETSCAN_DEMO_FILTER") {
		case "novita":
			w.filterList.SelectRow(w.filterList.RowAtIndex(4))
			w.hostList.SelectRow(w.rows[1].row)
		case "assenti":
			w.filterList.SelectRow(w.filterList.RowAtIndex(5))
			w.hostList.SelectRow(w.rows[len(w.rows)-1].row)
		}

		switch os.Getenv("MONONETSCAN_DEMO_DIALOG") {
		case "opzioni":
			glib.IdleAdd(w.showSettings)
		case "nome":
			glib.IdleAdd(func() { w.renameHost(hosts[1].IP) })
		}
	}
}

// demoText sceglie il nome di esempio nella lingua dell'interfaccia, così
// anche le immagini dei manuali inglesi hanno dati con nomi inglesi. Non
// passa da tr: sono dati, non scritte del programma.
func demoText(italian, english string) string {
	if lang.Italian() {
		return italian
	}
	return english
}

// port abbrevia una porta TCP aperta.
func port(n int, service, version string) scanner.Port {
	return scanner.Port{Number: n, Proto: "tcp", Service: service, Version: version}
}
