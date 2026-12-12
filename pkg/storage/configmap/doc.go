// Package configmap is the MVP storage backend: console objects encoded as
// ConfigMaps (docs/05 §10.1). Only this package knows the ConfigMap envelope
// and its keys; other packages use the interfaces of package storage.
package configmap
