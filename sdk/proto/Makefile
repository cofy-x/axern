.DEFAULT_GOAL := tools
include tools.mk

.PHONY: tools lint breaking generate-go clean

tools: $(BUF) $(PROTOC_GEN_GO) $(PROTOC_GEN_GO_GRPC) $(GO_FIX_ACRONYM)

lint: tools
	$(BUF) lint

breaking: tools
	@set -e; \
	tmp_dir=$$(mktemp -d); \
	trap 'rm -rf "$$tmp_dir"' EXIT; \
	if [ -n "$${BREAKING_AGAINST:-}" ]; then \
		$(BUF) breaking . --against "$${BREAKING_AGAINST}"; \
	elif git -C "$(CURDIR)/../.." cat-file -e HEAD:sdk/proto/buf.yaml 2>/dev/null; then \
		git -C "$(CURDIR)/../.." archive --format=tar HEAD sdk/proto | tar -xf - -C "$$tmp_dir"; \
		$(BUF) breaking . --against "$$tmp_dir/sdk/proto"; \
	else \
		$(BUF) breaking . --against .; \
	fi

generate-go: tools
	PATH="$(dir $(PROTOC_GEN_GO)):$(dir $(PROTOC_GEN_GO_GRPC)):$$PATH" $(BUF) generate --template buf.gen.yaml --exclude-path axern/private
	PATH="$(dir $(PROTOC_GEN_GO)):$(dir $(PROTOC_GEN_GO_GRPC)):$$PATH" $(BUF) generate --template buf.gen.private.yaml --path axern/private
	$(GO_FIX_ACRONYM) -w -a '(Id|Io|Uuid|Os)$$' $$(find ../go/gen/axern -name '*.pb.go')
	$(GO_FIX_ACRONYM) -w -a '(Id|Io|Uuid|Os)$$' $$(find ../../internal/proto/gen/axern -name '*.pb.go')

clean:
	rm -rf "$(BIN_DIR)"
