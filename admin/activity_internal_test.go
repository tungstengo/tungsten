package admin

import "testing"

func TestSameValueReadsJSON(t *testing.T) {
	seeded := `[{"name":"Downtown","city":"Berlin","sunday":true}]`
	panel := `[{"city": "Berlin", "name": "Downtown", "sunday": true}]`
	if !sameValue(seeded, panel) {
		t.Error("the same items in another key order counted as a change")
	}
	if sameValue(seeded, `[{"city":"Berlin","name":"Downtown","sunday":false}]`) {
		t.Error("a changed item counted as no change")
	}
	if sameValue("[draft]", "[final]") {
		t.Error("text that only looks like JSON counted as the same")
	}
	if !sameValue(int64(1250), "1250") || sameValue(nil, "") {
		t.Error("plain values compare as before")
	}
}
