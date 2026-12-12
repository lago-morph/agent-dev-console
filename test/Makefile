# Slice smoke harness of epic C10 (bead adc-tiy.3). See smoke/README.md.
#   make -C test smoke SLICE=<n> CONTEXT=<ctx> GITOPS_REPO=... NAMESPACE=... CONSOLE=... PROXY=... LOGS=kubectl
#   make -C test canary          CONTEXT=<ctx> GITOPS_REPO=... NAMESPACE=... CONSOLE=... PROXY=... LOGS=kubectl
# No variable has a default; smoke/run.sh refuses a missing one.

export SLICE CONTEXT GITOPS_REPO NAMESPACE CONSOLE PROXY LOGS

.PHONY: smoke canary

smoke:
	@bash smoke/run.sh smoke

canary:
	@bash smoke/run.sh canary
