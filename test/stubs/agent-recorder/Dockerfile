# Build context: test/stubs (shared code in _lib/). See deploy/dev-cluster/platform/stubs/install.sh.
FROM python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
WORKDIR /app
COPY _lib/stubkit.py agent-recorder/agent_recorder.py ./
USER 65532:65532
ENV PYTHONUNBUFFERED=1
EXPOSE 8083 9090
ENTRYPOINT ["python", "/app/agent_recorder.py"]
