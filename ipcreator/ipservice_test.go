package ipcreator_test

import (
	"github.com/coffeehc/commons/ipcreator"
	"net/netip"
	"testing"
)

func TestProvinceIP(t *testing.T) {
	if ip, err := netip.ParseAddr(ipcreator.GetProvinceRandomIp("上海")); err != nil || !ip.Is4() {
		t.Fatalf("无效地址 %v, %v", ip, err)
	}
}
