FROM golang:1.27.4

ENV DEBIAN_FRONTEND=noninteractive \
    PROTO_TOOLS_ROOT=/opt/axern-proto/bin \
    GOPATH=/tmp/gopath \
    GOCACHE=/tmp/gocache \
    GOMODCACHE=/tmp/gomodcache \
    PATH=/tmp/gopath/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

RUN apt-get -o Acquire::Retries=0 -o Acquire::http::Timeout=30 update && \
    apt-get -o Acquire::Retries=0 -o Acquire::http::Timeout=30 upgrade -y --no-install-recommends && \
    apt-get -o Acquire::Retries=0 -o Acquire::http::Timeout=30 install -y --no-install-recommends \
    protobuf-compiler libprotobuf-dev \
    && rm -rf /var/lib/apt/lists/*

COPY sdk/proto/Makefile sdk/proto/tools.mk /opt/axern-proto/
ARG BUF_VERSION
ARG PROTOC_GEN_GO_VERSION
ARG PROTOC_GEN_GO_GRPC_VERSION
ARG GO_FIX_ACRONYM_VERSION

RUN make -C /opt/axern-proto tools && go clean -cache -modcache

WORKDIR /workspace
