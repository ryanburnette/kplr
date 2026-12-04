package basecampclient

import (
	"strings"
	"testing"
)

func TestBridgeURL(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, address := range []string{"http://192.168.5.2:1234", "http://192.168.65.1:1234"} {
		if _, err := bridgeURL(address, token); err != nil {
			t.Errorf("rejects runtime gateway %q: %v", address, err)
		}
	}
	for _, address := range []string{"http://example.com:1234", "http://8.8.8.8:1234", "http://192.168.65.1:1234/other"} {
		if _, err := bridgeURL(address, token); err == nil {
			t.Errorf("accepts invalid gateway %q", address)
		}
	}
}
