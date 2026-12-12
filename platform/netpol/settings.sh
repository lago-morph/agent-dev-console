# shellcheck shell=bash disable=SC2034
# Settings of area netpol, shared by install.sh and smoke.sh. Sourced after ../lib.sh.
#
# CONSOLE_NS: the console namespace (04 §9.2 <console-ns>, the Helm release namespace): the
#   Inbound Auth Proxy and Gateway adc-ingress run there. adc-system (owner decision adc-njl.1,
#   question 5); override with ADC_CONSOLE_NS.
# EDGE_NS: the namespace of the external ingress Gateway adc-edge. The console namespace, where
#   the chart creates the side Gateways (04 §9.5 step 2). If open question 09 Q-63 is answered
#   with Gateways in another namespace, set ADC_EDGE_GATEWAY_NS.
# PROXY_EXTERNAL_PORT: the Inbound Auth Proxy's external port, a chart value
#   (inbound.proxy.instances[].ports.external, 04 §9.1; documented default 8081). Must match the
#   chart value; override with ADC_PROXY_EXTERNAL_PORT.
# KAGENT_NS: where area gateway installs the kagent controller.
CONSOLE_NS="${ADC_CONSOLE_NS:-adc-system}"
EDGE_NS="${ADC_EDGE_GATEWAY_NS:-$CONSOLE_NS}"
KAGENT_NS="kagent"
PROXY_EXTERNAL_PORT="${ADC_PROXY_EXTERNAL_PORT:-8081}"
NETPOL_DIR="${PLATFORM_DIR}/netpol"
