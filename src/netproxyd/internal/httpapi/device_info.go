package httpapi

import (
	"net"
	"net/netip"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/worker"
)

type lanIPv4 struct {
	address  string
	priority int
}

func (best *lanIPv4) consider(ip netip.Addr, active bool) {
	if !ip.Is4() {
		return
	}
	// 默认网络也可能分配非私网地址，其他网卡只回退到私网或链路本地地址。
	priority := 1
	if ip.IsPrivate() || (active && ip.IsGlobalUnicast()) {
		priority++
	} else if !ip.IsLinkLocalUnicast() {
		return
	}
	if active {
		priority += 2
	}
	if priority > best.priority {
		*best = lanIPv4{ip.String(), priority}
	}
}

func selectDeviceIPv4(interfaces []worker.NetworkInterface, active string) string {
	var best lanIPv4
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// 没有默认路由时也能显示本地网络地址，避免选中 TUN 一类点对点接口。
		if iface.Name != active && iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		for _, ip := range iface.IPv4 {
			best.consider(ip, iface.Name == active)
		}
	}
	return best.address
}
