GO ?= go
GOLANGCI_LINT ?= $(GO) tool -modfile="$(CURDIR)/internal/tools/go.mod" golangci-lint

ALL_GO_MOD_DIRS := $(shell find . \
	\( -path '*/.*' -o -name vendor -o -name testdata \) -prune -o \
	-type f -name go.mod -exec dirname {} \; | sort)

.PHONY: lint lint-fix lint-config check-mod go-mod-tidy test test-coverage check-clean-work

lint lint-fix: $(ALL_GO_MOD_DIRS:%=lint/%)
lint-fix: LINT_FLAGS := --fix

lint/%: lint-config
	cd "$*" && $(GOLANGCI_LINT) run --allow-serial-runners $(LINT_FLAGS) $(if $(filter .,$*),$(ARGS))

lint-config: go-mod-tidy
	$(GOLANGCI_LINT) config verify

check-mod: TIDY_FLAGS := -diff
check-mod go-mod-tidy: $(ALL_GO_MOD_DIRS:%=tidy/%)

tidy/%:
	$(GO) -C "$*" mod tidy $(TIDY_FLAGS)

test test-coverage:
	$(GO) test -race $(TEST_FLAGS) ./...

test-coverage: TEST_FLAGS := -covermode=atomic -coverprofile=coverage.out

check-clean-work:
	@status="$$(git status --porcelain --untracked-files=normal)" || exit $$?; \
	if test -n "$$status"; then \
		printf '%s\n' 'Working tree contains changes.' "$$status"; \
		exit 1; \
	fi
