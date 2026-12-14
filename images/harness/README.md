# adc-harness

The harness image of this project (epic C8, `00` §22; bead adc-zmy): the kagent Go ADK harness
image of the installed kagent release plus `curl` and `jq` (`git` is already in the base). The
kagent harness's bash tool runs in this image, so these are the programs an agent can call
(`docs/research/kagent-harness.md`, Q3/Q4; `00` §15.5).

| | |
| --- | --- |
| Base | `ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d1509aefd62dc60e2724d24240d952d481a30cfc67006ddf799a93c3ca36` (OCI index; linux/amd64 manifest `sha256:757ad275…ab1d`), Alpine 3.24.4 |
| Where the pin comes from | `harnessImages.kagent` in ConfigMap `kagent/kagent-controller` of kagent **v1.1.0-beta1** (`release: 1.1.0-beta1`); the same ref is `status.workloadImage` of Agents on the default Harness |
| Added | `apk add --no-cache curl git jq` (2026-12-12: curl 8.23.0, jq 1.8.2, git 2.54.1) |
| User | `65532:65532` (`kagent`, `HOME=/home/kagent`), as in the base; `ENTRYPOINT ["/app"]` inherited |
| Built image | `adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338` (linux/amd64; Docker's containerd image store, so the image ID is the manifest digest) |

Rebuild whenever the kagent release changes: a controller/ADK version mismatch is unsupported.
Package versions are not pinned (Alpine repositories only keep the latest), so "reproducible"
means: always built from the pinned base digest.

## Build target and structure check (bead adc-dfn)

```sh
make harness-check                     # = make harness-image, then images/harness/check.sh
make harness-image HARNESS_IMAGE=adc-harness:v1.1.0-beta1
```

`make harness-image` builds with `BASE_IMAGE` = `kagent.images.golangADK` from
`platform/versions.yaml`; to move to another kagent release, update that pin and the
`ARG BASE_IMAGE` default in the Dockerfile together. `check.sh` fails unless the Dockerfile
default equals the pin, the image carries the pin as `org.opencontainers.image.base.name`, the
default user is `65532:65532`, and `curl`, `git` and `jq` run as that user. CI runs it (job
"Harness image" of the PR gate) only when `images/harness/**` or `platform/versions.yaml`
changes.

## How kagent consumes it (Substrate, gVisor)

A Harness selects the image with `spec.workload.image`, which must be pinned by `sha256` digest
(kagent `go/core/internal/translator/images.go` at v1.1.0-beta1). The agent does **not** run as
a Kubernetes container: it is a Substrate actor inside the shared WorkerPool pod
(`ateworker-gvisor`). The node daemon **atelet pulls the image itself from a registry**
(go-containerregistry, `internal/imagecache` of Substrate v1.1.0-rc.1) into its cache under
`/var/lib/ate/image-cache`; it never looks at the node's containerd. So `kind load docker-image`
is enough for an ordinary pod, but not for an agent. The dev cluster therefore has a small
in-cluster registry:

* Manifest: `images/harness/registry.yaml` (`kubectl --context kind-agent-dev-console-dev apply -f images/harness/registry.yaml`).
* Namespace `adc-registry`: Deployment and Service `registry` (`registry:3` by digest
  `sha256:66d78699…fdf5`, PVC 2Gi), Service ClusterIP pinned to **`10.96.200.10:5000`**.
* The ref uses the IP on purpose: go-containerregistry talks plain HTTP only to RFC 1918,
  loopback and `*.localhost` hosts, and atelet runs without `--localhost-registry-replacement`.
  A DNS name such as `registry.adc-registry.svc:5000` would be tried over HTTPS and fail.

## Build, load, publish (dev cluster `agent-dev-console-dev`)

```sh
K="kubectl --context kind-agent-dev-console-dev"
docker build -t adc-harness:dev images/harness
kind load docker-image adc-harness:dev --name agent-dev-console-dev        # plain pods
$K -n adc-registry port-forward svc/registry 15000:5000 &                  # agents (atelet)
docker tag adc-harness:dev localhost:15000/adc-harness:v1.1.0-beta1
docker push localhost:15000/adc-harness:v1.1.0-beta1                       # prints the digest
```

Harness `adc-runtime/adc-harness` (uses the shared WorkerPool `adc-runtime/kagent-default`;
the image is chosen per actor, not per WorkerPool, so no extra pool is needed):

```yaml
apiVersion: api.kagent.dev/v1alpha3
kind: Harness
metadata: {name: adc-harness, namespace: adc-runtime}
spec:
  kagent: {}
  workload:
    image: 10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338
  substrate:
    snapshotPolicy: {location: "s3://ate-snapshots/kagent/"}
    workerPoolRef: {name: kagent-default}
```

An Agent uses it with `spec.harnessRef.name: adc-harness`.

## Verification (2026-12-12)

* Plain pod from the kind-loaded image (`imagePullPolicy: Never`): `uid=65532(kagent)
  gid=65532(kagent)`, `/usr/bin/curl`, `jq-1.8.2`, `git version 2.54.1`, `HOME=/home/kagent`.
* Agent `adc-runtime/adc-harness-check` (Harness `adc-harness`; ModelConfig: provider
  Anthropic, model `stub-model`, `baseUrl: http://stub-llm.adc-stubs.svc.cluster.local:8080`,
  dummy key; all three deleted afterwards): Ready, `status.workloadImage` = the ref above, atelet
  logged the pull from `10.96.200.10:5000`. An A2A `SendMessage` with
  `#script:sh id; for t in curl jq git; do command -v $t; done; …` made stub-llm call kagent's
  `bash` tool; the task COMPLETED with `uid=65532(kagent) gid=65532(kagent)`, `/usr/bin/curl`,
  `/usr/bin/jq`, `/usr/bin/git`, the three versions, `HOME=/home/kagent`, `exit=0`, run inside
  the gVisor actor.
* kagent offers the tools `read_file, write_file, edit_file, list_files, grep_file, bash,
  ask_user`; the shell tool is `bash` with argument `command` (what stub-llm's
  `SHELL_TOOL_REGEX` already picks).
