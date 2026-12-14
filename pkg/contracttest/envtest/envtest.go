// Package envtest starts a Kubernetes API server (kube-apiserver and etcd, no
// controllers) for the golden / envtest stage of docs/10 §3: the dry-run of
// the generated manifests against the pinned CRDs (bead adc-6yi.6) and the
// CredentialStore rows that need an API server (bead adc-pyd.2).
//
// The binaries come from the envtest release of the pinned Kubernetes version
// (KubernetesVersion, the kubernetes.version of platform/versions.yaml),
// downloaded and checked by `make envtest-assets` into
// .cache/envtest/<version>-<os>-<arch> of the repository. KUBEBUILDER_ASSETS
// overrides the directory. Nothing is downloaded at test time.
//
// Tests that use it carry the build tag envtest, so `go test ./...` (the PR
// gate) does not start an API server; `make golden` runs them.
package envtest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"k8s.io/client-go/rest"
	ctrlenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
)

// KubernetesVersion is the version of the envtest binaries; it matches
// kubernetes.version in platform/versions.yaml (the Makefile downloads it).
const KubernetesVersion = "1.37.0"

// AssetsDir returns the directory of the envtest binaries: KUBEBUILDER_ASSETS
// when set, otherwise .cache/envtest/<KubernetesVersion>-<os>-<arch> in the
// repository that contains the working directory.
func AssetsDir() (string, error) {
	if d := os.Getenv("KUBEBUILDER_ASSETS"); d != "" {
		return d, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return filepath.Join(d, ".cache", "envtest", fmt.Sprintf("%s-%s-%s", KubernetesVersion, runtime.GOOS, runtime.GOARCH)), nil
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("no go.mod above %s", wd)
		}
	}
}

// Start starts an API server with the CRDs of crdPaths (files or
// directories of YAML) installed and established, stops it when the test
// ends, and returns its client configuration (cluster-admin).
func Start(t testing.TB, crdPaths ...string) *rest.Config {
	t.Helper()
	dir, err := AssetsDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "kube-apiserver")); err != nil {
		t.Fatalf("envtest binaries not found in %s (run `make envtest-assets`): %v", dir, err)
	}
	env := &ctrlenvtest.Environment{
		BinaryAssetsDirectory: dir,
		CRDDirectoryPaths:     crdPaths,
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("start envtest: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Stop(); err != nil {
			t.Errorf("stop envtest: %v", err)
		}
	})
	return cfg
}
