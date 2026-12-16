{{- define "adc.labels" -}}
app.kubernetes.io/part-of: adc
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end -}}

{{- define "adc.consoleImage" -}}
{{- $img := printf "%s:%s" .Values.console.image.repository (.Values.console.image.tag | default .Chart.AppVersion) -}}
{{- if .Values.global.imageRegistry -}}{{ .Values.global.imageRegistry }}/{{ end -}}{{ $img }}
{{- end -}}

{{/* Agent-facing egress base URL (docs/06 V-2): the value, or derived from the Gateway. */}}
{{- define "adc.egressBaseUrl" -}}
{{- with .Values.runtime.egressGateway -}}
{{- .baseUrl | default (printf "http://%s.%s.svc.cluster.local:%v" .name $.Release.Namespace .listenerPort) -}}
{{- end -}}
{{- end -}}

{{/* Mount paths in the console pod (named in the console configuration, key mounts). */}}
{{- define "adc.mounts" -}}
config: /etc/adc/config
admins: /etc/adc/admins
gitopsToken: /etc/adc/secrets/gitops
oidcClientSecret: /etc/adc/secrets/oidc
workDir: /var/lib/adc
{{- end -}}

{{/*
adc.consoleConfig: the console configuration file (ConfigMap adc-config, key
values.yaml; docs/04 §9.1 keys, D-Q-41). It holds the values the console
reads, the release namespace and the paths of the mounted files; no secret.
*/}}
{{- define "adc.consoleConfig" -}}
{{- $m := include "adc.mounts" . | fromYaml -}}
{{- $runtime := deepCopy .Values.runtime -}}
{{- $gitops := omit .Values.gitops "credential" "argocd" -}}
{{- $oidc := omit .Values.auth.oidc "clientSecret" -}}
{{- $cfg := dict
  "consoleNamespace" .Release.Namespace
  "namespaces" .Values.namespaces
  "storage" .Values.storage
  "gitops" $gitops
  "auth" (dict "oidc" $oidc "adminGroup" .Values.auth.adminGroup)
  "runtime" $runtime
  "endpoints" .Values.endpoints
  "inbound" (merge (dict "proxy" (pick (index .Values "adc-inbound-proxy") "enabled" "instances" "routesConfigMap")) (pick .Values.inbound "internal" "external" "ingressGateway" "kagentBackend"))
  "models" (.Values.models | default dict)
  "defaults" (.Values.defaults | default dict)
  "secrets" (dict "storeRef" (pick .Values.secrets.storeRef "kind" "name" "create") "remoteKeyPrefix" .Values.secrets.remoteKeyPrefix)
  "gitRepositories" .Values.gitRepositories
  "limits" .Values.limits
  "telemetry" .Values.telemetry
  "mounts" (dict
    "adminSubjects" (printf "%s/subjects" $m.admins)
    "gitopsToken" (printf "%s/token" $m.gitopsToken)
    "oidcClientSecret" (printf "%s/clientSecret" $m.oidcClientSecret)
    "workDir" $m.workDir)
-}}
{{- toYaml $cfg -}}
{{- end -}}

{{/*
Listener name of the edge Gateway: the chart's (create: true) is https with a
TLS Secret, else http; the platform's (create: false) is ingress.gateway.sectionName
("" = every listener).
*/}}
{{- define "adc.edgeListener" -}}
{{- with .Values.ingress.gateway -}}
{{- if not .create }}{{ .sectionName | default "" }}{{ else if and .tls .tls.secretName }}https{{ else }}http{{ end -}}
{{- end -}}
{{- end -}}
