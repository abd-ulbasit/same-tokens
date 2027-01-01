# Everything large goes under .cache/ (git ignores it).
export UV_CACHE_DIR := $(CURDIR)/.cache/uv
export UV_PROJECT_ENVIRONMENT := $(CURDIR)/.cache/venv
export UV_PYTHON_INSTALL_DIR := $(CURDIR)/.cache/python
export UV_PYTHON_PREFERENCE := only-managed

UV := uv run --project reference --locked
TOOL := $(UV) --only-group check

.PHONY: help check check-go check-joined mutants check-shell check-before check-python check-text check-tokens specs specs-write reference reference-write gate

help: ## list the targets
	@sed -n 's/^\([a-z-]*\):.*## \(.*\)/\1|\2/p' $(MAKEFILE_LIST) | awk -F'|' '{printf "%-16s %s\n", $$1, $$2}'

check: check-code check-plants check-kills ## all the cheap checks (no model, no cluster)

.PHONY: check-code
check-code: check-go check-joined check-size check-shell check-before check-yml check-tables check-engine check-python check-text check-tokens gate ## make check without the planted mistakes: GitHub runs the two side by side

check-go: ## format, vet, race and coverage of the Go code
	scripts/check-go.sh

check-joined: ## the compiler joined no multiplication and addition in the engine, and the check can fail
	scripts/check-joined-test.sh
	scripts/check-joined.sh

.PHONY: check-size
check-size: ## the engine has at most 3,000 lines, and the count can fail
	scripts/check-size-test.sh
	scripts/check-size.sh

# A part, as GitHub runs them, does not test the checks themselves: its job "code" does that once.
mutants: ## show the Go checks can fail; then mutate the judging code, where a test must fail each time (PACKAGE=folder for one, PART=K/N for a part of it)
	$(if $(PART),,scripts/check-go-test.sh)
	scripts/mutants.sh $(PACKAGE) $(PART)

.PHONY: check-plants
check-plants: ## every mistake planted by plants/*.txt is still caught, and scripts/plant.sh can fail (PLANTS_PART=K/N for a part)
	$(if $(PLANTS_PART),,scripts/plant-test.sh)
	scripts/plant.sh

.PHONY: check-yml
check-yml: ## the jobs of check.yml that decide what is green are as scripts/check-yml-test.sh has them
	scripts/check-yml-test.sh

.PHONY: check-kills
check-kills: check-yml ## kills of processes with the tiny model: the right version passes, each wrong one fails, and the script can fail
	scripts/kills-test.sh
	scripts/kills.sh processes

check-shell: ## shellcheck every shell script, and none may end with 0 when it stops half way
	$(TOOL) shellcheck $$(git ls-files --cached --others --exclude-standard "*.sh")
	scripts/check-ends.sh

check-before: ## what lets main skip the long jobs says yes only for a tree that passed them (no network)
	scripts/already-checked-test.sh

check-tables: ## scripts/llama-tables.sh removes old files first and keeps its exit codes (no model)
	scripts/llama-tables-test.sh

check-engine: ## engine.sh, together.sh and the scripts of milestone 5's tables pass only what counts; no speed run is replaced (no download)
	scripts/engine-test.sh
	scripts/engine-speed-test.sh
	scripts/together-test.sh
	scripts/engine-tables-test.sh
	scripts/vllm-table-test.sh

check-python: ## format and lint the Python file
	$(TOOL) ruff format --no-cache --check reference
	$(TOOL) ruff check --no-cache reference

check-text: ## no em dash, home path, email address or token in text files
	scripts/check-text.sh

check-tokens: ## reference/tokens.json and the files in questions/ are well formed
	$(TOOL) python reference/reference.py form

# A folder that is not there fails: the evidence is all three, those from the
# runner and of the larger model too. Every check runs, so one call shows all.
gate: ## are the results complete, and the ones that milestones 1 and 5 ask for
	@failed=0; \
	go run ./cmd/gate milestone-1 results/mac || failed=1; \
	go run ./cmd/gate evidence results/runner || failed=1; \
	go run ./cmd/gate evidence results/larger || failed=1; \
	go run ./cmd/gate tables results || failed=1; \
	go run ./cmd/gate milestone-5 results || failed=1; \
	go run ./cmd/gate vllm results/vllm || failed=1; \
	exit $$failed

specs: ## check the models in specs/ and their maps (needs Java and Node)
	specs/check.sh

specs-write: ## on purpose only: replace the maps in specs/ after a change of a model
	specs/check.sh --write-map

reference: ## check the files in questions/ with the tokenizer, answer 16 questions again, compare with the committed tokens and layer values
	$(UV) python reference/reference.py compare

reference-write: ## on purpose only: replace reference/tokens.json, values.json, sampled.json and tiny/ (not the weights)
	$(UV) python reference/reference.py write

# Our engine with the real model: scripts/engine.sh and scripts/together.sh.
.PHONY: check-engine engine engine-speed together

engine: ## our engine answers the 16 questions two ways, the judge, then the kept fingerprints (needs make reference)
	scripts/engine.sh check

engine-speed: ## three more speed runs, kept for good, then the PRD's rule; leave the machine alone
	scripts/engine.sh speed

.PHONY: kills
kills: ## 100 kills of Pods in kind, then 10 with each wrong version (needs Docker, kind, kubectl and make reference)
	scripts/kills.sh pods

together: ## 32 questions alone, then 8 at once, and on the fast path that must be caught (needs make reference)
	scripts/together.sh

# The results of milestone 5 for our engine. Each removes the files it makes before it starts: see the script.
.PHONY: engine-tables engine-price

engine-tables: ## our engine's two tables, safe and fast, in results/engine-mac or engine-runner (needs make reference)
	scripts/engine-tables.sh tables

engine-price: ## the price of the safe path, sixteen rounds; leave the machine alone (needs make reference)
	scripts/engine-tables.sh price

# The second server: vLLM's two tables. The second is asked for also when the first is refused.
.PHONY: second-server

second-server: ## vLLM's two tables, on Linux, amd64, about two hours each; a table that is there is not made again
	@first=0 second=0; scripts/vllm-table.sh float32 || first=$$?; [ $$first -le 1 ] || exit $$first; \
	scripts/vllm-table.sh auto || second=$$?; exit $$((second > first ? second : first))

# The real runs. Each removes the files it makes before it starts: see the script.
.PHONY: check-tables models tables speed larger

models: ## fetch llama.cpp and the two model files into .cache, about 2 GB with Python
	scripts/get-llama.sh

tables: ## make the four tables with llama.cpp, in results/mac or results/runner (needs make models)
	scripts/llama-tables.sh tables

speed: ## measure the price of one token per step; run nothing else (needs make models)
	scripts/llama-tables.sh speed

larger: ## fetch SmolLM2-1.7B (3.4 GB) and make its table in results/larger, about 30 minutes on the runner
	scripts/get-llama.sh larger
	scripts/llama-tables.sh larger
