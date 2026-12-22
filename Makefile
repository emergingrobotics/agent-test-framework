# agentbench: run coding agents head to head in botbrig containers.
MATRIX ?= matrices/foundation.json
ARGS   ?=

.PHONY: help build test vet selftest selftest-local smoke smoke-sub run report clean

help: ## list targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-15s %s\n", $$1, $$2}'

build: ## build bin/agentbench
	go build -o bin/agentbench ./cmd/agentbench

vet: ## go vet the harness
	go vet ./...

test: vet ## unit-test the harness
	go test -race -count=1 ./...

selftest: build ## prove every oracle in botbrig scorer containers (reference passes, seed fails)
	./bin/agentbench selftest $(ARGS)

selftest-local: build ## same, scored on the host with go and cargo (fast)
	./bin/agentbench selftest --local $(ARGS)

smoke: build ## one trial per agent on two easy cases (needs ANTHROPIC_API_KEY)
	./bin/agentbench run -m matrices/smoke.json $(ARGS)

smoke-sub: build ## Claude Code on your subscription, two easy cases (needs CLAUDE_CODE_OAUTH_TOKEN)
	./bin/agentbench run -m matrices/subscription.json --cases skills-canary,go-pi --trials 1 $(ARGS)

run: build ## run MATRIX (default matrices/foundation.json); pass ARGS="--id name -j 3"
	./bin/agentbench run -m $(MATRIX) $(ARGS)

report: build ## compare run folders: make report RUNS="runs/a runs/b"
	./bin/agentbench report $(RUNS)

clean: ## remove the binary (run folders are kept)
	rm -rf bin
