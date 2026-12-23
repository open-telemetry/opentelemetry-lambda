FROM public.ecr.aws/sam/build-nodejs22.x:1.174.0 as builder

ADD . /workspace
WORKDIR /workspace/distros/otel

RUN mkdir -p /build && \
    npm ci && \
    npm run clean && \
    npm run compile && \
    npm run install-externals && \
    cd build/workspace && \
    zip -r /build/opentelemetry-nodejs-layer.zip .

FROM scratch AS export
COPY --from=builder /build/opentelemetry-nodejs-layer.zip /opentelemetry-nodejs-layer.zip

FROM builder

CMD cp /build/opentelemetry-nodejs-layer.zip /out/
