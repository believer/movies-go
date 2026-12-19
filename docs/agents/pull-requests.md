# Pull requests

What the GitHub flow doesn't tell you when several PRs are open at once. Merging to `main` deploys to production (`.github/workflows/release.yml`).

## Stacks

A PR that builds on another PR's change is stacked on it. `gh pr create --base <its branch>` only sets the base: make the stack once both PRs are open, bottom first, and add later PRs on top.

```sh
gh api -X POST repos/{owner}/{repo}/stacks -F 'pull_requests[]=<bottom>' -F 'pull_requests[]=<next>'
gh api -X POST repos/{owner}/{repo}/stacks/<stack number>/add -F 'pull_requests[]=<new top>'
```

A stack is a line: each PR's base is the head of the one below. A second PR on the same base can't join, so base it on the stack's top, or rebase it once the base merges (below). A PR's `stack` field (`gh api repos/{owner}/{repo}/pulls/<n>`) shows its stack and position.

`gh pr merge` refuses a PR in a stack. Merge the top PR through the asynchronous merge API instead: it merges every open PR below it too, each as its own squash commit.

```sh
gh api -X PUT repos/{owner}/{repo}/pulls/<top>/merge-async \
  -f merge_method=squash -f merge_action=direct_merge -f sha=<top's head SHA>
# Repeat until status isn't "pending", then expect "merged"
gh api repos/{owner}/{repo}/pulls/<top>/merge-async/<uuid from the response>
```

A stack tested against an older `main` is merged onto `origin/main` in a throwaway worktree first, and passes `make verify` there.

## After a base merges

The squash merge gives `main` a new commit and deletes the base branch. A PR branched off that base, but outside its stack, keeps the base's original commit and conflicts. Replay only its own commits, run `make verify`, and force-push:

```sh
git rebase --onto origin/main <the base's last commit>
git push --force-with-lease
```

Then drop "Stacked on #n" from its body.

## Generated templ files

Two branches that edit the same `.templ` file conflict in its `*_templ.go`, even when the `.templ` files merge cleanly. Resolve the `.templ` files, take either side of the `*_templ.go`, and run `make build`, which regenerates it with the templ version `go.mod` pins. `make check` confirms the result is current.

## gh output

For an open PR, `gh` writes a seven-line `gh event listen` hint to stderr after each command. Send stderr to `/dev/null` on read-only calls: `gh pr view 123 --json state 2>/dev/null`.
