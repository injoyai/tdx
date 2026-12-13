package spider

import (
	"os"
	"testing"
	"time"
)

func TestGetSinaFactor(t *testing.T) {
	if os.Getenv("TDX_SPIDER_LIVE") != "1" {
		t.Skip("set TDX_SPIDER_LIVE=1 to run live spider tests")
	}
	res, err := GetSinaFactor("sz.000001", SinaHFQ)
	if err != nil {
		t.Fatal(err)
		return
	}
	for _, v := range res {
		t.Log(v)
	}
}

func TestGetSinaFactorFull(t *testing.T) {
	if os.Getenv("TDX_SPIDER_LIVE") != "1" {
		t.Skip("set TDX_SPIDER_LIVE=1 to run live spider tests")
	}
	res, err := GetSinaFactorFull("sz.000001")
	if err != nil {
		t.Fatal(err)
		return
	}
	for _, v := range res {
		t.Log(v)
	}
	t.Log(res.Get(time.Now().Unix()))
	t.Log(res.Get(time.Now().AddDate(-1, 0, 0).Unix()))
	t.Log(res.Get(time.Now().AddDate(-1, -2, 0).Unix()))
}
