package audiobox

import (
	"fmt"
	"net"
	"slices"
	"strconv"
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
	if name := shareName(); name != "" {
		return fmt.Sprintf("http://%s:%d", name, port)
	}
	return ""
}

// shareName is this machine's NAME.local, or "" when it cannot be read.
func shareName() string {
	for _, n := range machineHostNames() {
		if strings.HasSuffix(n, ".local") {
			return n
		}
	}
	return ""
}

/** ShareLinks are a shared server's addresses. A name is "" when the
 * machine's name cannot be read.
 *
 * Fields:
 *   HTTPSName (string) — HTTPS by machine name, the one to give out
 *   HTTPS     (string) — HTTPS by IP address
 *   HTTPName  (string) — plain HTTP by machine name
 *   HTTP      (string) — plain HTTP by IP address
 *
 * Example:
 *   l := audiobox.NewShareLinks("192.168.1.5", 8010, 8443)
 *   fmt.Println(l.HTTPSAddresses()[0]) // "https://harvey.local:8443"
 */
type ShareLinks struct {
	HTTPSName string
	HTTPS     string
	HTTPName  string
	HTTP      string
}

/** NewShareLinks is the addresses of this machine shared at addr.
 *
 * Parameters:
 *   addr      (string) — this machine's address on the network
 *   port      (int)    — the HTTP port
 *   httpsPort (int)    — the HTTPS port
 *
 * Returns:
 *   ShareLinks — the addresses
 *
 * Example:
 *   l := audiobox.NewShareLinks("192.168.1.5", 8010, 8443)
 */
func NewShareLinks(addr string, port, httpsPort int) ShareLinks {
	return shareLinks(shareName(), addr, port, httpsPort)
}

func shareLinks(name, addr string, port, httpsPort int) ShareLinks {
	url := func(scheme, host string, port int) string {
		return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port))
	}
	l := ShareLinks{HTTPS: url("https", addr, httpsPort), HTTP: url("http", addr, port)}
	if name != "" {
		l.HTTPSName = url("https", name, httpsPort)
		l.HTTPName = url("http", name, port)
	}
	return l
}

/** HTTPSAddresses lists the HTTPS addresses in the order they are shown:
 * by name, then by IP address.
 *
 * Returns:
 *   []string — the addresses there are
 *
 * Example:
 *   for _, a := range l.HTTPSAddresses() { fmt.Println(a) }
 */
func (l ShareLinks) HTTPSAddresses() []string { return nonEmpty(l.HTTPSName, l.HTTPS) }

/** HTTPAddresses lists the plain HTTP addresses: by IP address, then by name.
 *
 * Returns:
 *   []string — the addresses there are
 *
 * Example:
 *   for _, a := range l.HTTPAddresses() { fmt.Println(a) }
 */
func (l ShareLinks) HTTPAddresses() []string { return nonEmpty(l.HTTP, l.HTTPName) }

func nonEmpty(s ...string) []string {
	return slices.DeleteFunc(s, func(a string) bool { return a == "" })
}
