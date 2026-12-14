package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes/fake"

	"github.com/lago-morph/agent-dev-console/pkg/inbound"
)

func TestParseFlags(t *testing.T) {
	base := []string{"-namespace", "adc-system", "-identity-key-file", "/k", "-otlp-endpoint", "http://otel:4317"}
	c, err := parseFlags(base)
	if err != nil {
		t.Fatal(err)
	}
	if c.sides[inbound.SideInternal] != 8080 || c.sides[inbound.SideExternal] != 8081 || c.opsPort != 9090 || c.configMap != inbound.RouteTableConfigMap {
		t.Errorf("defaults: %+v", c)
	}
	if c.streaming != (inbound.StreamConfig{IdleTimeout: 300 * time.Second, KeepAliveInterval: 30 * time.Second}) {
		t.Errorf("streaming defaults: %+v", c.streaming)
	}
	c, err = parseFlags(append(base, "-sides", "external=9081", "-resource-attributes", "deployment.environment=dev",
		"-stream-idle-timeout", "0", "-stream-keepalive-interval", "45s"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.sides) != 1 || c.sides[inbound.SideExternal] != 9081 || c.resAttrs["deployment.environment"] != "dev" ||
		c.streaming != (inbound.StreamConfig{KeepAliveInterval: 45 * time.Second}) {
		t.Errorf("one side: %+v", c)
	}
	for _, bad := range [][]string{
		{"-identity-key-file", "/k", "-otlp-endpoint", "http://otel:4317"},
		{"-namespace", "n", "-otlp-endpoint", "http://otel:4317"},
		{"-namespace", "n", "-identity-key-file", "/k"},
		append(base, "-sides", "both=1"),
		append(base, "-sides", "internal=x"),
		append(base, "-sides", "internal=1,internal=2"),
		append(base, "-stream-idle-timeout", "-1s"),
	} {
		t.Setenv("POD_NAMESPACE", "")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		if _, err := parseFlags(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestOpsHandler(t *testing.T) {
	src := inbound.NewSource(inbound.SourceConfig{Client: fake.NewClientset(), Namespace: "n"})
	h := opsHandler(src)
	for path, want := range map[string]int{"/healthz": http.StatusOK, "/readyz": http.StatusServiceUnavailable} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}
