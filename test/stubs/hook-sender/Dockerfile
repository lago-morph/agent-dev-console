# Build context: test/stubs (shared code in _lib/). See deploy/dev-cluster/platform/stubs/install.sh.
# CLI image: "hook-sender ..." runs the tool; the default command keeps a pod alive for kubectl exec.
# curl is included for ad-hoc probes by the spikes.
FROM python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY _lib/stubclient.py hook-sender/hook_sender.py ./
RUN printf '#!/bin/sh\nexec python /app/hook_sender.py "$@"\n' > /usr/local/bin/hook-sender && chmod 755 /usr/local/bin/hook-sender
USER 65532:65532
ENV PYTHONUNBUFFERED=1
EXPOSE 8080
CMD ["sleep", "infinity"]
