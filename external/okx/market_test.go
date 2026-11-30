package okx

import (
	"encoding/json"
	"testing"
)

func TestCandleUnmarshalJSON_ArrayRow(t *testing.T) {
	const raw = `["1597026383085","3.721","3.743","3.677","3.708","8422410","22698348.04","12698348.04","1"]`
	var c Candle
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.Ts != "1597026383085" || c.O != "3.721" || c.C != "3.708" || c.Confirm != "1" {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestCandleUnmarshalJSON_Object(t *testing.T) {
	const raw = `{"ts":"1","o":"2","h":"3","l":"4","c":"5","vol":"6"}`
	var c Candle
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.Ts != "1" || c.C != "5" {
		t.Fatalf("unexpected: %+v", c)
	}
}
