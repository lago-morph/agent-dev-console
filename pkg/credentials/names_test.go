package credentials

import "testing"

func TestNames(t *testing.T) {
	if got := ValueSecretName("11111111-1111-4111-8111-111111111111"); got != "adc-push-11111111-1111-4111-8111-111111111111" {
		t.Errorf("ValueSecretName = %q", got)
	}
	for in, want := range map[string]string{
		"adc/gateway-tokens/review-alpha": "adc-sys-adc-gateway-tokens-review-alpha",
		"Team_A/gateway-tokens/x.y":       "adc-sys-team-a-gateway-tokens-x.y",
		"adc/gateway-tokens/":             "adc-sys-adc-gateway-tokens",
	} {
		if got := SystemSecretName(in); got != want {
			t.Errorf("SystemSecretName(%q) = %q, want %q", in, got, want)
		}
	}
}
