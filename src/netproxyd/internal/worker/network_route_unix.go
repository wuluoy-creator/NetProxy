//go:build linux || android

package worker

import (
	"context"
	"net"
	"net/netip"

	"github.com/mdlayher/netlink"
	"github.com/sagernet/netlink/nl"
	"golang.org/x/sys/unix"
)

type routeQuery struct {
	ctx  context.Context
	conn *netlink.Conn
}

func openRouteQuery(ctx context.Context) (routeQuery, func(), error) {
	if err := ctx.Err(); err != nil {
		return routeQuery{}, nil, err
	}
	conn, err := netlink.Dial(unix.NETLINK_ROUTE, nil)
	if err != nil {
		return routeQuery{}, nil, err
	}
	query, closeQuery := bindRouteQuery(ctx, conn)
	return query, closeQuery, nil
}

func bindRouteQuery(parent context.Context, conn *netlink.Conn) (routeQuery, func()) {
	ctx, cancel := context.WithTimeout(parent, networkCommandTimeout)
	// 内核可能不返回 dump 结束帧；关闭可轮询的 socket 会解除阻塞，不遗留查询。
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	return routeQuery{ctx: ctx, conn: conn}, func() {
		if stop() {
			_ = conn.Close()
		}
		cancel()
	}
}

func (q routeQuery) dump(kind, reply netlink.HeaderType, request []byte, headerSize int) ([]netlink.Message, error) {
	if err := q.ctx.Err(); err != nil {
		return nil, err
	}
	messages, err := q.conn.Execute(netlink.Message{Header: netlink.Header{Type: kind, Flags: netlink.Request | netlink.Dump}, Data: request})
	if ctxErr := q.ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, networkUnavailable("读取内核网络快照失败: %v", err)
	}
	for _, message := range messages {
		if message.Header.Type != reply || message.Header.Flags&netlink.DumpInterrupted != 0 || len(message.Data) < headerSize {
			return nil, networkUnavailable("内核网络快照不完整")
		}
	}
	return messages, nil
}

// NetworkInterface 保存仪表盘选择本机 IPv4 所需的接口快照。
type NetworkInterface struct {
	Name  string
	Flags net.Flags
	IPv4  []netip.Addr
}

type routeLink struct {
	NetworkInterface
	index uint32
	kind  string
}

func (q routeQuery) links() ([]routeLink, error) {
	request := nl.NewIfInfomsg(unix.AF_UNSPEC)
	messages, err := q.dump(unix.RTM_GETLINK, unix.RTM_NEWLINK, request.Serialize(), request.Len())
	if err != nil {
		return nil, err
	}
	links := make([]routeLink, 0, len(messages))
	for _, message := range messages {
		header := nl.DeserializeIfInfomsg(message.Data)
		attrs, err := netlink.NewAttributeDecoder(message.Data[header.Len():])
		if err != nil {
			return nil, err
		}
		link := routeLink{index: uint32(header.Index)}
		for attrs.Next() {
			switch attrs.Type() {
			case unix.IFLA_IFNAME:
				link.Name = attrs.String()
			case unix.IFLA_LINKINFO:
				attrs.Nested(func(info *netlink.AttributeDecoder) error {
					for info.Next() {
						if info.Type() == unix.IFLA_INFO_KIND {
							link.kind = info.String()
						}
					}
					return info.Err()
				})
			}
		}
		if err := attrs.Err(); err != nil {
			return nil, err
		}
		if link.Name == "" || link.index == 0 {
			continue
		}
		if header.Flags&unix.IFF_UP != 0 {
			link.Flags |= net.FlagUp
		}
		if header.Flags&unix.IFF_LOOPBACK != 0 {
			link.Flags |= net.FlagLoopback
		}
		if header.Flags&unix.IFF_POINTOPOINT != 0 {
			link.Flags |= net.FlagPointToPoint
		}
		links = append(links, link)
	}
	return links, nil
}

func (q routeQuery) ipv4Addresses() (map[uint32][]netip.Addr, error) {
	request := nl.NewIfAddrmsg(unix.AF_INET)
	messages, err := q.dump(unix.RTM_GETADDR, unix.RTM_NEWADDR, request.Serialize(), request.Len())
	if err != nil {
		return nil, err
	}
	addresses := make(map[uint32][]netip.Addr)
	for _, message := range messages {
		header := nl.DeserializeIfAddrmsg(message.Data)
		if header.Family != unix.AF_INET {
			continue
		}
		attrs, err := netlink.NewAttributeDecoder(message.Data[header.Len():])
		if err != nil {
			return nil, err
		}
		var local, address netip.Addr
		for attrs.Next() {
			switch attrs.Type() {
			case unix.IFA_LOCAL:
				local, _ = netip.AddrFromSlice(attrs.Bytes())
			case unix.IFA_ADDRESS:
				address, _ = netip.AddrFromSlice(attrs.Bytes())
			}
		}
		if err := attrs.Err(); err != nil {
			return nil, err
		}
		// 点对点接口的 IFA_ADDRESS 是对端地址，优先使用 IFA_LOCAL。
		if local.Is4() {
			address = local
		}
		if address.Is4() {
			addresses[header.Index] = append(addresses[header.Index], address)
		}
	}
	return addresses, nil
}

func (q routeQuery) activeInterface(links []routeLink) (string, error) {
	type rule struct {
		table    uint32
		priority int64
	}
	var rules []rule
	messages, err := q.dump(unix.RTM_GETRULE, unix.RTM_NEWRULE, make([]byte, unix.SizeofRtMsg), unix.SizeofRtMsg)
	if err != nil {
		return "", err
	}
	for _, message := range messages {
		attrs, err := netlink.NewAttributeDecoder(message.Data[unix.SizeofRtMsg:])
		if err != nil {
			return "", err
		}
		var table, mark, mask uint32
		priority := int64(-1)
		for attrs.Next() {
			switch attrs.Type() {
			case unix.FRA_TABLE:
				table = attrs.Uint32()
			case unix.FRA_FWMARK:
				mark = attrs.Uint32()
			case unix.FRA_FWMASK:
				mask = attrs.Uint32()
			case unix.FRA_PRIORITY:
				priority = int64(attrs.Uint32())
			}
		}
		if err := attrs.Err(); err != nil {
			return "", err
		}
		// Android 默认网络规则只查询未标记流量；不把普通 main 表或隧道选成出口。
		if mark == 0 && mask == 0xffff && table > 0 {
			rules = append(rules, rule{table, priority})
		}
	}
	if len(rules) == 0 {
		return "", networkUnavailable("默认路由表中没有可用网络接口")
	}
	interfaces := make(map[uint32]string, len(links))
	for _, link := range links {
		if link.Flags&net.FlagUp != 0 && link.Flags&net.FlagLoopback == 0 && link.kind != "tun" && link.kind != "tuntap" && link.kind != "wireguard" {
			interfaces[link.index] = link.Name
		}
	}
	type route struct {
		name   string
		metric uint32
	}
	routes := make(map[uint32]route, len(rules))
	messages, err = q.dump(unix.RTM_GETROUTE, unix.RTM_NEWROUTE, make([]byte, unix.SizeofRtMsg), unix.SizeofRtMsg)
	if err != nil {
		return "", err
	}
	for _, message := range messages {
		header := nl.DeserializeRtMsg(message.Data)
		if header.Dst_len != 0 || header.Flags&unix.RTM_F_CLONED != 0 {
			continue
		}
		attrs, err := netlink.NewAttributeDecoder(message.Data[header.Len():])
		if err != nil {
			return "", err
		}
		table := uint32(header.Table)
		var index, metric uint32
		for attrs.Next() {
			switch attrs.Type() {
			case unix.RTA_TABLE:
				table = attrs.Uint32()
			case unix.RTA_OIF:
				index = attrs.Uint32()
			case unix.RTA_PRIORITY:
				metric = attrs.Uint32()
			}
		}
		if err := attrs.Err(); err != nil {
			return "", err
		}
		if name := interfaces[index]; name != "" {
			if previous, ok := routes[table]; !ok || metric < previous.metric {
				routes[table] = route{name, metric}
			}
		}
	}
	var name string
	var priority int64
	for _, rule := range rules {
		if route, ok := routes[rule.table]; ok && (name == "" || rule.priority < priority) {
			name, priority = route.name, rule.priority
		}
	}
	if name == "" {
		return "", networkUnavailable("默认路由表中没有可用网络接口")
	}
	return name, q.ctx.Err()
}

func ReadNetworkState(ctx context.Context) (NetworkState, error) {
	return getNetworkStateWith(ctx, readWiFiNetwork, ReadActiveNetworkInterface)
}

// ReadActiveNetworkInterface 按系统路由策略选择实际默认出口。
func ReadActiveNetworkInterface(ctx context.Context) (string, error) {
	query, closeQuery, err := openRouteQuery(ctx)
	if err != nil {
		return "", err
	}
	defer closeQuery()
	links, err := query.links()
	var name string
	if err == nil {
		name, err = query.activeInterface(links)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", networkUnavailable("无法确定默认出口: %v", err)
	}
	return name, nil
}

// ReadDeviceNetwork 批量读取接口与 IPv4，出口查询失败时保留已读取的本机地址。
func ReadDeviceNetwork(ctx context.Context) (string, []NetworkInterface) {
	query, closeQuery, err := openRouteQuery(ctx)
	if err != nil {
		return "", nil
	}
	defer closeQuery()
	links, err := query.links()
	if err != nil {
		return "", nil
	}
	addresses, _ := query.ipv4Addresses()
	active, _ := query.activeInterface(links)
	if ctx.Err() != nil {
		return "", nil
	}
	interfaces := make([]NetworkInterface, 0, len(links))
	for _, link := range links {
		iface := link.NetworkInterface
		iface.IPv4 = addresses[link.index]
		interfaces = append(interfaces, iface)
	}
	return active, interfaces
}
