package egress

import (
	"strconv"
)

// Config is the Helm configuration the egress generator uses (docs/04 §9.1
// runtime.egressGateway.*). Empty fields with a Helm default get that
// default in New and in the URL helpers.
//
// The agentgateway egress is interim: it goes once kagent EgressPolicy can
// filter paths itself (owner decision A6, docs/00 §25; docs/06 §2).
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime

	// GatewayName is runtime.egressGateway.name (default adc-egress): the
	// Gateway every generated route attaches to, listener "http" (docs/06
	// §2.2), and the prefix of the per-Connection Services <gw>-<c>.
	GatewayName string
	// ListenerPort is runtime.egressGateway.listenerPort (default 8080): the
	// port of the Gateway's listener and of every per-Connection Service.
	ListenerPort int
}

// Helm defaults (docs/04 §9.1).
const (
	DefaultGatewayName  = "adc-egress"
	DefaultListenerPort = 8080
	// GatewayListener is the listener of the egress Gateway the generated
	// routes attach to (docs/06 §2.2).
	GatewayListener = "http"
)

func (cfg Config) withDefaults() Config {
	if cfg.GatewayName == "" {
		cfg.GatewayName = DefaultGatewayName
	}
	if cfg.ListenerPort == 0 {
		cfg.ListenerPort = DefaultListenerPort
	}
	return cfg
}

// ServiceName is the per-Connection Service <gw>-<c> of Connection or
// GitRepository c (docs/06 §1.2, §2.3).
func (cfg Config) ServiceName(c string) string {
	return cfg.withDefaults().GatewayName + "-" + c
}

// Host is the agent-facing hostname of c,
// <gw>-<c>.<console-ns>.svc.cluster.local: the HTTPRoute hostname and the
// host of the EgressPolicy destination (docs/06 §2.3, §4).
func (cfg Config) Host(c string) string {
	return cfg.ServiceName(c) + "." + cfg.ConsoleNamespace + ".svc.cluster.local"
}

// ConnectionURL is the agent-facing origin of c,
// http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort> (docs/06
// §2.3): the EgressPolicy destination; the base URL of origin <o> is
// ConnectionURL(c) + "/" + <o>.
func (cfg Config) ConnectionURL(c string) string {
	return "http://" + cfg.Host(c) + ":" + strconv.Itoa(cfg.withDefaults().ListenerPort)
}

// Generator generates the egress objects. Package kagent calls Connection
// from GenerateConnection and Worker from GenerateWorker.
type Generator struct {
	cfg Config
}

// New returns an egress generator.
func New(cfg Config) *Generator {
	return &Generator{cfg: cfg.withDefaults()}
}
