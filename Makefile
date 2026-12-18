GO ?= go
GOLANGCI_LINT ?= $(GO) tool -modfile=internal/tools/go.mod golangci-lint

.PHONY: lint lint-fix check-mod go-mod-tidy test test-coverage check-clean-work

lint lint-fix: go-mod-tidy
	$(GOLANGCI_LINT) config verify
	$(GOLANGCI_LINT) run $(LINT_FLAGS) $(ARGS)

lint-fix: LINT_FLAGS := --fix

check-mod:
	$(GO) mod tidy -diff

go-mod-tidy:
	$(GO) mod tidy
	$(GO) -C internal/tools mod tidy

test test-coverage:
	$(GO) test -race $(TEST_FLAGS) ./...

test-coverage: TEST_FLAGS := -covermode=atomic -coverprofile=coverage.out

check-clean-work:
	@status="$$(git status --porcelain --untracked-files=normal)" || exit $$?; \
	if test -n "$$status"; then \
		printf '%s\n' 'Working tree contains changes.' "$$status"; \
		exit 1; \
	fi
