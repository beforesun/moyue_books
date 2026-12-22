package config

import (
	"testing"
)

func setupCfg(port int, listen string) {
	Cfg = &Config{Server: ServerConfig{Port: port, Listen: listen}}
}

// 默认（auto）：网关模式关闭 TCP；非网关模式仅回环。
func TestTCPListenAddrAuto(t *testing.T) {
	setupCfg(18080, "")
	t.Run("gateway mode disables tcp", func(t *testing.T) {
		t.Setenv("MB_LISTEN", "")
		t.Setenv("FNNAS_GATEWAY_SOCKET", "/var/apps/moyue/target/moyue.sock")
		if got := TCPListenAddr(); got != "" {
			t.Fatalf("expected TCP disabled in gateway mode, got %q", got)
		}
		if DirectAccessEnabled() {
			t.Fatal("DirectAccessEnabled should be false in gateway mode")
		}
	})
	t.Run("standalone binds loopback only", func(t *testing.T) {
		t.Setenv("MB_LISTEN", "")
		t.Setenv("FNNAS_GATEWAY_SOCKET", "")
		if got := TCPListenAddr(); got != "127.0.0.1:18080" {
			t.Fatalf("expected loopback only, got %q", got)
		}
	})
}

func TestTCPListenAddrExplicitModes(t *testing.T) {
	setupCfg(18080, "")
	t.Setenv("FNNAS_GATEWAY_SOCKET", "/var/apps/moyue/target/moyue.sock")
	cases := []struct {
		mode string
		want string
	}{
		{"off", ""},
		{"none", ""},
		{"loopback", "127.0.0.1:18080"},
		{"lan", "0.0.0.0:18080"},
		{"all", ":18080"},
		{"192.168.1.10", "192.168.1.10:18080"},
		{"::1", "[::1]:18080"},
		{"nonsense", "127.0.0.1:18080"},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv("MB_LISTEN", tc.mode)
			if got := TCPListenAddr(); got != tc.want {
				t.Fatalf("MB_LISTEN=%q: want %q, got %q", tc.mode, tc.want, got)
			}
		})
	}
}

func TestPublicListenEnabled(t *testing.T) {
	setupCfg(18080, "")
	for _, mode := range []string{"all", "any", "public"} {
		t.Setenv("MB_LISTEN", mode)
		if !PublicListenEnabled() {
			t.Fatalf("PublicListenEnabled should be true for %q", mode)
		}
	}
	for _, mode := range []string{"off", "loopback", "lan", "192.168.1.10", ""} {
		t.Setenv("MB_LISTEN", mode)
		if PublicListenEnabled() {
			t.Fatalf("PublicListenEnabled should be false for %q", mode)
		}
	}
}

func TestConfigListenUnderEnvOverride(t *testing.T) {
	setupCfg(18080, "all")
	t.Setenv("FNNAS_GATEWAY_SOCKET", "")
	t.Setenv("MB_LISTEN", "off")
	if got := TCPListenAddr(); got != "" {
		t.Fatalf("MB_LISTEN should override config listen, got %q", got)
	}
}
