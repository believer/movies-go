# Build the application
all: build

# make build and make dev run the templ version go.mod pins, as make check
# does, so after a templ bump they regenerate the files with the new version
build:
	@$(TEMPL) generate
	@go build -o main main.go

PORT ?= 8080
PROXY_PORT ?= 7331

# Override PORT and PROXY_PORT to run beside another checkout, e.g.
# make dev PORT=8099 PROXY_PORT=7399. A change to any watched file restarts
# --cmd, which rebuilds the embedded stylesheet and works out its hash again.
# A worktree has no .env: run make worktree-env first.
# make check (and so make verify) regenerates the templ files outside watch
# mode, which leaves a running make dev failing every render: restart it.
# Like make build, it runs the templ version go.mod pins.
dev:
	@PORT=$(PORT) $(TEMPL) generate --watch \
		--open-browser=false \
		--proxy=http://localhost:$(PORT) \
		--proxyport=$(PROXY_PORT) \
		--watch-pattern='.+\.(css|go|sql|templ)$$' \
		--ignore-pattern='playwright-report' \
		--cmd='go run .'

# The main checkout, the first in git worktree list
MAIN_CHECKOUT = $(shell git worktree list --porcelain | sed -n '1s/^worktree //p')

# Copy .env and .env.local from the main checkout, then point DATABASE_URL at
# postgres_local's movies: .env's is production, and .env.local's wins
.PHONY: worktree-env
worktree-env:
	@test "$(MAIN_CHECKOUT)" != "$(CURDIR)" || { echo "❌ Run it in a worktree: the main checkout has its own .env"; exit 1; }
	@cp "$(MAIN_CHECKOUT)/.env" .env
	@cp "$(MAIN_CHECKOUT)/.env.local" .env.local 2>/dev/null || true
	@printf '\nDATABASE_URL=postgres://admin:password@localhost:5432/movies?sslmode=disable\n' >> .env.local
	@echo "\033[0;32m(✓)\033[0;37m Copied .env, with DATABASE_URL on postgres_local's movies"

# Remove clean worktrees whose remote branches were deleted on merge, delete
# their local branches, and drop their movies_test_* databases when
# postgres_test is running. Never touches the main checkout or the current one.
.PHONY: worktree-prune
worktree-prune:
	@git fetch --prune -q
	@has_pg=0; $(PSQL) -d postgres -c 'SELECT 1' >/dev/null 2>&1 && has_pg=1 || true; \
	(git worktree list --porcelain; printf '\n') | { \
		removed=0; \
		wt=""; branch=""; \
		prune_one() { \
			[ -n "$$wt" ] && [ -n "$$branch" ] || return 0; \
			[ "$$wt" != "$(MAIN_CHECKOUT)" ] && [ "$$wt" != "$(CURDIR)" ] || return 0; \
			track=$$(git for-each-ref --format='%(upstream:track)' "refs/heads/$$branch"); \
			[ "$$track" = "[gone]" ] || return 0; \
			if [ -n "$$(git -C "$$wt" status --porcelain 2>/dev/null)" ]; then \
				echo "Skipped dirty worktree $$wt ($$branch)"; \
				return 0; \
			fi; \
			if git worktree remove "$$wt" && git branch -D "$$branch" >/dev/null; then \
				echo "Removed $$wt ($$branch)"; \
				removed=$$((removed + 1)); \
				if [ "$$has_pg" = 1 ]; then \
					slug=$$(printf '%s' "$$(basename "$$wt")" | tr 'A-Z' 'a-z' | tr -c 'a-z0-9' '_' | cut -c1-30)_$$(printf '%s' "$$wt" | shasum | cut -c1-6); \
					$(PSQL) -d postgres -q -c "SET client_min_messages = warning" -c "DROP DATABASE IF EXISTS movies_test_$$slug WITH (FORCE)" </dev/null; \
				fi; \
			fi; \
		}; \
		while IFS= read -r line; do \
			case "$$line" in \
				"worktree "*) wt=$${line#worktree }; branch="" ;; \
				"branch refs/heads/"*) branch=$${line#branch refs/heads/} ;; \
				"") prune_one; wt=""; branch="" ;; \
			esac; \
		done; \
		git worktree prune; \
		echo "\033[0;32m(✓)\033[0;37m Pruned $$removed merged worktree(s)"; \
	}

# Runs psql in the postgres_test container. Override it to reach another
# server, e.g. make e2e-db PSQL="psql -h localhost -U admin", and the
# container isn't started.
PSQL ?= docker exec -i postgres_test psql -U admin

# Start postgres_test, unless PSQL points elsewhere
test-postgres:
	$(if $(filter file,$(origin PSQL)),@docker-compose up -d --wait postgres_test)

# Each checkout gets test and bench databases of its own, named after its
# directory plus a hash of its path, e.g. movies_test_movies_api_3f9a1c, so
# checkouts run make test and make bench side by side. make worktree-prune
# drops removed worktrees' test databases.
CHECKOUT := $(shell printf '%s' '$(notdir $(CURDIR))' | tr 'A-Z' 'a-z' | tr -c 'a-z0-9' '_' | cut -c1-30)_$(shell printf '%s' '$(CURDIR)' | shasum | cut -c1-6)
CHECKOUT_TEST_DB := movies_test_$(CHECKOUT)
TEST_DB ?= $(CHECKOUT_TEST_DB)

# Rebuild TEST_DB from this checkout's db/schema.sql, so a branch that
# changes the schema tests against it
test-db: test-postgres
	@PSQL="$(PSQL)" SCHEMA=db/schema.sql DB=$(TEST_DB) ./db/rebuild.sh

TEST_DATABASE_URL ?= postgres://admin:password@localhost:5433/$(TEST_DB)?sslmode=disable
PKG ?= ./...

# Packages share the checkout's test database, so run them one at a time.
# Narrow with PKG and RUN, e.g. make test PKG=./db RUN=TestGetBestOfTheYear.
# GOFLAGS=-v make test ... lists each test, to tell passed from skipped.
# Pointing TEST_DATABASE_URL at another server needs PSQL pointed there too,
# and TEST_DB set to the database in the URL. -count=1 skips go test's cache,
# which can't tell that test-db rebuilt the database.
test: test-db
	@TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -count=1 -p 1 $(if $(RUN),-run '$(RUN)') $(PKG)

# Benchmarks run on a copy of the production backup in postgres_local, so
# they need make db-up once. See docs/agents/performance.md.
BENCH_DB ?= movies_bench_$(CHECKOUT)
BENCH_DATABASE_URL ?= postgres://admin:password@localhost:5432/$(BENCH_DB)?sslmode=disable
LOCAL_PSQL := docker exec -i postgres_local psql -U admin -v ON_ERROR_STOP=1 -q

# Copy movies into BENCH_DB, migrate it with this checkout's migrations and
# VACUUM ANALYZE it, so the planner has statistics. pg_dump reads a snapshot
# while make dev or other clients have movies open, which CREATE DATABASE
# ... TEMPLATE movies can't.
bench-db:
	@$(LOCAL_PSQL) -d postgres -c 'SET client_min_messages = warning' -c 'DROP DATABASE IF EXISTS $(BENCH_DB) WITH (FORCE)' -c 'CREATE DATABASE $(BENCH_DB)'
	@docker exec postgres_local pg_dump -U admin movies | $(LOCAL_PSQL) -d $(BENCH_DB) > /dev/null
	@DATABASE_URL="$(BENCH_DATABASE_URL)" go run ./cmd/migrate
	@$(LOCAL_PSQL) -d $(BENCH_DB) -c 'VACUUM ANALYZE'
	@echo "\033[0;32m(✓)\033[0;37m Built $(BENCH_DB)"

BENCH ?= .
BENCH_COUNT ?= 10
# The slowest queries take under 100ms, so a quarter second still times a
# few calls, and all benchmarks run ten times in three to four minutes
BENCH_TIME ?= 0.25s

# Run the benchmarks in db/ against BENCH_DB, built by make bench-db. Narrow
# with BENCH, e.g. make bench BENCH=Stats/GetRatings, and compare two runs
# with benchstat: make bench > /tmp/new.txt. BENCH reaches go test as
# written: expanded, Stats/GetRatings$|Genre/ would lose its $| to make.
# Fails when BENCH times no benchmark, which go test passes.
bench:
	@out=$$(mktemp); \
		{ BENCH_DATABASE_URL="$(BENCH_DATABASE_URL)" go test ./db -run '^$$' -bench '$(value BENCH)' -benchmem -benchtime=$(BENCH_TIME) -count=$(BENCH_COUNT); echo $$? > $$out.status; } | tee $$out; \
		status=$$(cat $$out.status); \
		if [ "$$status" = 0 ] && ! grep -q '^Benchmark' $$out; then \
			echo "❌ BENCH='$(value BENCH)' timed no benchmark: check it against the case names in db/bench_test.go" >&2; \
			status=1; \
		fi; \
		rm -f $$out $$out.status; \
		exit $$status

# Each E2E server port gets a database of its own, so checkouts on different
# ports run E2E side by side. e2e/env.ts names it the same way.
E2E_PORT ?= 8090
E2E_DB = movies_e2e_$(E2E_PORT)

# Rebuild the E2E database from db/schema.sql and db/seed.sql
e2e-db: test-postgres
	@PSQL="$(PSQL)" SCHEMA=db/schema.sql SEED=db/seed.sql DB=$(E2E_DB) ./db/rebuild.sh
	@echo "\033[0;32m(✓)\033[0;37m Rebuilt $(E2E_DB)"

TEMPL := go run github.com/a-h/templ/cmd/templ@$(shell go list -m -f '{{.Version}}' github.com/a-h/templ)
TEMPL_SUMS = find . -name '*_templ.go' -not -path './node_modules/*' | sort | xargs shasum

# Pinned, and built with go.mod's Go: an installed mockery built with an older
# Go can't read this Go's export data
MOCKERY := go run github.com/vektra/mockery/v3@v3.9.1
MOCK_SUMS = find db/mocks -name '*.go' | sort | xargs shasum

# Pinned like mockery. Runs go vet with staticcheck, errcheck and the
# forbidigo rules in .golangci.yml.
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

# Pinned like mockery. Reports functions unreachable from main, the cmd/
# commands and the tests (-test), so helpers only tests call pass. It skips
# generated files: the *_templ.go files and db/mocks/.
DEADCODE := go run golang.org/x/tools/cmd/deadcode@v0.54.0

# Pinned like mockery. Fails on a known vulnerability that the code calls, in
# a module or in the standard library of go.mod's Go, and passes those it
# doesn't reach. It reads the Go vulnerability database, so it needs network.
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Biome from node_modules. CI runs a standalone binary, with BIOME=biome.
BIOME ?= pnpm exec biome

# Regenerate db/mocks/ from the interfaces in db/. Phony, since db/mocks/ exists.
.PHONY: mocks
mocks:
	@out=$$($(MOCKERY) 2>&1) || { echo "$$out"; exit 1; }

# Fast checks that need no database: generated templ files and mocks are fresh,
# go.mod is tidy, Go files are gofmt'd, golangci-lint and biome pass, deadcode
# finds no unreachable functions, govulncheck no vulnerability the code calls,
# and tests pass with database tests skipped
check:
	@before=$$($(TEMPL_SUMS)); \
		$(TEMPL) generate > /dev/null 2>&1; \
		if [ "$$before" != "$$($(TEMPL_SUMS))" ]; then \
			echo "❌ *_templ.go files were stale and have been regenerated, commit them"; \
			exit 1; \
		fi
	@before=$$($(MOCK_SUMS)); \
		$(MAKE) -s mocks || exit 1; \
		if [ "$$before" != "$$($(MOCK_SUMS))" ]; then \
			echo "❌ db/mocks/ was stale and has been regenerated with make mocks, commit it"; \
			exit 1; \
		fi
	@out=$$(go mod tidy -diff 2>&1) || { echo "❌ go.mod isn't tidy, run go mod tidy:"; echo "$$out"; exit 1; }
	@unformatted=$$(gofmt -l $$(git ls-files '*.go')); \
		if [ -n "$$unformatted" ]; then \
			echo "❌ Not gofmt'd, run gofmt -w on:"; \
			echo "$$unformatted"; \
			exit 1; \
		fi
	@out=$$($(GOLANGCI_LINT) run ./... 2>&1) || { echo "$$out"; exit 1; }
	@out=$$($(DEADCODE) -test ./... 2>&1) || { echo "$$out"; exit 1; }; \
		dead=$$(echo "$$out" | grep ': unreachable func: '); \
		if [ -n "$$dead" ]; then \
			echo "❌ Unreachable from main, the cmd/ commands and tests, delete it:"; \
			echo "$$dead"; \
			exit 1; \
		fi
	@out=$$($(GOVULNCHECK) ./... 2>&1) || { echo "$$out"; exit 1; }
	@out=$$(go test -short ./... 2>&1) || { echo "$$out"; exit 1; }
	@$(BIOME) check .
	@echo "\033[0;32m(✓)\033[0;37m Checks passed"

test-all: test e2e

# Read-only check that production pages render, run after each deploy.
# Override the site with SMOKE_URL, e.g. make smoke SMOKE_URL=http://localhost:8080.
# Phony because the spec lives in e2e/smoke/.
.PHONY: smoke
smoke:
	@pnpm exec playwright test -c playwright.smoke.config.ts

# Run a command from cmd on production, e.g.
# make prod-sync SYNC='sync-lists -dry-run -list imdb-top-250'. fly console
# runs it on a temporary Machine beside the database, from the deployed image
# and with the app's secrets, and destroys the Machine when it exits. The
# commands embed the files they sync, so run it once the merge's deploy has
# finished. Agents never run it.
PRIMARY_REGION = $(shell sed -n 's/^primary_region = "\(.*\)"/\1/p' fly.toml)

define newline


endef

# make runs each line of a recipe as a command of its own, so a line break in
# SYNC, as copying a wrapped line leaves, would split the command.
#
# fly console takes only the memory from fly.toml's [[vm]], not its size, and
# then rejects a Machine without a CPU kind, so the size is passed. A sync
# peaks under 25 MB.
.PHONY: prod-sync
prod-sync:
	$(if $(findstring $(newline),$(SYNC)),$(error ❌ SYNC has a line break: put the command on one line))
	@test -n "$(SYNC)" || { echo "❌ Name the command, e.g. make prod-sync SYNC='sync-lists -dry-run'"; exit 1; }
	@fly console --region $(PRIMARY_REGION) --vm-size shared-cpu-1x --command "/app/bin/$(SYNC)"

# Playwright starts its own server on port 8090 against movies_e2e_8090, with
# a TMDB stub on 8091, so this runs beside make dev. Playwright's global setup
# rebuilds the database, but the server starts before it, so the database is
# built here first. Pass PSQL to use another Postgres, as for e2e-db.
#
# A server already on the port fails the run; set E2E_REUSE=1 to reuse it.
# Override the port to run beside another checkout, e.g. make e2e E2E_PORT=8190.
# The TMDB stub follows on 8191 unless E2E_TMDB_PORT is set, and the run gets
# movies_e2e_8190, so the two don't share data.
e2e: e2e-db
	@pnpm exec playwright test

# The Docker image production runs, tagged per checkout. The release builds
# it on Fly with go.mod's Go, and so does this.
E2E_IMAGE ?= movies:e2e-$(CHECKOUT)

.PHONY: image
image:
	@docker build -q --build-arg GO_VERSION="$$(sed -n 's/^go //p' go.mod)" -t $(E2E_IMAGE) . > /dev/null
	@echo "\033[0;32m(✓)\033[0;37m Built $(E2E_IMAGE)"

# The Chromium E2E suite against the server in the image, rather than a go
# build, so the Dockerfile and what reaches the image are tested too. CI's
# Chromium job runs it this way. The container shares the host's network,
# which on macOS takes OrbStack or Docker Desktop's host networking. Pass
# E2E_PORT as for make e2e.
.PHONY: e2e-image
e2e-image: image e2e-db
	@E2E_IMAGE=$(E2E_IMAGE) pnpm exec playwright test --project=chromium

# PR screenshots of pages before (BASE) and after (this checkout), printed as a
# Markdown table, e.g. make shots SHOTS='/movie/the-dark-knight-2#Cast'.
# BASE= shoots only after, SCHEME=light the light color scheme instead of dark,
# and LOGIN=1 logged in as the seed's admin. Pass E2E_PORT as for make e2e.
BASE ?= origin/main
.PHONY: shots
shots:
	@SHOTS="$(SHOTS)" BASE="$(BASE)" SHOTS_SCHEME="$(SCHEME)" SHOTS_LOGIN="$(LOGIN)" E2E_PORT=$(E2E_PORT) ./e2e/shots/shots.sh

e2e-ui: e2e-db
	@pnpm exec playwright test --ui

# What a change needs before review: make check, make test and the Chromium
# E2E suite. Stops at the first failure and prints only its output. Pass
# E2E_PORT as for make e2e to run beside another checkout.
verify: check
	@out=$$($(MAKE) -s test 2>&1) || { echo "$$out"; exit 1; }
	@echo "\033[0;32m(✓)\033[0;37m Tests passed"
	@out=$$($(MAKE) -s e2e-db 2>&1) || { echo "$$out"; exit 1; }
	@out=$$(pnpm exec playwright test --project=chromium 2>&1) || { echo "$$out"; exit 1; }; \
		echo "\033[0;32m(✓)\033[0;37m E2E passed (Chromium):$$(echo "$$out" | grep -E '^ +[0-9]+ (passed|skipped|flaky)' | tr -s ' \n' ' ')"

# The newest full dump backup.sh saved, skipping its -data.sql dumps.
# Override it to load another, e.g. make db-refresh BACKUP=~/movies.sql.
BACKUPS := $(HOME)/Library/Mobile Documents/com~apple~CloudDocs/Backups/Movie DB
BACKUP ?= $(shell ls "$(BACKUPS)"/movies_*.sql 2>/dev/null | grep -v -- '-data\.sql$$' | tail -n 1)

db-up:
	@docker-compose up -d
	@docker exec -i postgres_local psql -U admin -d movies < "$(BACKUP)"

# Replace postgres_local's movies with BACKUP, forcing off open connections
# such as make dev's. The postgres owner role and pg_dump 18's
# transaction_timeout don't exist locally, so their lines are dropped, and
# any other error stops the load. make dev migrates an older backup on startup.
db-refresh:
	@test -f "$(BACKUP)" || { echo "❌ No backup found, pass BACKUP=<file.sql>"; exit 1; }
	@$(LOCAL_PSQL) -d postgres -c 'SET client_min_messages = warning' -c 'DROP DATABASE IF EXISTS movies WITH (FORCE)' -c 'CREATE DATABASE movies'
	@grep -v -E '^ALTER .* OWNER TO postgres;$$|^SET transaction_timeout' "$(BACKUP)" | $(LOCAL_PSQL) -d movies > /dev/null
	@echo "\033[0;32m(✓)\033[0;37m Loaded $$(basename "$(BACKUP)") into movies"

db-down:
	@docker-compose down -v

# Rebuild db/schema.sql from the migrations, in a scratch Postgres 15
# container (db/schema.sh). Run it after adding a migration.
schema:
	@./db/schema.sh > db/schema.sql.tmp && mv db/schema.sql.tmp db/schema.sql
	@echo "\033[0;32m(✓)\033[0;37m Dumped db/schema.sql"

# Add the next migration, e.g. make migration NAME=add_latest_rating.
# Version 1 is the baseline in db/migrate.go, so files start at 2.
migration:
	@test -n "$(NAME)" || { echo "❌ Pass NAME, e.g. make migration NAME=add_latest_rating"; exit 1; }
	@last=$$(ls db/migrations | sed -n 's/^0*\([0-9]*\)_.*\.sql$$/\1/p' | sort -n | tail -n 1); \
		file=db/migrations/$$(printf '%05d' $$(( $${last:-1} + 1 )))_$(NAME).sql; \
		printf -- '-- +goose Up\n' > $$file; \
		echo "\033[0;32m(✓)\033[0;37m Created $$file"
