FROM public.ecr.aws/sam/build-python3.14:1.176.0@sha256:3bbfc3e0f4ff47cf7465561a37c458e6b6d7353b98b0bd9e8f56f5971123f569 AS builder

ADD . /workspace

WORKDIR /workspace

RUN mkdir -p /build && \
  uv export --locked --no-dev --no-emit-project --format requirements-txt --quiet --output-file /tmp/requirements.txt && \
  uv pip install --compile-bytecode --require-hashes --python "$(command -v python3)" -r /tmp/requirements.txt --target /build/python && \
  mv src/otel_wrapper.py /build/python && \
  mv layer/otel-instrument /build && \
  mv layer/otel-handler /build && \
  chmod 755 /build/otel-instrument && \
  chmod 755 /build/otel-handler && \
  rm -f /build/python/.lock && \
  rm -rf /build/python/boto* && \
  rm -rf /build/python/urllib3* && \
  cd /build && \
  zip -r opentelemetry-python-layer.zip otel-handler otel-instrument python

FROM scratch AS export
COPY --from=builder /build/opentelemetry-python-layer.zip /opentelemetry-python-layer.zip

FROM builder
CMD cp /build/opentelemetry-python-layer.zip /out/opentelemetry-python-layer.zip
