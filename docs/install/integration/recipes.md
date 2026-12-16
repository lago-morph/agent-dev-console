# Recipes for other environments

**Not written yet:** bead adc-eye.16 fills this file. Every recipe will be guidance only, **not
tested**, and will name what to verify and link the chapter whose contract it fulfils
([secret-store.md](secret-store.md), [ingress.md](ingress.md), [dns.md](dns.md)).

Planned recipes (adc-eye.16): AWS with kind on EC2 and with EKS; AWS Secrets Manager or Vault
through ESO; Route 53 public and private hosted zones with external-dns; API Gateway HTTP API,
Lambda function URLs and Cloudflare Workers in front of the console and proxy upstreams; an
external observability stack (`telemetry.otlp.endpoint` and
`adc-inbound-proxy.telemetry.otlpEndpoint`).
