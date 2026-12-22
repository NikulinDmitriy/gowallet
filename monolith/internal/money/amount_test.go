package money

import (
	"encoding/json"
	"testing"
)

func TestAmountJSON(t *testing.T) {
	for input, want := range map[string]Amount{
		"100": 10000, "100.0": 10000, "100.00": 10000, "0.01": 1,
		"0.29": 29, "9999999999999.99": MaxAmount,
	} {
		var got Amount
		if err := json.Unmarshal([]byte(input), &got); err != nil || got != want {
			t.Errorf("%s: got %d cents, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"-1", "1.001", "0.009", "1e2", "10000000000000", `"1.00"`, "null"} {
		var amount Amount
		if err := json.Unmarshal([]byte(input), &amount); err == nil {
			t.Errorf("accepted invalid amount %s", input)
		}
	}
}
