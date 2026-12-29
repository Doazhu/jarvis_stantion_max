package main

import (
	"testing"
	"time"
)

const netHead = "Inter-|   Receive                                                |  Transmit\n face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n"

func netRow(name, rx, tx string) string {
	return name + ": " + rx + " 1 0 0 0 0 0 0 " + tx + " 1 0 0 0 0 0 0\n"
}
func TestProcCounters(t *testing.T) {
	all, idle, ok := parseStat("cpu 5011599 817573 9889486 699447176 97642 3676767 611954 0\ncpu0 1 1 1 1 1\n")
	expect(t, ok && idle == 699447176+97642 && all == 5011599+817573+9889486+699447176+97642+3676767+611954)
	for _, s := range []string{"", "cpu 1 2 3", "intr 1 2 3 4 5 6", "cpu a 1 1 1 1 1", "cpu 0 0 0 0 0 0"} {
		_, _, ok = parseStat(s)
		expect(t, !ok)
	}
	rows := netRow("rmnet_ipa0", "900", "800") + netRow("rmnet_data1", "100", "20") + netRow("  wlan0", "1000", "300") + netRow("lo", "7", "7") + netRow("dummy0", "5", "5")
	rx, tx, ok := parseTraffic(netHead + rows)
	expect(t, ok && rx == 1100 && tx == 320)
	rx, tx, ok = parseTraffic("wlan0:1000 1 0 0 0 0 0 0 300 1 0 0 0 0 0 0\n eth0: 1 1 0 0 0 0 0 0 2 1 0 0 0 0 0 0\n")
	expect(t, ok && rx == 1001 && tx == 302)
	for _, s := range []string{"", netHead, netHead + netRow("lo", "1", "1") + netRow("tun0", "1", "1") + netRow("rmnet_ipa0", "1", "1") + netRow("r_rmnet_data0", "1", "1"), "wlan0: 1 2\n", netRow("wlan0", "x", "1")} {
		_, _, ok = parseTraffic(s)
		expect(t, !ok)
	}
}
func TestMeterRates(t *testing.T) {
	var h hostMeter
	at := time.Unix(1700000000, 0)
	add := func(sec int, all, idle, rx uint64) {
		h.add(hostTick{at.Add(time.Duration(sec) * time.Second), all, idle, rx, rx / 2, true, true})
	}
	r := h.rates(meterStep)
	expect(t, r.cpu == nil && r.rx == nil && r.tx == nil)
	add(0, 1000, 900, 0)
	expect(t, h.rates(meterStep).cpu == nil)
	add(1, 1100, 975, 10240)
	for range 2 {
		r = h.rates(meterStep)
		expect(t, *r.cpu == 25 && *r.rx == 10 && *r.tx == 5)
	}
	for i := 1; i <= 6; i++ {
		add(1+5*i, 1100+uint64(500*i), 975+uint64(450*i), 10240)
	}
	expect(t, *h.rates(meterStep).cpu == 10 && *h.rates(meterStep).rx == 0)
	expect(t, *h.rates(30 * time.Second).cpu == 10.5)
	add(36, 100, 50, 5)
	r = h.rates(meterStep)
	expect(t, r.cpu == nil && r.rx == nil && len(h.ticks) == meterKeep)
	add(41, 100, 50, 5)
	r = h.rates(meterStep)
	expect(t, r.cpu == nil && *r.rx == 0)
	h.add(hostTick{at: at.Add(46 * time.Second)})
	r = h.rates(meterStep)
	expect(t, r.cpu == nil && r.rx == nil)
}
