DIST ?= dist/bin
LDFLAGS := -ldflags '-s -w'
SLIM_TAGS := -tags qjs_only

.PHONY: all clean slim linux-x64 linux-arm64 darwin-x64 darwin-arm64 win32-x64 win32-arm64 \
	slim-linux-x64 slim-linux-arm64 slim-darwin-x64 slim-darwin-arm64 slim-win32-x64 slim-win32-arm64

all: linux-x64 linux-arm64 darwin-x64 darwin-arm64 win32-x64 win32-arm64

# Slim builds embed only the qjs engine (no Javy WASM artifacts) for the
# smallest binary; --engine=javy and the bytecode API return an error.
slim: slim-linux-x64 slim-linux-arm64 slim-darwin-x64 slim-darwin-arm64 slim-win32-x64 slim-win32-arm64

clean:
	rm -rf $(DIST)

define BUILD
	CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build $(LDFLAGS) -o $(DIST)/lit-ssr-$(3) ./cmd/lit-ssr
endef

define BUILD_SLIM
	CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build $(LDFLAGS) $(SLIM_TAGS) -o $(DIST)/lit-ssr-slim-$(3) ./cmd/lit-ssr
endef

linux-x64:
	$(call BUILD,linux,amd64,linux-x64)

linux-arm64:
	$(call BUILD,linux,arm64,linux-arm64)

darwin-x64:
	$(call BUILD,darwin,amd64,darwin-x64)

darwin-arm64:
	$(call BUILD,darwin,arm64,darwin-arm64)

win32-x64:
	$(call BUILD,windows,amd64,win32-x64.exe)

win32-arm64:
	$(call BUILD,windows,arm64,win32-arm64.exe)

slim-linux-x64:
	$(call BUILD_SLIM,linux,amd64,linux-x64)

slim-linux-arm64:
	$(call BUILD_SLIM,linux,arm64,linux-arm64)

slim-darwin-x64:
	$(call BUILD_SLIM,darwin,amd64,darwin-x64)

slim-darwin-arm64:
	$(call BUILD_SLIM,darwin,arm64,darwin-arm64)

slim-win32-x64:
	$(call BUILD_SLIM,windows,amd64,win32-x64.exe)

slim-win32-arm64:
	$(call BUILD_SLIM,windows,arm64,win32-arm64.exe)
