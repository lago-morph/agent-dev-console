package credentials

import "testing"

func TestNames(t *testing.T) {
	if got := ValueSecretName("11111111-1111-4111-8111-111111111111"); got != "adc-push-11111111-1111-4111-8111-111111111111" {
		t.Errorf("ValueSecretName = %q", got)
	}
}
