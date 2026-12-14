package store

import (
	"sort"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// snapshot is the immutable view of the console objects at one commit, with
// the indexes of docs/04 §3.4.
type snapshot struct {
	commit  core.CommitSHA
	objects map[core.ObjectRef]core.Object
	lists   map[core.Kind][]objectstore.Entry
	ids     map[core.Kind]map[string]string // name → id
	names   map[core.Kind]map[string]string // id → name

	referrers   map[core.ObjectRef][]core.ObjectRef
	subscribers map[string][]string  // Endpoint → Workers
	agents      map[string][2]string // Runtime Agent → Worker, Model
	generated   map[string][]byte    // files below <path>/generated/
}

var _ objectstore.Snapshot = (*snapshot)(nil)

func (s *snapshot) Commit() core.CommitSHA { return s.commit }

// Get returns a copy of the object, so that the snapshot stays immutable.
func (s *snapshot) Get(ref core.ObjectRef) (core.Object, bool) {
	o, ok := s.objects[ref]
	if !ok {
		return nil, false
	}
	return o.DeepCopyObject(), true
}

func (s *snapshot) List(kind core.Kind) []objectstore.Entry {
	src := s.lists[kind]
	out := make([]objectstore.Entry, len(src))
	for i, e := range src {
		out[i] = e
		if e.Object != nil {
			out[i].Object = e.Object.DeepCopyObject()
		}
	}
	return out
}

func (s *snapshot) Referrers(target core.ObjectRef) []core.ObjectRef {
	return append([]core.ObjectRef(nil), s.referrers[target]...)
}

func (s *snapshot) RuntimeAgentOwner(name string) (worker, model string, ok bool) {
	o, ok := s.agents[name]
	return o[0], o[1], ok
}

func (s *snapshot) IDOf(kind core.Kind, name string) (string, bool) {
	id, ok := s.ids[kind][name]
	return id, ok
}

func (s *snapshot) NameOf(kind core.Kind, id string) (string, bool) {
	name, ok := s.names[kind][id]
	return name, ok
}

func (s *snapshot) Subscribers(endpoint string) []string {
	return append([]string(nil), s.subscribers[endpoint]...)
}

func (s *snapshot) Flags(ref core.ObjectRef) (core.Flags, bool) {
	o, ok := s.objects[ref]
	if !ok {
		return core.Flags{}, false
	}
	return o.Flags(), true
}

// index fills the derived indexes from the objects.
func (s *snapshot) index() {
	s.referrers = map[core.ObjectRef][]core.ObjectRef{}
	s.subscribers = map[string][]string{}
	s.agents = map[string][2]string{}
	seen := map[[2]core.ObjectRef]bool{}
	for ref, o := range s.objects {
		for _, a := range o.Associations() {
			t := a.Target
			if t == (core.ObjectRef{}) {
				continue // inline chain item or secretRef slot
			}
			if !seen[[2]core.ObjectRef{ref, t}] {
				seen[[2]core.ObjectRef{ref, t}] = true
				s.referrers[t] = append(s.referrers[t], ref)
			}
			if ref.Kind != core.KindWorker {
				continue
			}
			switch t.Kind {
			case core.KindEndpoint: // endpointRefs, AS-11
				s.subscribers[t.Name] = appendOnce(s.subscribers[t.Name], ref.Name)
			case core.KindModel: // modelRefs, AS-3; Runtime Agent <worker>-<model> (FR-071)
				s.agents[ref.Name+"-"+t.Name] = [2]string{ref.Name, t.Name}
			}
		}
	}
	for t := range s.referrers {
		refs := s.referrers[t]
		sort.Slice(refs, func(i, j int) bool {
			if refs[i].Kind != refs[j].Kind {
				return refs[i].Kind < refs[j].Kind
			}
			return refs[i].Name < refs[j].Name
		})
	}
	for e := range s.subscribers {
		sort.Strings(s.subscribers[e])
	}
}

func appendOnce(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
