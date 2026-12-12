package reach

import (
	"net"
	"net/netip"
	"slices"

	"github.com/TimurTurdyev/tim/internal/netinfo"
)

// SystemWay: интерфейс, с адреса которого ушло соединение, и шлюз из таблицы маршрутов. Без соединения - только
// таблица.
func SystemWay(local, peer netip.Addr) Way {
	r := netinfo.RouteOf(peer.String())
	w := Way{Iface: r.Iface, Gateway: r.Gateway}
	if own := ifaceOf(local); own != "" && own != r.Iface {
		w = Way{Iface: own}
		if r.Iface != "" {
			w.Note = "Таблица маршрутов сейчас называет " + r.Iface + ", но соединение ушло с " + own
		}
	}
	w.Tunnel = netinfo.IsTunnelIface(w.Iface)
	return w
}

func ifaceOf(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	list, _ := net.Interfaces()
	for _, i := range list {
		addrs, _ := i.Addrs()
		if slices.ContainsFunc(addrs, func(x net.Addr) bool {
			p, err := netip.ParsePrefix(x.String())
			return err == nil && p.Addr().Unmap() == a.WithZone("")
		}) {
			return i.Name
		}
	}
	return ""
}

func addrOf(a net.Addr) netip.Addr {
	p, err := netip.ParseAddrPort(a.String())
	if err != nil {
		return netip.Addr{}
	}
	return p.Addr().Unmap()
}

func sorted(list []string) []string {
	slices.Sort(list)
	return list
}
