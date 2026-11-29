package resolve

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestLookupUsesNextServerWhenFirstIsSilent(t *testing.T) {
	old := queryTimeout
	queryTimeout = 200 * time.Millisecond
	t.Cleanup(func() { queryTimeout = old })

	dead, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dead.Close() })

	good, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { good.Close() })
	go answerA(good, net.IPv4(192, 0, 2, 10).To4())

	ips, err := Lookup(context.Background(), "home.example.com", []string{
		dead.LocalAddr().String(),
		good.LocalAddr().String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != "192.0.2.10" {
		t.Fatalf("ips = %v", ips)
	}
}

func answerA(conn net.PacketConn, ip net.IP) {
	buf := make([]byte, 1500)
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		end, qtype := question(buf[:n])
		if end < 0 {
			continue
		}
		resp := append([]byte(nil), buf[:end]...)
		binary.BigEndian.PutUint16(resp[2:], 0x8180)
		binary.BigEndian.PutUint16(resp[6:], 0)
		binary.BigEndian.PutUint16(resp[8:], 0)
		binary.BigEndian.PutUint16(resp[10:], 0)
		if qtype == 1 {
			binary.BigEndian.PutUint16(resp[6:], 1)
			resp = append(resp, 0xc0, 0x0c, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x01, 0x2c, 0x00, 0x04)
			resp = append(resp, ip...)
		}
		_, _ = conn.WriteTo(resp, addr)
	}
}

func question(pkt []byte) (end int, qtype uint16) {
	if len(pkt) < 12 {
		return -1, 0
	}
	i := 12
	qd := int(binary.BigEndian.Uint16(pkt[4:]))
	for n := 0; n < qd; n++ {
		for i < len(pkt) && pkt[i] != 0 {
			i += int(pkt[i]) + 1
		}
		i++
		if i+4 > len(pkt) {
			return -1, 0
		}
		qtype = binary.BigEndian.Uint16(pkt[i:])
		i += 4
	}
	return i, qtype
}
