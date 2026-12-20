VERSION ?= 0.6.0
GO ?= go
DIST ?= dist
GARDOP_REPO ?= https://github.com/e14tech/gardop.git
GARDOP_REF ?= v0.4.0
GARDOP_SRC ?=
HAMMAIL_LDFLAGS := -X github.com/e14tech/hammail/internal/version.buildVersion=$(VERSION)

ifeq ($(OS),Windows_NT)
HAMMAIL_BIN := hammail.exe
GARDOP_BIN := gardop.exe
EXE_LDFLAGS := -H windowsgui
else
HAMMAIL_BIN := hammail
GARDOP_BIN := gardop
EXE_LDFLAGS :=
endif

.PHONY: all hammail gardop bundle test clean

all: hammail gardop

hammail:
	mkdir -p $(DIST)
	$(GO) build -ldflags "$(HAMMAIL_LDFLAGS) $(EXE_LDFLAGS)" -o $(DIST)/$(HAMMAIL_BIN) ./cmd/hammail

gardop:
	mkdir -p $(DIST)
	@src="$(GARDOP_SRC)"; \
	if [ -z "$$src" ] && [ -d ../gardop ]; then src="../gardop"; fi; \
	if [ -z "$$src" ]; then \
		mkdir -p .deps; \
		if [ ! -d .deps/gardop ]; then git clone --depth 1 --branch $(GARDOP_REF) $(GARDOP_REPO) .deps/gardop; fi; \
		src=".deps/gardop"; \
	fi; \
	$(GO) build -C $$src -o $(abspath $(DIST)/$(GARDOP_BIN)) ./cmd/gardop

bundle: hammail gardop
	tar -C $(DIST) -czf hammail-$(VERSION)-companion.tar.gz $(HAMMAIL_BIN) $(GARDOP_BIN)
	@echo "wrote hammail-$(VERSION)-companion.tar.gz with companion $(GARDOP_BIN)"

test:
	$(GO) test ./internal/audio/... ./internal/config/... ./internal/mailstore/... ./internal/session/... ./internal/rig/... ./internal/rmslist/... ./internal/prop/... ./internal/ionlink/... ./internal/tnc/... ./internal/telemetry/... ./internal/version/...

clean:
	rm -rf $(DIST) .deps hammail-$(VERSION)-companion.tar.gz
