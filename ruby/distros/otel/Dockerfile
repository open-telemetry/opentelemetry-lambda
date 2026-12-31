# Builds one layer with gems for each Ruby version on both x86_64 and arm64.
# The build context named "language" is the ruby directory, whose Gemfile is imported by the one here.

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby3.3:1.176.0@sha256:4b8e180b39520a2f69b66528d3e0c346bcba31482b8ebd86fc4a3e110ddc24d6 AS ruby3.3-amd64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby3.3:1.176.0@sha256:4b8e180b39520a2f69b66528d3e0c346bcba31482b8ebd86fc4a3e110ddc24d6 AS ruby3.3-arm64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby3.4:1.176.0@sha256:9d9fee7fe6d3c13f772c35dd3e6aded1c18e5b7f3803aad50f63e631f39c2189 AS ruby3.4-amd64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby3.4:1.176.0@sha256:9d9fee7fe6d3c13f772c35dd3e6aded1c18e5b7f3803aad50f63e631f39c2189 AS ruby3.4-arm64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby4.0:1.176.0@sha256:45f3767ffb29b35ccfee24df0e4950f8494c3db9b203fbf29c640f029c16d210 AS ruby4.0-amd64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby4.0:1.176.0@sha256:45f3767ffb29b35ccfee24df0e4950f8494c3db9b203fbf29c640f029c16d210 AS ruby4.0-arm64
COPY --from=language Gemfile /build/
COPY Gemfile Gemfile.lock install-gems.sh /build/distros/otel/
RUN /build/distros/otel/install-gems.sh

FROM public.ecr.aws/sam/build-ruby3.3:1.176.0@sha256:4b8e180b39520a2f69b66528d3e0c346bcba31482b8ebd86fc4a3e110ddc24d6 AS builder
WORKDIR /build
COPY --from=ruby3.3-amd64 /gems/ruby/ amd64/
COPY --from=ruby3.4-amd64 /gems/ruby/ amd64/
COPY --from=ruby4.0-amd64 /gems/ruby/ amd64/
COPY --from=ruby3.3-arm64 /gems/ruby/ arm64/
COPY --from=ruby3.4-arm64 /gems/ruby/ arm64/
COPY --from=ruby4.0-arm64 /gems/ruby/ arm64/

RUN if diff -rq amd64 arm64 2>&1 | grep -v '^Only in '; then \
      echo "ERROR: amd64 and arm64 gem trees clash on the paths above" >&2; exit 1; \
    fi

RUN mkdir -p ruby/gems \
    && cp -a amd64/. ruby/gems/ \
    && cp -a arm64/. ruby/gems/

COPY layer/otel-handler ./
COPY lib/wrapper.rb ./
RUN zip -qr opentelemetry-ruby-layer.zip ruby/ otel-handler wrapper.rb


FROM scratch AS export
COPY --from=builder /build/opentelemetry-ruby-layer.zip /opentelemetry-ruby-layer.zip

FROM builder

CMD ["cp", "/build/opentelemetry-ruby-layer.zip", "/out/opentelemetry-ruby-layer.zip"]
