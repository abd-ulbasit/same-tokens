# Everything large goes under .cache/ (git ignores it).
export UV_CACHE_DIR := $(CURDIR)/.cache/uv
export UV_PROJECT_ENVIRONMENT := $(CURDIR)/.cache/venv
export UV_PYTHON_INSTALL_DIR := $(CURDIR)/.cache/python
export UV_PYTHON_PREFERENCE := only-managed

UV := uv run --project reference --locked
TOOL := $(UV) --only-group check

.PHONY: help check check-go mutants check-shell check-python check-text check-tokens specs reference reference-write

help: ## list the targets
	@sed -n 's/^\([a-z-]*\):.*## \(.*\)/\1|\2/p' $(MAKEFILE_LIST) | awk -F'|' '{printf "%-16s %s\n", $$1, $$2}'

check: check-go check-shell check-python check-text check-tokens ## all the cheap checks (no model, no cluster)

check-go: ## format, vet, race and coverage of the Go code, and that these checks can fail
	scripts/check-go.sh
	scripts/check-go-test.sh

mutants: ## change the judging code one place at a time; a test must fail each time
	scripts/mutants.sh

check-shell: ## shellcheck every shell script
	$(TOOL) shellcheck $$(git ls-files --cached --others --exclude-standard "*.sh")

check-python: ## format and lint the Python file
	$(TOOL) ruff format --no-cache --check reference
	$(TOOL) ruff check --no-cache reference

check-text: ## no em dash, home path, email address or token in text files
	scripts/check-text.sh

check-tokens: ## reference/tokens.json is well formed
	$(TOOL) python reference/reference.py form

specs: ## check the model in specs/ (needs Java and Node)
	specs/check.sh

reference: ## answer the 16 questions again and compare with reference/tokens.json
	$(UV) python reference/reference.py compare

reference-write: ## on purpose only: replace reference/tokens.json
	$(UV) python reference/reference.py write
