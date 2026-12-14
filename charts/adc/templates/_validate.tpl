{{/*
adc.validate: the checks values.schema.json cannot express (docs/04 §3.16
"Validates", §9.1 schema rules). Each failure names the values key.
*/}}
{{- define "adc.validate" -}}
{{- $errs := list -}}
{{- /* namespaces: the chart creates both, so neither may be the release namespace (Helm stores the release there first) */ -}}
{{- range $role := list "console" "runtime" -}}
{{- if eq (index $.Values.namespaces $role) $.Release.Namespace -}}
{{- $errs = append $errs (printf "namespaces.%s: %q is the release namespace; the chart creates this namespace, install the release into another one (helm install -n <other>)" $role $.Release.Namespace) -}}
{{- end -}}
{{- end -}}
{{- if eq .Values.namespaces.console .Values.namespaces.runtime -}}
{{- $errs = append $errs "namespaces.runtime: must differ from namespaces.console (docs/00 §19.5)" -}}
{{- end -}}
{{- $proxyNs := index .Values "adc-inbound-proxy" -}}
{{- if and $proxyNs.enabled (ne ($proxyNs.namespace | default "") .Values.namespaces.console) -}}
{{- $errs = append $errs (printf "adc-inbound-proxy.namespace: must equal namespaces.console (%q)" .Values.namespaces.console) -}}
{{- end -}}
{{- /* withdrawn keys */ -}}
{{- range $path, $why := include "adc.withdrawnKeys" . | fromYaml -}}
{{- $cur := $.Values -}}
{{- $found := true -}}
{{- range $k := splitList "." $path -}}
{{- if and $found (kindIs "map" $cur) (hasKey $cur $k) -}}
{{- $cur = index $cur $k -}}
{{- else -}}
{{- $found = false -}}
{{- end -}}
{{- end -}}
{{- if $found -}}
{{- $errs = append $errs (printf "%s: withdrawn key; replacement: %s" $path $why) -}}
{{- end -}}
{{- end -}}
{{- /* side ingress: hostname equals the host of the side's baseUrl */ -}}
{{- range $side := list "internal" "external" -}}
{{- $s := index $.Values.inbound $side -}}
{{- if and $s.ingress $s.ingress.create -}}
{{- if not $s.baseUrl -}}
{{- $errs = append $errs (printf "inbound.%s.baseUrl: required when inbound.%s.ingress.create is true" $side $side) -}}
{{- else if ne (urlParse $s.baseUrl).host $s.ingress.hostname -}}
{{- $errs = append $errs (printf "inbound.%s.ingress.hostname: %q must equal the host of inbound.%s.baseUrl (%q)" $side $s.ingress.hostname $side (urlParse $s.baseUrl).host) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- /* a side on the edge Gateway names the edge listener (adc.edgeListener) */ -}}
{{- range $side := list "internal" "external" -}}
{{- $i := (index $.Values.inbound $side).ingress -}}
{{- if and $i $i.create (eq $i.gateway.name $.Values.ingress.gateway.name) (ne ($i.gateway.sectionName | default "") (include "adc.edgeListener" $)) -}}
{{- $errs = append $errs (printf "inbound.%s.ingress.gateway.sectionName: must be %q, the listener of the edge Gateway %s" $side (include "adc.edgeListener" $) $.Values.ingress.gateway.name) -}}
{{- end -}}
{{- end -}}
{{- /* proxy instances (docs/06 §6.1, FR-188): unique names; every side with a baseUrl served by an instance; a served side has a baseUrl. The sub-chart itself rejects a side served twice and a missing side port. */ -}}
{{- $proxy := index .Values "adc-inbound-proxy" -}}
{{- if $proxy.enabled -}}
{{- $names := dict -}}
{{- $served := dict -}}
{{- range $i, $inst := $proxy.instances -}}
{{- if hasKey $names $inst.name -}}
{{- $errs = append $errs (printf "adc-inbound-proxy.instances[%d].name: %q is used twice" $i $inst.name) -}}
{{- end -}}
{{- $_ := set $names $inst.name true -}}
{{- range $side := $inst.sides -}}
{{- $_ := set $served $side $inst.name -}}
{{- if not (index $.Values.inbound $side).baseUrl -}}
{{- $errs = append $errs (printf "adc-inbound-proxy.instances[%d].sides: side %s has no inbound.%s.baseUrl" $i $side $side) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- range $side := list "internal" "external" -}}
{{- if and (index $.Values.inbound $side).baseUrl (not (hasKey $served $side)) -}}
{{- $errs = append $errs (printf "adc-inbound-proxy.instances: no instance serves side %s (inbound.%s.baseUrl is set)" $side $side) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- /* field names unique per provider, incl. models.commonFields (docs/04 §9.1) */ -}}
{{- $common := list -}}
{{- range (.Values.models.commonFields | default list) -}}
{{- if has .name $common -}}
{{- $errs = append $errs (printf "models.commonFields: field %q is defined twice" .name) -}}
{{- end -}}
{{- $common = append $common .name -}}
{{- end -}}
{{- range $p, $prov := (.Values.models.providers | default dict) -}}
{{- $seen := $common -}}
{{- range ($prov.fields | default list) -}}
{{- if has .name $seen -}}
{{- $errs = append $errs (printf "models.providers.%s.fields: field %q is defined twice (incl. models.commonFields)" $p .name) -}}
{{- end -}}
{{- $seen = append $seen .name -}}
{{- end -}}
{{- end -}}
{{- /* mvp strictness (docs/04 §9.1, §9.3) */ -}}
{{- if eq .Values.global.environment "mvp" -}}
{{- if not (regexMatch "@sha256:[0-9a-f]{64}$" .Values.runtime.kagent.harness.image) -}}
{{- $errs = append $errs "runtime.kagent.harness.image: must be digest-pinned (<repository>@sha256:<digest>) when global.environment is mvp" -}}
{{- end -}}
{{- if eq .Values.runtime.kagent.authMode "insecure" -}}
{{- $errs = append $errs "runtime.kagent.authMode: insecure is refused when global.environment is mvp" -}}
{{- end -}}
{{- end -}}
{{- if $errs -}}
{{- fail (printf "\n%s" (join "\n" $errs)) -}}
{{- end -}}
{{- end -}}

{{/* adc.harnessDigestWarning: the dev-profile warning for a tag-only harness image (IT-HELM-05). */}}
{{- define "adc.harnessDigestWarning" -}}
{{- if not (regexMatch "@sha256:[0-9a-f]{64}$" .Values.runtime.kagent.harness.image) -}}
WARNING: runtime.kagent.harness.image is not digest-pinned (<repository>@sha256:<digest>); global.environment=mvp refuses it.
{{- end -}}
{{- end -}}
