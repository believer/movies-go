Run `make verify E2E_PORT=<free port>` before finishing a change: `make check`, `make test` and the Chromium E2E suite.

**E2E**: running or writing Playwright tests → `docs/agents/e2e.md`.

**Screenshots**: a PR whose change shows on a page → `docs/agents/screenshots.md`.

**Pull requests**: stacking, merging a stack, rebasing after a base merges, or a `*_templ.go` conflict → `docs/agents/pull-requests.md`.

**Schema changes**: adding a table, column, index or view → `docs/agents/migrations.md`.

**Performance checks**: timing queries on the production backup → `docs/agents/performance.md`.

**Official lists**: adding or updating a list such as IMDb's Top 250 → `docs/agents/official-lists.md`.

**Own companies**: refreshing who founded or owns a production company from Wikidata, or adding a pair by hand → `docs/agents/own-companies.md`.

**Awards**: adding a ceremony's nominations or wins to the Academy Awards, Golden Globes, BAFTAs, Guldbagge Awards or the Cannes, Venice and Berlin festivals → `docs/agents/awards.md`.

Implement an issue, and reference it in the commits: for work agreed in chat, first file one listing what was agreed. Work in a worktree off a fresh `origin/main`: `git fetch`, then `git worktree add ../movies-<slug> -b <type>/<slug> origin/main`, with `<type>` the commit type and a `<slug>` missing from `git worktree list`, then `pnpm install` and `make worktree-env` in it. Read code and docs (`AGENTS.md`, `CODING_STANDARDS.md`, `docs/agents/`) from `origin/main` or the worktree: the main checkout is shared with a human and can lag `origin/main`, so leave it on whatever they have checked out. Run `make worktree-prune` to clean up merged worktrees.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on `believer/movies-go`, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default triage labels. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
