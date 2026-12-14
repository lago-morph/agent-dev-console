{{- define "adc-inbound-proxy.labels" -}}
app.kubernetes.io/name: adc-inbound-proxy
app.kubernetes.io/part-of: adc
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end -}}

{{- define "adc-inbound-proxy.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{/* Namespace of the proxy objects: the parent's console namespace (value namespace), else the release namespace. */}}
{{- define "adc-inbound-proxy.namespace" -}}
{{- .Values.namespace | default .Release.Namespace -}}
{{- end -}}
