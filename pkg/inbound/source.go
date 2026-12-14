package inbound

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/metric"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
)

// SourceConfig configures a Source.
type SourceConfig struct {
	Client    kubernetes.Interface
	Namespace string // the console namespace
	// ConfigMap is the routing-table ConfigMap (inbound.proxy.routesConfigMap,
	// default RouteTableConfigMap); its key RouteTableKey holds the table.
	ConfigMap string
	// Sides are the sides this instance serves.
	Sides []string
	// SecretWait is how long a new table waits for the credential Secrets it
	// newly references before it is applied anyway (inbound.proxy.
	// configSecretWait, A-06); an Endpoint whose Secret is still missing then
	// answers 503.
	SecretWait time.Duration
	// LoadErrors counts rejected routing tables; nil = not counted.
	LoadErrors metric.Int64Counter
	Logger     *slog.Logger
}

// Source keeps the routing table and the credential Secrets of one proxy
// instance current through the Kubernetes API (informers, not volume
// mounts; docs/04 §3.17 "Config reload", FR-181, A-06). A new table is
// applied atomically; a table that does not parse is logged and counted and
// the last good one keeps serving; the instance is ready once a table was
// applied.
type Source struct {
	cfg     SourceConfig
	current atomic.Pointer[Table]

	mu      sync.Mutex
	secrets map[string]map[string][]byte // Secret name → data
	pending *Table
	since   time.Time // when pending arrived
	lastCM  string    // routes.yaml content last seen

	wake chan struct{}
}

// NewSource returns a Source; Run starts it.
func NewSource(cfg SourceConfig) *Source {
	if cfg.ConfigMap == "" {
		cfg.ConfigMap = RouteTableConfigMap
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Source{cfg: cfg, secrets: map[string]map[string][]byte{}, wake: make(chan struct{}, 1)}
}

// Table returns the table in force, nil before the first one was applied.
func (s *Source) Table() *Table { return s.current.Load() }

// Ready reports whether a table was applied.
func (s *Source) Ready() bool { return s.current.Load() != nil }

// Secret returns the cached value of key k.Key of Secret k.Secret.
func (s *Source) Secret(k SecretKey) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.secrets[k.Secret][k.Key]
	return v, ok
}

// Run watches the ConfigMap and the Secrets of the namespace until ctx ends.
func (s *Source) Run(ctx context.Context) error {
	cmFactory := informers.NewSharedInformerFactoryWithOptions(s.cfg.Client, 0,
		informers.WithNamespace(s.cfg.Namespace),
		informers.WithTweakListOptions(func(o *metav1.ListOptions) {
			o.FieldSelector = fields.OneTermEqualSelector("metadata.name", s.cfg.ConfigMap).String()
		}))
	secFactory := informers.NewSharedInformerFactoryWithOptions(s.cfg.Client, 0, informers.WithNamespace(s.cfg.Namespace))

	cmInf := cmFactory.Core().V1().ConfigMaps().Informer()
	secInf := secFactory.Core().V1().Secrets().Informer()
	if _, err := cmInf.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(o any) { s.onConfigMap(o) },
		UpdateFunc: func(_, o any) { s.onConfigMap(o) },
	}); err != nil {
		return err
	}
	if _, err := secInf.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(o any) { s.onSecret(o, false) },
		UpdateFunc: func(_, o any) { s.onSecret(o, false) },
		DeleteFunc: func(o any) { s.onSecret(o, true) },
	}); err != nil {
		return err
	}
	secFactory.Start(ctx.Done())
	cmFactory.Start(ctx.Done())
	// Secrets first, so that the first table finds them cached.
	secFactory.WaitForCacheSync(ctx.Done())
	cmFactory.WaitForCacheSync(ctx.Done())

	for {
		s.mu.Lock()
		var timer <-chan time.Time
		if s.pending != nil {
			timer = time.After(time.Until(s.since.Add(s.cfg.SecretWait)))
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			cmFactory.Shutdown()
			secFactory.Shutdown()
			return nil
		case <-s.wake:
		case <-timer:
		}
		s.applyPending()
	}
}

func (s *Source) onConfigMap(o any) {
	cm, ok := o.(*corev1.ConfigMap)
	if !ok || cm.Name != s.cfg.ConfigMap {
		return
	}
	data := cm.Data[RouteTableKey]
	s.mu.Lock()
	if data == s.lastCM {
		s.mu.Unlock()
		return
	}
	s.lastCM = data
	s.mu.Unlock()

	t, err := ParseTable([]byte(data), s.cfg.Sides)
	if err != nil {
		s.cfg.Logger.Error("inbound: routing table rejected, keeping the previous one", "error", err.Error())
		if s.cfg.LoadErrors != nil {
			s.cfg.LoadErrors.Add(context.Background(), 1)
		}
		return
	}
	s.mu.Lock()
	s.pending, s.since = t, time.Now()
	s.mu.Unlock()
	s.poke()
}

func (s *Source) onSecret(o any, deleted bool) {
	if d, ok := o.(cache.DeletedFinalStateUnknown); ok {
		o = d.Obj
	}
	sec, ok := o.(*corev1.Secret)
	if !ok {
		return
	}
	s.mu.Lock()
	if deleted {
		delete(s.secrets, sec.Name)
	} else {
		s.secrets[sec.Name] = sec.Data
	}
	pending := s.pending != nil
	s.mu.Unlock()
	if pending {
		s.poke()
	}
}

func (s *Source) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// applyPending applies the pending table when every Secret it references is
// cached, or when it has waited SecretWait.
func (s *Source) applyPending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.pending
	if t == nil {
		return
	}
	missing := 0
	for _, k := range t.Secrets() {
		if _, ok := s.secrets[k.Secret][k.Key]; !ok {
			missing++
		}
	}
	if missing > 0 && time.Since(s.since) < s.cfg.SecretWait {
		return
	}
	s.pending = nil
	s.current.Store(t)
	s.cfg.Logger.Info("inbound: routing table applied", "hash", t.Hash, "missing_secrets", missing)
}
