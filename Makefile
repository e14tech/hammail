VERSION ?= 0.6.2
GO ?= go
DIST ?= dist
GARDOP_REPO ?= https://github.com/e14tech/gardop.git
GARDOP_REF ?= b70368cee5ed66edf10302acb961d4f0062f87e2b742d456a8151c5f85eaa6f5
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

# Resolve the gardop source tree: GARDOP_SRC, then a sibling checkout, then
# a shallow clone of GARDOP_REF into .deps/gardop.
define resolve_gardop_src
src="$(GARDOP_SRC)"; \
if [ -z "$$src" ] && [ -d ../gardop ]; then src="../gardop"; fi; \
	if [ -z "$$src" ]; then \
	mkdir -p .deps; \
	if [ ! -d .deps/gardop ]; then \
		git clone --filter=blob:none --no-checkout $(GARDOP_REPO) .deps/gardop; \
		git -C .deps/gardop fetch --depth 1 origin $(GARDOP_REF); \
		git -C .deps/gardop checkout --detach FETCH_HEAD; \
	fi; \
	src=".deps/gardop"; \
fi
endef

gardop:
	mkdir -p $(DIST)
	@$(resolve_gardop_src); \
	$(GO) build -C $$src -o $(abspath $(DIST)/$(GARDOP_BIN)) ./cmd/gardop

bundle: hammail gardop
	@set -e; \
	src="$(GARDOP_SRC)"; \
	from_tree=0; \
	if [ -z "$$src" ] && [ -d ../gardop ]; then src="../gardop"; from_tree=1; fi; \
	if [ -n "$(GARDOP_SRC)" ]; then from_tree=1; fi; \
	if [ -z "$$src" ]; then \
		mkdir -p .deps; \
		if [ ! -d .deps/gardop ]; then \
			git clone --filter=blob:none --no-checkout $(GARDOP_REPO) .deps/gardop; \
			git -C .deps/gardop fetch --depth 1 origin $(GARDOP_REF); \
			git -C .deps/gardop checkout --detach FETCH_HEAD; \
		fi; \
		src=".deps/gardop"; \
	fi; \
	if [ ! -f "$$src/LICENSE" ]; then echo "gardop LICENSE not found in $$src" >&2; exit 1; fi; \
	if [ ! -f "$$src/THIRD_PARTY_LICENSES" ]; then echo "gardop THIRD_PARTY_LICENSES not found in $$src" >&2; exit 1; fi; \
	if ! cmp -s "$$src/LICENSE" LICENSE.gardop; then echo "gardop LICENSE in $$src does not match LICENSE.gardop" >&2; exit 1; fi; \
	if ! cmp -s "$$src/THIRD_PARTY_LICENSES" THIRD_PARTY_LICENSES.gardop; then \
		if [ "$$from_tree" -eq 1 ]; then \
			echo "warning: gardop THIRD_PARTY_LICENSES in $$src differs from THIRD_PARTY_LICENSES.gardop; shipping the source-tree file" >&2; \
		else \
			echo "gardop THIRD_PARTY_LICENSES in $$src does not match THIRD_PARTY_LICENSES.gardop" >&2; exit 1; \
		fi; \
	fi; \
	cp LICENSE THIRD_PARTY_LICENSES $(DIST)/ || { echo "failed to copy HamMail license files" >&2; exit 1; }; \
	cp LICENSE.gardop $(DIST)/LICENSE.gardop || { echo "failed to copy LICENSE.gardop" >&2; exit 1; }; \
	cp "$$src/THIRD_PARTY_LICENSES" $(DIST)/THIRD_PARTY_LICENSES.gardop || { echo "failed to copy gardop THIRD_PARTY_LICENSES" >&2; exit 1; }; \
	tar -C $(DIST) -czf hammail-$(VERSION)-companion.tar.gz $(HAMMAIL_BIN) $(GARDOP_BIN) LICENSE THIRD_PARTY_LICENSES LICENSE.gardop THIRD_PARTY_LICENSES.gardop || { echo "failed to write companion archive" >&2; exit 1; }; \
	echo "wrote hammail-$(VERSION)-companion.tar.gz with companion $(GARDOP_BIN)"

test:
	$(GO) test ./internal/audio/... ./internal/config/... ./internal/licenses/... ./internal/mailstore/... ./internal/session/... ./internal/rig/... ./internal/rmslist/... ./internal/prop/... ./internal/ionlink/... ./internal/tnc/... ./internal/telemetry/... ./internal/version/...

clean:
	rm -rf $(DIST) .deps hammail-$(VERSION)-companion.tar.gz
