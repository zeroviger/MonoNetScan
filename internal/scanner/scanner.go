// Package scanner esegue la scoperta dei dispositivi in rete locale e la
// scansione di porte e servizi appoggiandosi a nmap.
package scanner

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Port descrive una porta aperta e il servizio rilevato.
type Port struct {
	Number  int
	Proto   string
	Service string
	Version string
}

// Host descrive un dispositivo trovato in rete.
type Host struct {
	IP       string
	Hostname string
	MAC      string
	Vendor   string
	Ports    []Port
	Scanned  bool  // true quando la scansione porte è terminata
	Err      error // eventuale errore della scansione porte

	Model    string // produttore e modello dichiarati via UPnP
	UPnPType string // tipo UPnP breve ("MediaRenderer"…), se annunciato
	Alias    string // nome dato dall'utente; lo imposta l'interfaccia
}

// Options controlla il comportamento della scansione.
type Options struct {
	Subnet         string // es. 192.168.1.0/24
	TopPorts       int    // numero di porte più comuni (ignorato se AllPorts)
	AllPorts       bool   // scansiona tutte le 65535 porte
	ServiceVersion bool   // rilevamento versione servizi (-sV)
	Parallel       int    // host scansionati in parallelo
}

// Callbacks riceve gli eventi di avanzamento. Vengono invocati da goroutine
// diverse da quella chiamante: chi li usa deve sincronizzarsi (es. glib.IdleAdd).
type Callbacks struct {
	OnDiscovered func(hosts []Host)
	OnHost       func(index int, host Host)
}

// NmapAvailable indica se nmap è presente nel PATH.
func NmapAvailable() bool {
	_, err := exec.LookPath("nmap")
	return err == nil
}

// IsRoot indica se il processo ha privilegi di root: nmap scopre allora gli
// host con ARP, che trova anche quelli che non rispondono al ping. MAC e
// produttore ci sono comunque (FillMACs).
func IsRoot() bool { return os.Geteuid() == 0 }

// DetectSubnet restituisce la subnet IPv4 dell'interfaccia con la rotta di default.
func DetectSubnet() (subnet, iface string, err error) {
	iface, err = defaultInterface()
	if err != nil {
		return "", "", err
	}
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return "", iface, err
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return "", iface, err
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.To4() == nil {
			continue
		}
		pfx, err := netip.ParsePrefix(ipn.String())
		if err != nil {
			continue
		}
		return pfx.Masked().String(), iface, nil
	}
	return "", iface, fmt.Errorf(tr("nessun indirizzo IPv4 su %s"), iface)
}

// defaultInterface legge /proc/net/route per trovare l'interfaccia di default.
func defaultInterface() (string, error) {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // intestazione
	best, bestMetric := "", -1
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) < 8 || fl[1] != "00000000" || fl[7] != "00000000" {
			continue
		}
		m, _ := strconv.Atoi(fl[6])
		if bestMetric < 0 || m < bestMetric {
			best, bestMetric = fl[0], m
		}
	}
	if best == "" {
		return "", errors.New(tr("rotta di default non trovata"))
	}
	return best, nil
}

// Run esegue scoperta + scansione porte. Ritorna gli host finali.
func Run(ctx context.Context, opts Options, cb Callbacks) ([]Host, error) {
	if !NmapAvailable() {
		return nil, errors.New(trf("nmap non installato: %s", InstallHint("nmap")))
	}
	if opts.Parallel <= 0 {
		opts.Parallel = 8
	}
	if opts.TopPorts <= 0 {
		opts.TopPorts = 100
	}

	hosts, err := Discover(ctx, opts.Subnet)
	if err != nil {
		return nil, err
	}
	FillMACs(hosts)

	// La ricerca UPnP dura qualche secondo: va in parallelo alla scansione
	// delle porte, e ogni host la aspetta solo alla fine della propria.
	ips := make([]string, len(hosts))
	for i, h := range hosts {
		ips[i] = h.IP
	}
	upnpDone := make(chan map[string]UPnPInfo, 1)
	go func() { upnpDone <- DiscoverUPnP(ctx, ips) }()
	upnp := sync.OnceValue(func() map[string]UPnPInfo { return <-upnpDone })
	if cb.OnDiscovered != nil {
		cb.OnDiscovered(append([]Host(nil), hosts...))
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, opts.Parallel)
	for i := range hosts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()

			h := scanHost(ctx, hosts[i], opts, upnp)
			if ctx.Err() != nil {
				return
			}
			hosts[i] = h
			if cb.OnHost != nil {
				cb.OnHost(i, h)
			}
		}(i)
	}
	wg.Wait()
	return hosts, ctx.Err()
}

// ScanHost analizza di nuovo un solo dispositivo: porte, nome, MAC e
// informazioni UPnP. Il nome dato dall'utente (Alias) resta.
func ScanHost(ctx context.Context, h Host, opts Options) Host {
	upnp := sync.OnceValue(func() map[string]UPnPInfo { return DiscoverUPnP(ctx, []string{h.IP}) })
	h.Hostname, h.Model, h.UPnPType = "", "", ""
	hs := []Host{h}
	FillMACs(hs)
	return scanHost(ctx, hs[0], opts, upnp)
}

// scanHost completa nome e informazioni UPnP di un host e ne scansiona le
// porte. upnp restituisce i risultati della ricerca UPnP, aspettandola se
// non è ancora finita.
func scanHost(ctx context.Context, h Host, opts Options, upnp func() map[string]UPnPInfo) Host {
	if h.Hostname == "" {
		h.Hostname = ResolveName(ctx, h.IP)
	}
	ports, err := ScanPorts(ctx, h.IP, opts)
	h.Ports, h.Err, h.Scanned = ports, err, true
	if info, ok := upnp()[h.IP]; ok {
		applyUPnP(&h, info)
	}
	return h
}

// applyUPnP aggiunge all'host ciò che il dispositivo dichiara via UPnP. Il
// nome UPnP ("Samsung TV soggiorno") vale solo se mancano gli altri.
func applyUPnP(h *Host, info UPnPInfo) {
	h.UPnPType = info.Type
	model := info.Model
	if info.Manufacturer != "" && !strings.HasPrefix(strings.ToLower(model), strings.ToLower(info.Manufacturer)) {
		model = strings.TrimSpace(info.Manufacturer + " " + model)
	}
	h.Model = model
	if h.Hostname == "" {
		h.Hostname = info.FriendlyName
	}
}

// Discover trova gli host attivi nella subnet (nmap -sn).
func Discover(ctx context.Context, subnet string) ([]Host, error) {
	if _, err := netip.ParsePrefix(subnet); err != nil {
		if _, err2 := netip.ParseAddr(subnet); err2 != nil {
			return nil, fmt.Errorf(tr("subnet non valida: %q"), subnet)
		}
	}
	out, err := runNmap(ctx, "-sn", subnet)
	if err != nil {
		return nil, err
	}
	hosts, err := ParseNmapXML(out)
	if err != nil {
		return nil, err
	}
	SortHosts(hosts)
	return hosts, nil
}

// ScanPorts scansiona le porte di un singolo host.
func ScanPorts(ctx context.Context, ip string, opts Options) ([]Port, error) {
	args := []string{"-Pn", "-T4", "--open"}
	if opts.AllPorts {
		args = append(args, "-p-")
	} else {
		args = append(args, "--top-ports", strconv.Itoa(opts.TopPorts))
	}
	if opts.ServiceVersion {
		args = append(args, "-sV", "--version-light")
	}
	args = append(args, ip)
	out, err := runNmap(ctx, args...)
	if err != nil {
		return nil, err
	}
	hosts, err := ParseNmapXML(out)
	if err != nil {
		return nil, err
	}
	for _, h := range hosts {
		if h.IP == ip {
			return h.Ports, nil
		}
	}
	return nil, nil
}

func runNmap(ctx context.Context, args ...string) ([]byte, error) {
	// --noninteractive: nmap non legge i tasti dal terminale (vedi command).
	args = append([]string{"-oX", "-", "--noninteractive"}, args...)
	cmd := command(ctx, "nmap", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("nmap: %s", msg)
	}
	return out, nil
}

// avahiResolve cerca avahi-resolve nel PATH una volta sola, invece che per
// ogni dispositivo; "" se non è installato.
var avahiResolve = sync.OnceValue(func() string {
	path, _ := exec.LookPath("avahi-resolve")
	return path
})

// ResolveName prova mDNS (avahi-resolve), il DNS inverso e infine NetBIOS.
func ResolveName(ctx context.Context, ip string) string {
	if path := avahiResolve(); path != "" {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		out, err := command(c, path, "-a", ip).Output()
		cancel()
		if err == nil {
			if f := strings.Fields(string(out)); len(f) >= 2 {
				return f[1]
			}
		}
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if names, err := net.DefaultResolver.LookupAddr(c, ip); err == nil && len(names) > 0 {
		return strings.TrimSuffix(names[0], ".")
	}
	return NetBIOSName(ctx, ip)
}

// SortHosts ordina per indirizzo IP.
func SortHosts(hosts []Host) {
	slices.SortFunc(hosts, func(a, b Host) int { return CompareIP(a.IP, b.IP) })
}

// CompareIP confronta due indirizzi come numeri (192.168.1.3 prima di
// 192.168.1.20); se uno non è un indirizzo valido, come testo.
func CompareIP(a, b string) int {
	ia, errA := netip.ParseAddr(a)
	ib, errB := netip.ParseAddr(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return ia.Compare(ib)
}

// --- Parsing dell'output XML di nmap ---

type xmlRun struct {
	Hosts []xmlHost `xml:"host"`
}

type xmlHost struct {
	Addresses []struct {
		Addr     string `xml:"addr,attr"`
		AddrType string `xml:"addrtype,attr"`
		Vendor   string `xml:"vendor,attr"`
	} `xml:"address"`
	Hostnames []struct {
		Name string `xml:"name,attr"`
	} `xml:"hostnames>hostname"`
	Ports []struct {
		Proto  string `xml:"protocol,attr"`
		PortID int    `xml:"portid,attr"`
		State  struct {
			State string `xml:"state,attr"`
		} `xml:"state"`
		Service struct {
			Name      string `xml:"name,attr"`
			Product   string `xml:"product,attr"`
			Version   string `xml:"version,attr"`
			ExtraInfo string `xml:"extrainfo,attr"`
		} `xml:"service"`
	} `xml:"ports>port"`
}

// ParseNmapXML converte l'output -oX di nmap in una lista di Host.
func ParseNmapXML(data []byte) ([]Host, error) {
	var run xmlRun
	if err := xml.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf(tr("output nmap non valido: %w"), err)
	}
	var hosts []Host
	for _, xh := range run.Hosts {
		var h Host
		for _, a := range xh.Addresses {
			switch a.AddrType {
			case "ipv4":
				h.IP = a.Addr
			case "mac":
				h.MAC, h.Vendor = a.Addr, a.Vendor
			}
		}
		if h.IP == "" {
			continue
		}
		if len(xh.Hostnames) > 0 {
			h.Hostname = xh.Hostnames[0].Name
		}
		for _, p := range xh.Ports {
			if p.State.State != "open" {
				continue
			}
			var ver []string
			for _, s := range []string{p.Service.Product, p.Service.Version, p.Service.ExtraInfo} {
				if s != "" {
					ver = append(ver, s)
				}
			}
			h.Ports = append(h.Ports, Port{
				Number:  p.PortID,
				Proto:   p.Proto,
				Service: p.Service.Name,
				Version: strings.Join(ver, " "),
			})
		}
		slices.SortFunc(h.Ports, func(a, b Port) int { return cmp.Compare(a.Number, b.Number) })
		hosts = append(hosts, h)
	}
	return hosts, nil
}
