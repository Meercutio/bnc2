package config

import "testing"

func TestTrustedProxyConfiguration(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128")
	c, err := LoadFromEnv()
	if err != nil || len(c.TrustedProxies) != 2 {
		t.Fatal("valid proxy configuration rejected")
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	c, err = LoadFromEnv()
	if err != nil || len(c.TrustedProxies) != 0 {
		t.Fatal("empty proxy configuration must disable trust")
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "invalid")
	if _, err = LoadFromEnv(); err == nil {
		t.Fatal("invalid trusted CIDR accepted")
	}
}
