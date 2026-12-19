// Package meter samples local Linux counters. It never reads packet payloads,
// installs forwarding rules or persists client IP addresses.
package meter

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"realmctl/internal/model"
)

func deviceData(raw []byte) (Bytes, bool) {
	var b Bytes
	ok := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		name, fields, found := strings.Cut(scanner.Text(), ":")
		if !found || strings.TrimSpace(name) == "lo" {
			continue
		}
		vals := strings.Fields(fields)
		if len(vals) < 16 {
			continue
		}
		rx, e1 := strconv.ParseUint(vals[0], 10, 64)
		tx, e2 := strconv.ParseUint(vals[8], 10, 64)
		if e1 == nil && e2 == nil {
			b.RX += rx
			b.TX += tx
			ok = true
		}
	}
	return b, ok && scanner.Err() == nil
}

type sockets struct {
	TCP, UDP    bool
	Established int
}

func socketData(raw []byte, owners map[string]bool, tcp bool, out map[int]sockets) {
	scan := bufio.NewScanner(bytes.NewReader(raw))
	for scan.Scan() {
		f := strings.Fields(scan.Text())
		if len(f) < 10 || !owners[f[9]] {
			continue
		}
		_, hex, ok := strings.Cut(f[1], ":")
		if !ok {
			continue
		}
		num, err := strconv.ParseUint(hex, 16, 16)
		if err != nil {
			continue
		}
		v := out[int(num)]
		switch {
		case tcp && f[3] == "0A":
			v.TCP = true
		case tcp && f[3] == "01":
			v.Established++
		case !tcp && f[3] == "07":
			v.UDP = true
		}
		out[int(num)] = v
	}
}

// Count only sockets owned by the actual realm process. A different daemon
// binding a failed rule's port must not turn the status green.
func processSockets(pid int) (map[int]sockets, bool) {
	out := map[int]sockets{}
	if pid <= 0 {
		return out, false
	}
	dir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, false
	}
	owners := map[string]bool{}
	for _, entry := range entries {
		name, err := os.Readlink(dir + "/" + entry.Name())
		if err == nil && strings.HasPrefix(name, "socket:[") {
			owners[strings.TrimSuffix(name[8:], "]")] = true
		}
	}
	ok := false
	for _, name := range []string{"tcp", "tcp6", "udp", "udp6"} {
		raw, err := os.ReadFile("/proc/net/" + name)
		if err != nil {
			continue
		}
		socketData(raw, owners, strings.HasPrefix(name, "tcp"), out)
		ok = true
	}
	return out, ok
}

// UDP has no established state. Show temporary tracked flows only on systems
// that expose conntrack, and keep this value separate from established TCP.
func udpCounts(rules []model.Rule) (map[int]int, bool) {
	file, err := os.Open("/proc/net/nf_conntrack")
	if err != nil {
		return nil, false
	}
	defer file.Close()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, false
	}
	local := map[string]bool{}
	for _, addr := range addrs {
		if ip, ok := addr.(*net.IPNet); ok {
			local[ip.IP.String()] = true
		}
	}
	ports := map[int]string{}
	for _, r := range rules {
		if r.Enabled && r.UDP {
			ports[r.ListenPort] = r.ListenAddr
		}
	}
	counts := map[int]int{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if !strings.Contains(scanner.Text(), "udp") {
			continue
		}
		dest := ""
		for _, field := range strings.Fields(scanner.Text()) {
			if strings.HasPrefix(field, "dst=") {
				dest = field[4:]
			}
			if strings.HasPrefix(field, "dport=") {
				port, _ := strconv.Atoi(field[6:])
				addr := ports[port]
				if local[dest] && (addr == dest || addr == "::" || addr == "0.0.0.0" && !strings.Contains(dest, ":")) {
					counts[port]++
				}
				break
			}
		}
	}
	return counts, scanner.Err() == nil
}
