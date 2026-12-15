# Build context: test/stubs. See deploy/install.sh (STUBS=mock-oidc).
FROM python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
WORKDIR /app
COPY mock-oidc/mock_oidc.py ./
USER 65532:65532
ENV PYTHONUNBUFFERED=1
EXPOSE 8080
ENTRYPOINT ["python", "/app/mock_oidc.py"]
