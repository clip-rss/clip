package runtime

import "testing"

func TestRequestGateRejectsStaleResults(t *testing.T) {
	var gate RequestGate
	first := gate.Next()
	second := gate.Next()
	if gate.Accept(first) {
		t.Fatal("stale request was accepted")
	}
	if !gate.Accept(second) {
		t.Fatal("current request was rejected")
	}
}
