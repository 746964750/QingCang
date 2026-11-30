package collector

import "testing"

const push2Fixture = `{"rc":0,"data":{"total":496,"diff":[
 {"f2":1965.14,"f3":13.19,"f12":"BK1295","f14":"其他数字媒体","f104":2,"f105":0,"f128":"凡拓数创","f136":9.99},
 {"f2":1718.95,"f3":9.56,"f12":"BK1395","f14":"机床工具","f104":20,"f105":1,"f128":"钶锐锶","f136":8.88}
]}}`

func TestParsePush2Sectors(t *testing.T) {
	items, total, err := ParsePush2Sectors([]byte(push2Fixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if total != 496 || len(items) != 2 {
		t.Fatalf("total=%d len=%d", total, len(items))
	}
	if items[0].Code != "BK1295" || items[0].Name != "其他数字媒体" || items[0].ChangePct != 13.19 {
		t.Fatalf("unexpected item: %+v", items[0])
	}
	if items[0].UpCount != 2 || items[0].Leader != "凡拓数创" || items[0].LeaderPct != 9.99 {
		t.Fatalf("unexpected leader: %+v", items[0])
	}
}

func TestParsePush2EmptyData(t *testing.T) {
	if _, _, err := ParsePush2Sectors([]byte(`{"rc":0,"data":null}`)); err == nil {
		t.Fatal("expected error for empty data")
	}
}
