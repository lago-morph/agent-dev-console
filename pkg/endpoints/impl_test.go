package endpoints

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

func oneInstance() []ProxyInstance {
	return []ProxyInstance{{Name: "adc-inbound", Sides: []Side{SideInternal, SideExternal},
		Ports: map[Side]int{SideInternal: 8080, SideExternal: 8081}}}
}

func mustNew(t *testing.T, internal, external string) EndpointResolver {
	t.Helper()
	r, err := New(Config{InternalBaseURL: internal, ExternalBaseURL: external, Instances: oneInstance()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}

func fieldPaths(t *testing.T, err error) []string {
	t.Helper()
	var ve *errs.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *errs.ValidationError, got %T %v", err, err)
	}
	var out []string
	for _, f := range ve.Fields {
		out = append(out, f.Path)
	}
	return out
}

// IT-EP-01 (as revised r7: an empty internal base URL is accepted, A-19).
func TestNew_IT_EP_01(t *testing.T) {
	bad := []struct{ name, internal, external, key string }{
		{"relative internal", "/agents", "", keyInternalBaseURL},
		{"ftp internal", "ftp://a.test", "", keyInternalBaseURL},
		{"query internal", "https://a.test?x=1", "", keyInternalBaseURL},
		{"empty query internal", "https://a.test?", "", keyInternalBaseURL},
		{"fragment internal", "https://a.test#x", "", keyInternalBaseURL},
		{"no host internal", "https://", "", keyInternalBaseURL},
		{"query external", "https://a.test", "https://b.test/p?q", keyExternalBaseURL},
		{"relative external", "", "b.test", keyExternalBaseURL},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := New(Config{InternalBaseURL: c.internal, ExternalBaseURL: c.external, Instances: oneInstance()})
			if got := fieldPaths(t, err); !reflect.DeepEqual(got, []string{c.key}) {
				t.Fatalf("field paths = %v, want [%s]", got, c.key)
			}
		})
	}

	t.Run("trailing slash normalised", func(t *testing.T) {
		r := mustNew(t, "https://a.test/int/", "https://b.test/")
		if got, _ := r.EndpointBaseURL(SideInternal, "e"); got != "https://a.test/int/e" {
			t.Fatalf("internal = %q", got)
		}
		if got, _ := r.EndpointBaseURL(SideExternal, "e"); got != "https://b.test/e" {
			t.Fatalf("external = %q", got)
		}
	})
	t.Run("external empty accepted", func(t *testing.T) {
		r := mustNew(t, "https://a.test", "")
		if !r.SideConfigured(SideInternal) || r.SideConfigured(SideExternal) {
			t.Fatal("want internal configured, external not")
		}
	})
	t.Run("internal empty accepted", func(t *testing.T) {
		r := mustNew(t, "", "https://b.test")
		if r.SideConfigured(SideInternal) || !r.SideConfigured(SideExternal) {
			t.Fatal("want external configured, internal not")
		}
	})
	t.Run("instances", func(t *testing.T) {
		cases := []struct {
			name      string
			instances []ProxyInstance
			code      string
		}{
			{"side not served", []ProxyInstance{{Name: "i", Sides: []Side{SideInternal}, Ports: map[Side]int{SideInternal: 8080}}}, CodeSideNotServed},
			{"side served twice", append(oneInstance(), ProxyInstance{Name: "x", Sides: []Side{SideExternal}, Ports: map[Side]int{SideExternal: 1}}), CodeSideServedTwice},
			{"no port", []ProxyInstance{{Name: "i", Sides: []Side{SideInternal, SideExternal}, Ports: map[Side]int{SideInternal: 8080}}}, CodeInstancePortAbsent},
		}
		for _, c := range cases {
			_, err := New(Config{InternalBaseURL: "https://a.test", ExternalBaseURL: "https://b.test", Instances: c.instances})
			var ve *errs.ValidationError
			if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0].Path != keyInstances || ve.Fields[0].Code != c.code {
				t.Errorf("%s: got %v, want one %s error on %s", c.name, err, c.code, keyInstances)
			}
		}
	})
	t.Run("unconfigured side needs no instance", func(t *testing.T) {
		_, err := New(Config{InternalBaseURL: "https://a.test",
			Instances: []ProxyInstance{{Name: "i", Sides: []Side{SideInternal}, Ports: map[Side]int{SideInternal: 8080}}}})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// IT-EP-02: the decided examples (docs/00 §14.1, §15.3).
func TestURLs_IT_EP_02(t *testing.T) {
	r := mustNew(t, "", "https://api.example.com")
	for model, want := range map[string]string{
		"alpha": "https://api.example.com/github/review-alpha",
		"beta":  "https://api.example.com/github/review-beta",
	} {
		got := r.URLs("github", "bearer-token", []Side{SideExternal}, "review", model)
		if len(got) != 1 || got[0] != (EndpointURL{Endpoint: "github", Side: SideExternal, URL: want}) {
			t.Errorf("model %s: got %+v, want %s", model, got, want)
		}
	}
}

// IT-EP-03: exactly one "/" between parts; port and path kept.
func TestURLs_IT_EP_03(t *testing.T) {
	cases := map[string]string{
		"https://a.test/":            "https://a.test/e/w-m",
		"https://a.test:8443":        "https://a.test:8443/e/w-m",
		"http://a.test:8080/":        "http://a.test:8080/e/w-m",
		"https://a.test/adc/agents":  "https://a.test/adc/agents/e/w-m",
		"https://a.test/adc/agents/": "https://a.test/adc/agents/e/w-m",
	}
	for base, want := range cases {
		r := mustNew(t, base, "")
		got := r.URLs("e", "open", []Side{SideInternal}, "w", "m")
		if len(got) != 1 || got[0].URL != want {
			t.Errorf("base %s: got %+v, want %s", base, got, want)
		}
	}
}

// IT-EP-04: an unset external base yields internal URLs only.
func TestURLs_IT_EP_04(t *testing.T) {
	r := mustNew(t, "https://agents.int.adc.test", "")
	got := r.URLs("ep", "open", []Side{SideInternal, SideExternal}, "w", "m")
	want := []EndpointURL{{Endpoint: "ep", Side: SideInternal, URL: "https://agents.int.adc.test/ep/w-m"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, ok := r.EndpointBaseURL(SideExternal, "ep"); ok {
		t.Fatal("EndpointBaseURL(external) ok on an unconfigured side")
	}
}

// IT-EP-06: base path per side.
func TestBasePath_IT_EP_06(t *testing.T) {
	r, err := New(Config{InternalBaseURL: "https://a.test/int", ExternalBaseURL: "https://b.test/ext/v1/", Instances: oneInstance()})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.BasePath(SideInternal); got != "/int" {
		t.Errorf("internal = %q", got)
	}
	if got := r.BasePath(SideExternal); got != "/ext/v1" {
		t.Errorf("external = %q", got)
	}
	r = mustNew(t, "https://c.test", "")
	if got := r.BasePath(SideInternal); got != "" {
		t.Errorf("no path = %q", got)
	}
	if got := r.BasePath(SideExternal); got != "" {
		t.Errorf("unconfigured = %q", got)
	}
}

// IT-EP-09: a webhook Endpoint uses the Endpoint URL on both sides.
func TestURLs_IT_EP_09(t *testing.T) {
	r := mustNew(t, "https://agents.int.adc.test", "https://api.adc.test")
	got := r.URLs("ep-hook", "webhook", []Side{SideExternal, SideInternal}, "at-hook", "stub-a")
	want := []EndpointURL{
		{Endpoint: "ep-hook", Side: SideInternal, URL: "https://agents.int.adc.test/ep-hook/at-hook-stub-a"},
		{Endpoint: "ep-hook", Side: SideExternal, URL: "https://api.adc.test/ep-hook/at-hook-stub-a"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// IT-EP-10: disabled Endpoint and side base URLs.
func TestDisabled_IT_EP_10(t *testing.T) {
	r := mustNew(t, "https://agents.int.adc.test", "https://api.adc.test")
	if got := r.URLs("github", "open", nil, "w", "m"); len(got) != 0 {
		t.Fatalf("disabled Endpoint: got %+v", got)
	}
	if got, ok := r.EndpointBaseURL(SideInternal, "github"); !ok || got != "https://agents.int.adc.test/github" {
		t.Fatalf("EndpointBaseURL = %q, %v", got, ok)
	}
}

// IT-EP-12: the proxy instance serving each side.
func TestInstanceFor_IT_EP_12(t *testing.T) {
	r := mustNew(t, "https://a.test", "https://b.test")
	for s, port := range map[Side]int{SideInternal: 8080, SideExternal: 8081} {
		in, p, ok := r.InstanceFor(s)
		if !ok || in.Name != "adc-inbound" || p != port {
			t.Errorf("%s: %+v %d %v", s, in, p, ok)
		}
	}
	two := []ProxyInstance{
		{Name: "adc-inbound-internal", Sides: []Side{SideInternal}, Ports: map[Side]int{SideInternal: 8080}},
		{Name: "adc-inbound-external", Sides: []Side{SideExternal}, Ports: map[Side]int{SideExternal: 8081}},
	}
	r2, err := New(Config{InternalBaseURL: "https://a.test", ExternalBaseURL: "https://b.test", Instances: two})
	if err != nil {
		t.Fatal(err)
	}
	for s, want := range map[Side]string{SideInternal: "adc-inbound-internal:8080", SideExternal: "adc-inbound-external:8081"} {
		in, p, ok := r2.InstanceFor(s)
		if got := in.Name + ":" + strconv.Itoa(p); !ok || got != want {
			t.Errorf("%s: got %s, want %s", s, got, want)
		}
	}
	if _, _, ok := mustNew(t, "https://a.test", "").InstanceFor(SideExternal); ok {
		t.Error("InstanceFor on an unconfigured side is ok")
	}
	// The returned instance is a copy.
	in, _, _ := r.InstanceFor(SideInternal)
	in.Ports[SideInternal] = 1
	if _, p, _ := r.InstanceFor(SideInternal); p != 8080 {
		t.Error("resolver state changed through a returned instance")
	}
}
