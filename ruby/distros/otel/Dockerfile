# Builds one layer with gems for each Ruby version on both x86_64 and arm64.

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby3.3:1.175.0@sha256:0756aa2a9b27c3019f39cb53366526e4befc6e4935c6a7b2b1118c9f63ad58c0 AS ruby3.3-amd64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby3.3:1.175.0@sha256:0756aa2a9b27c3019f39cb53366526e4befc6e4935c6a7b2b1118c9f63ad58c0 AS ruby3.3-arm64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby3.4:1.175.0@sha256:c0ec5266b38f2beb30d9e79203b1806897a354b14332356a86d848be3d96576a AS ruby3.4-amd64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby3.4:1.175.0@sha256:c0ec5266b38f2beb30d9e79203b1806897a354b14332356a86d848be3d96576a AS ruby3.4-arm64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM --platform=linux/amd64 public.ecr.aws/sam/build-ruby4.0:1.175.0@sha256:b4f816dd39cc168a7e7fba1ef93333d1f47a571a06b0107b7891891081fce5e8 AS ruby4.0-amd64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM --platform=linux/arm64 public.ecr.aws/sam/build-ruby4.0:1.175.0@sha256:b4f816dd39cc168a7e7fba1ef93333d1f47a571a06b0107b7891891081fce5e8 AS ruby4.0-arm64
COPY Gemfile Gemfile.lock install-gems.sh /build/
RUN /build/install-gems.sh

FROM public.ecr.aws/sam/build-ruby3.3:1.175.0@sha256:0756aa2a9b27c3019f39cb53366526e4befc6e4935c6a7b2b1118c9f63ad58c0 AS builder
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
