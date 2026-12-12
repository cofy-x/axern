# Used by the shared API and node-internal generators and their build image.
PROTO_TOOLS_ROOT ?= $(abspath $(dir $(lastword $(MAKEFILE_LIST))))/bin
BIN_DIR := $(PROTO_TOOLS_ROOT)/$(shell go env GOOS)-$(shell go env GOARCH)

BUF_VERSION ?= v1.55.1
PROTOC_GEN_GO_VERSION ?= v1.36.3
PROTOC_GEN_GO_GRPC_VERSION ?= v1.3.0
GO_FIX_ACRONYM_VERSION ?= v0.3.0

BUF := $(BIN_DIR)/buf@$(BUF_VERSION)/buf
PROTOC_GEN_GO := $(BIN_DIR)/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)/protoc-gen-go
PROTOC_GEN_GO_GRPC := $(BIN_DIR)/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)/protoc-gen-go-grpc
GO_FIX_ACRONYM := $(BIN_DIR)/go-fix-acronym@$(GO_FIX_ACRONYM_VERSION)/go-fix-acronym

$(BUF):
	GOBIN="$(@D)" go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)

$(PROTOC_GEN_GO):
	GOBIN="$(@D)" go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)

$(PROTOC_GEN_GO_GRPC):
	GOBIN="$(@D)" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

$(GO_FIX_ACRONYM):
	GOBIN="$(@D)" go install github.com/containerd/protobuild/cmd/go-fix-acronym@$(GO_FIX_ACRONYM_VERSION)
