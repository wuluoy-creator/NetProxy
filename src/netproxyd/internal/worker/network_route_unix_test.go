//go:build linux || android

package worker

import (
	"context"
	"encoding/binary"
	"errors"
	"iter"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mdlayher/netlink"
	"github.com/mdlayher/netlink/nltest"
	"github.com/sagernet/netlink/nl"
	"golang.org/x/sys/unix"
)

func TestRouteQueryBatchPreservesPolicyAndLocalIPv4(t *testing.T) {
	message := func(kind netlink.HeaderType, header []byte, attrs []netlink.Attribute) netlink.Message {
		t.Helper()
		payload, err := netlink.MarshalAttributes(attrs)
		if err != nil {
			t.Fatal(err)
		}
		return netlink.Message{Header: netlink.Header{Type: kind}, Data: append(slices.Clone(header), payload...)}
	}
	attrs := func(values ...uint32) []netlink.Attribute {
		result := make([]netlink.Attribute, 0, len(values)/2)
		for i := 0; i < len(values); i += 2 {
			result = append(result, netlink.Attribute{Type: uint16(values[i]), Data: binary.NativeEndian.AppendUint32(nil, values[i+1])})
		}
		return result
	}
	link := func(index int32, flags uint32, name, kind string) netlink.Message {
		header := &nl.IfInfomsg{IfInfomsg: unix.IfInfomsg{Index: index, Flags: flags}}
		data := []netlink.Attribute{{Type: unix.IFLA_IFNAME, Data: []byte(name + "\x00")}}
		if kind != "" {
			info, err := netlink.MarshalAttributes([]netlink.Attribute{{Type: unix.IFLA_INFO_KIND, Data: []byte(kind + "\x00")}})
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, netlink.Attribute{Type: unix.IFLA_LINKINFO, Data: info})
		}
		return message(unix.RTM_NEWLINK, header.Serialize(), data)
	}
	rule := func(table, priority, mark, mask uint32) netlink.Message {
		return message(unix.RTM_NEWRULE, make([]byte, unix.SizeofRtMsg), attrs(unix.FRA_TABLE, table, unix.FRA_PRIORITY, priority, unix.FRA_FWMARK, mark, unix.FRA_FWMASK, mask))
	}
	route := func(table, index, metric uint32, prefix uint8) netlink.Message {
		header := &nl.RtMsg{RtMsg: unix.RtMsg{Family: unix.AF_INET, Dst_len: prefix}}
		return message(unix.RTM_NEWROUTE, header.Serialize(), attrs(unix.RTA_TABLE, table, unix.RTA_OIF, index, unix.RTA_PRIORITY, metric))
	}
	address := message(unix.RTM_NEWADDR, (&nl.IfAddrmsg{IfAddrmsg: unix.IfAddrmsg{Family: unix.AF_INET, Index: 3}}).Serialize(), []netlink.Attribute{
		{Type: unix.IFA_ADDRESS, Data: []byte{192, 0, 2, 1}}, {Type: unix.IFA_LOCAL, Data: []byte{192, 0, 2, 2}},
	})
	var requests []netlink.HeaderType
	conn := nltest.Dial(func(req []netlink.Message) ([]netlink.Message, error) {
		request := req[0]
		requests = append(requests, request.Header.Type)
		var response []netlink.Message
		switch request.Header.Type {
		case unix.RTM_GETLINK:
			response = []netlink.Message{link(1, unix.IFF_UP, "netproxy", "tun"), link(2, unix.IFF_UP, "rmnet0", ""), link(3, unix.IFF_UP, "wlan0", "")}
		case unix.RTM_GETADDR:
			if request.Data[0] != unix.AF_INET {
				t.Fatal("应在一次批量查询中只读取 IPv4")
			}
			response = []netlink.Message{address}
		case unix.RTM_GETRULE:
			response = []netlink.Message{rule(1001, 300, 0, 0xffff), rule(1001, 100, 42, 0xffff), rule(1002, 200, 0, 0xffff)}
		case unix.RTM_GETROUTE:
			response = []netlink.Message{route(1001, 2, 1, 0), route(1002, 1, 1, 0), route(1002, 2, 50, 0), route(1002, 2, 1, 24), route(1002, 3, 20, 0)}
		default:
			t.Fatalf("收到意外查询 %v", request.Header.Type)
		}
		response = append(response, netlink.Message{}) // 多段 dump 以独立的结束帧收尾。
		for i := range response {
			response[i].Header.Sequence = request.Header.Sequence
			response[i].Header.PID = request.Header.PID
		}
		return nltest.Multipart(response)
	})
	t.Cleanup(func() { _ = conn.Close() })
	query := routeQuery{ctx: t.Context(), conn: conn}
	links, err := query.links()
	if err != nil {
		t.Fatal(err)
	}
	addresses, err := query.ipv4Addresses()
	if err != nil || !slices.Equal(addresses[3], []netip.Addr{netip.MustParseAddr("192.0.2.2")}) {
		t.Fatalf("点对点地址使用了对端或关联错了接口: %v, %v", addresses, err)
	}
	active, err := query.activeInterface(links)
	if err != nil || active != "wlan0" {
		t.Fatalf("未按未标记规则与路由 metric 选择物理出口: %q, %v", active, err)
	}
	if want := []netlink.HeaderType{unix.RTM_GETLINK, unix.RTM_GETADDR, unix.RTM_GETRULE, unix.RTM_GETROUTE}; !slices.Equal(requests, want) {
		t.Fatalf("未批量读取网络快照: %v; 预期 %v", requests, want)
	}
}

type silentRouteSocket struct {
	netlink.Socket
	pending, closed chan struct{}
}

func (*silentRouteSocket) Send(netlink.Message) error { return nil }
func (s *silentRouteSocket) Close() error             { close(s.closed); return nil }
func (s *silentRouteSocket) ReceiveIter() iter.Seq2[netlink.Message, error] {
	return func(yield func(netlink.Message, error) bool) {
		close(s.pending)
		<-s.closed
		yield(netlink.Message{}, net.ErrClosed)
	}
}

func TestRouteQueryCancellationUnblocksReceive(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	socket := &silentRouteSocket{pending: make(chan struct{}), closed: make(chan struct{})}
	query, closeQuery := bindRouteQuery(ctx, netlink.NewConn(socket, nltest.PID))
	defer closeQuery()
	result := make(chan error, 1)
	go func() {
		_, err := query.links()
		result <- err
	}()
	select {
	case <-socket.pending:
	case <-time.After(time.Second):
		t.Fatal("查询未等待内核响应")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消未中断 socket 读取: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("请求取消后内核查询仍然阻塞")
	}
}
