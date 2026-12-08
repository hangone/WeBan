package server

import (
	"net"
	"net/netip"
)

// 阻断下列私有、回环、链路本地、文档、基准测试及保留地址段，显式例外除外。
// IPv4-mapped IPv6按对应IPv4判断。100.64.0.0/10与组播地址不拦截。

var (
	v4Private = prefixes(
		"0.0.0.0/8",
		"10.0.0.0/8",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.0.0.170/31",
		"192.0.2.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"240.0.0.0/4",
		"255.255.255.255/32",
	)
	v4Except  = prefixes("192.0.0.9/32", "192.0.0.10/32")
	v6Private = prefixes(
		"::1/128",
		"::/128",
		"::ffff:0:0/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/23",
		"2001:db8::/32",
		"2002::/16",
		"3fff::/20",
		"fc00::/7",
		"fe80::/10",
	)
	v6Except = prefixes(
		"2001:1::1/128",
		"2001:1::2/128",
		"2001:3::/32",
		"2001:4:112::/48",
		"2001:20::/28",
		"2001:30::/28",
	)
	v6Reserved = prefixes(
		"::/8", "100::/8",
		"200::/7", "400::/6",
		"800::/5", "1000::/4",
		"4000::/3", "6000::/3",
		"8000::/3", "a000::/3",
		"c000::/3", "e000::/4",
		"f000::/5", "f800::/6",
		"fe00::/9",
	)
	v6LinkLocal = prefixes("fe80::/10")
)

func prefixes(items ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(items))
	for i, s := range items {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func contains(list []netip.Prefix, ip netip.Addr) bool {
	for _, p := range list {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func ipBlocked(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		addr, ok := netip.AddrFromSlice(v4)
		if !ok {
			return true
		}
		return contains(v4Private, addr) && !contains(v4Except, addr)
	}
	addr, ok := netip.AddrFromSlice(ip.To16())
	if !ok {
		return true
	}
	if addr.Is4In6() {
		return ipBlocked(addr.AsSlice())
	}
	priv := contains(v6Private, addr) && !contains(v6Except, addr)
	loop := addr == netip.MustParseAddr("::1")
	return priv || loop || contains(v6Reserved, addr) || contains(v6LinkLocal, addr)
}
