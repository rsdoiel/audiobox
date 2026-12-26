package audiobox

import (
	"fmt"
	"net"
	"slices"
	"strings"
)

/** LocalIPv4Addresses returns the IPv4 addresses of this machine's network
 * interfaces that are up, loopback left out.
 *
 * Returns:
 *   []string — the addresses in interface order; empty when there are none
 *   error    — non-nil if the interfaces cannot be listed
 *
 * Example:
 *   addrs, err := audiobox.LocalIPv4Addresses() // ["192.168.1.5"]
 */
func LocalIPv4Addresses() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	addrs := []string{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		ifAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range ifAddrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				addrs = append(addrs, ip4.String())
			}
		}
	}
	return addrs, nil
}

/** ChooseShareAddress picks the address to share on when none was typed: the
 * saved one while this machine still holds it, else the address of the default
 * route, else the first private address, else the first of any. Self-assigned
 * (169.254) addresses are never chosen.
 *
 * Parameters:
 *   saved (string)   — the shareAddress in audio.yaml, or ""
 *   route (string)   — the address of the default route, or ""
 *   local ([]string) — the machine's addresses, as LocalIPv4Addresses gives them
 *
 * Returns:
 *   string — the address, or "" when there is none to share on
 *
 * Example:
 *   audiobox.ChooseShareAddress("", "192.168.1.5", []string{"192.168.1.5"}) // "192.168.1.5"
 */
func ChooseShareAddress(saved, route string, local []string) string {
	usable := slices.DeleteFunc(slices.Clone(local), func(a string) bool {
		ip := net.ParseIP(a)
		return ip == nil || ip.IsLinkLocalUnicast()
	})
	for _, a := range []string{saved, route} {
		if a != "" && slices.Contains(usable, a) {
			return a
		}
	}
	for _, a := range usable {
		if net.ParseIP(a).IsPrivate() {
			return a
		}
	}
	if len(usable) > 0 {
		return usable[0]
	}
	return ""
}

/** DefaultShareAddress is ChooseShareAddress applied to this machine.
 *
 * Parameters:
 *   saved (string) — the shareAddress in audio.yaml, or ""
 *
 * Returns:
 *   string — the address, or "" when the machine has no network
 *   error  — non-nil if the interfaces cannot be listed
 *
 * Example:
 *   addr, err := audiobox.DefaultShareAddress(cfg.ShareAddress)
 */
func DefaultShareAddress(saved string) (string, error) {
	local, err := LocalIPv4Addresses()
	if err != nil {
		return "", err
	}
	route := ""
	// Connecting a UDP socket sends nothing; it only asks the system which of
	// its addresses it would use to leave the local network.
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			route = a.IP.String()
		}
		conn.Close() //nolint:errcheck
	}
	return ChooseShareAddress(saved, route, local), nil
}

/** ShareNameURL is the address of the shared server by this machine's name
 * (NAME.local), or "" when the machine's name cannot be read. Whether another
 * device can resolve the name depends on the network.
 *
 * Parameters:
 *   port (int) — the port the server listens on
 *
 * Returns:
 *   string — for example "http://harvey.local:8010"
 *
 * Example:
 *   fmt.Println(audiobox.ShareNameURL(8010))
 */
func ShareNameURL(port int) string {
	for _, n := range machineHostNames() {
		if strings.HasSuffix(n, ".local") {
			return fmt.Sprintf("http://%s:%d", n, port)
		}
	}
	return ""
}
