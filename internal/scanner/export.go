package scanner

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// WriteCSV scrive una riga per porta (o una riga per host senza porte).
func WriteCSV(w io.Writer, hosts []Host) error {
	cw := csv.NewWriter(w)
	// Le colonne nuove (nome dato dall'utente, modello) sono in fondo, per
	// non spostare quelle che altri programmi leggono già.
	_ = cw.Write([]string{"ip", "hostname", "mac", "vendor", "porta", "protocollo", "servizio", "versione", "nome", "modello"})
	for _, h := range hosts {
		base := []string{h.IP, h.Hostname, h.MAC, h.Vendor}
		tail := []string{h.Alias, h.Model}
		if len(h.Ports) == 0 {
			_ = cw.Write(append(append(base, "", "", "", ""), tail...))
			continue
		}
		for _, p := range h.Ports {
			row := append(append([]string(nil), base...), strconv.Itoa(p.Number), p.Proto, p.Service, p.Version)
			_ = cw.Write(append(row, tail...))
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteText scrive un report leggibile in testo semplice.
func WriteText(w io.Writer, hosts []Host) error {
	sep := strings.Repeat("=", 70)
	var b strings.Builder
	for _, h := range hosts {
		fmt.Fprintln(&b, sep)
		fmt.Fprintf(&b, "IP:        %s\n", h.IP)
		if h.Alias != "" {
			b.WriteString(trf("Nome:      %s\n", h.Alias))
		}
		b.WriteString(trf("Nome host: %s\n", cmp.Or(h.Hostname, tr("(sconosciuto)"))))
		if h.MAC != "" {
			fmt.Fprintf(&b, "MAC:       %s  %s\n", h.MAC, h.Vendor)
		}
		if h.Model != "" {
			b.WriteString(trf("Modello:   %s\n", h.Model))
		}
		switch {
		case h.Err != nil:
			b.WriteString(trf("Errore scansione: %v\n", h.Err))
		case len(h.Ports) == 0:
			b.WriteString(tr("Nessuna porta aperta rilevata (tra quelle scansionate)") + "\n")
		default:
			b.WriteString(tr("Porte aperte / servizi:") + "\n")
			fmt.Fprintf(&b, "  %-12s%-18s%s\n", tr("PORTA"), tr("SERVIZIO"), tr("VERSIONE"))
			for _, p := range h.Ports {
				fmt.Fprintf(&b, "  %-12s%-18s%s\n", fmt.Sprintf("%d/%s", p.Number, p.Proto), p.Service, p.Version)
			}
		}
	}
	fmt.Fprintln(&b, sep)
	b.WriteString(trf("Totale dispositivi: %d\n", len(hosts)))
	_, err := io.WriteString(w, b.String())
	return err
}
