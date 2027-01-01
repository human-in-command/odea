# Development Workflow: Branches, Pull Requests, CI and Publication

Odea is developed on `main` (always targeting the next release) with short-lived stabilization branches `release/<X.Y>`: every change travels on a short-lived branch and a pull request, GitHub CI is the gate, and the product owner (PO) reviews and merges on GitHub. `main` is protected: nobody pushes to it directly. When a minor version freezes for release candidates, the PO cuts `release/<X.Y>` from the verified commit so `main` keeps merging the next version while `vX.Y.Z` tags and `X.Y.Z+1` hotfixes (cherry-picked from `main`) ship from `release/<X.Y>`. External contributors follow the same cycle from a fork ([CONTRIBUTING.md](../.github/CONTRIBUTING.md#pull-request-process)).

## Source of Truth

- GitHub (`human-in-command/odea`) is the single source of truth. Local `main` tracks the GitHub remote's `main`; any other forge is a mirror.
- Before starting, sync: `git fetch <remote> && git switch main && git merge --ff-only <remote>/main` (the only local merge allowed: syncing a read-only `main`).
- Before planning or relaunching work, check it is not already done: `git log --oneline -20` and open or recently merged pull requests.

## One Change, One Branch, One Worktree

- Create a local branch from up-to-date `main`, in its own worktree, so parallel sessions never share a checkout:

  ```bash
  git worktree add .worktrees/<topic> -b <topic> main
  ```

  `.worktrees/` is gitignored. Never switch the branch of the main checkout from a task session: other sessions may be using it.
- Branch names are short, English, kebab-case, and describe the change (`machines-filter`, `fix-windows-paths`).
- Commit as often as useful inside the branch. Messages are in English, say *why*, and cite a public GitHub issue (`GH #12`) when there is one, never a private tracker ID.
- **Do not run any test suite locally.** CI runs them; you fix from its log (see below). Reading code and running `python3 tools/leak_gate.py check` is enough before pushing.

## Delivery Cycle

1. Worktree and short branch from up-to-date `main` (above); commit inside it.
2. `python3 tools/leak_gate.py check` passes.
3. Push the branch: `git push -u <remote> <branch>`. Never push to `main`.
4. Open the pull request: `gh pr create`, using the PR title convention `<type>[!]: <summary> (#<issue>)` (see [release](release.md#pr-titles-and-release-notes)), filling [the template](../.github/pull_request_template.md) (including `## Breaking` when using `!`, and `## Not in the issue` on a `feat`), and linking the issue with `Fixes #N` (or `Refs #N` when the issue must stay open).
5. Watch CI: `gh pr checks <pr> --watch`. On failure, read the failing job with `gh run view <run-id> --log-failed`, fix in the branch, push again, repeat until green.
6. Stop there. **An agent never merges** a pull request and never enables auto-merge; it reports the PR URL to whoever launched it.
7. The PO reviews and, once everything is green, adds the PR to the merge queue, which replays CI on the merge result before squash-merging; the branch is then deleted. The push that lands the squash merge on `main` reuses that green run and skips the heavy jobs (`tools/ci_reuse.py`), unless a `go.sum` or a workflow file changed.
8. Clean up: `git worktree remove .worktrees/<topic> && git branch -D <topic>` (squash merges leave the branch unmerged from Git's view, so `-d` refuses).

If `main` moved while the PR is open, rebase or merge `main` into the branch and push again; never force-push anything but your own PR branch.

## Checks Are Not Bypassed

The `No Bypass` workflow (job `Checks Not Bypassed`) runs `tools/no_bypass.py` on `pull_request`. The workflow checks out the base commit, so the script and its lists come from the base, and reads the pull request only as data through git. A pull request can still rewrite the workflow file itself: review is what stops it, so a pull request that touches `no-bypass.yml` or `tools/no_bypass*` is never merged on a green check alone. The check fails when the change:

- raises a ceiling or adds an exception entry (`architecture_baseline.json`, `architecture-ceilings.json`, the frozen constants of `architecture.test.mjs`, `// typecheck-ceiling:` lines, `tools/leak-gate-allow.txt`), or deletes or moves one of those files. An existing entry never goes up; a new one (a split or renamed file) is accepted while its category total does not go up (`forbidden_imports`: while its folder and import pair was already allowed);
- removes more tests than it adds, or adds more test skips or silencers (`t.Skip`, `test.skip`, `nolint`, `@ts-ignore`, ...) than it removes. A renamed test counts as neither. Explain a legitimate case (a test removed with its function, a Windows-only `t.Skip`) in a `## Test changes` section of the PR description; by design, a one-line section waives it;
- modifies or deletes a released migration;
- adds a Go module, `replace`, `tool`, `use` or GitHub Action without a `## Dependency` section;
- touches the check or what configures it (`tools/no_bypass*.py`, `tools/pr_title.py`, `tools/leak_gate.py`, `tools/screens_typecheck.py`, the `ci.yml` and `no-bypass.yml` workflows, `.golangci.yml`), reuses its name in another workflow, or adds `continue-on-error: true` or `if: false` to a workflow.

Fix the cause. The maintainer, a human, accepts a ceiling, a migration or a change to the check itself, with the `guard-exception` label, then re-runs the job. An agent never sets or removes it on its own: only under an explicit mandate from the maintainer, after reading the exact head, and never to weaken a check. The label is a convention (all agents share one GitHub account), not an access control.

## Publication Gate

Anything that leaves the machine — a push, a pull request, an issue, a comment, a release — is public and may be indexed for good.

- Enable the tracked hooks once per clone: `tools/install-git-hooks` (the pre-push hook runs the leak gate, then the shape checks of the files changed against `main`: `python3 tools/prepush_checks.py`, also by hand). The shape checks read the pushed commit only when it is the clean `HEAD` of the folder, and skip a tool the machine does not have; CI keeps every check.
- `git diff --check` is clean and `python3 tools/leak_gate.py check` passes before every push. Fix findings at the root; extend `tools/leak-gate-allow.txt` only for a reviewed false positive.
- Before posting issue or PR text, reread it for personal names, hosts, IPs, paths and private IDs.
- **Describe the code, never the instance.** Issue, PR and commit text says what the code does wrong and what it should do. It carries no measurement of a real deployment: no counts of users, sessions, rows or documents; no call rates, usage patterns, load or observed latencies; no EXPLAIN output or figures from a real database; no mention of production data. Use generic terms ("under load", "one query per item", "dominated by JIT compilation") or numbers from a synthetic benchmark or a test fixture. Code constants (thresholds, timeouts, limits) are fine. Real figures stay on the operator's side.
- No unfixed vulnerability in public text: see [security](security.md).
- **Publication windows**: if `AGENT.local.md` restricts when public actions may happen (for example, no push during working hours), follow it: keep working and committing locally, then push and open the pull request when the window opens. Without such a rule, push when the change is ready.
- Never push to `main`. Never push on behalf of a human without being asked to.

## Change Discipline

- **Read before editing**: the domain package, the port or contract (`server/internal/ports/`, `connector/internal/contract/`) and the nearby tests.
- **One concern per commit**: no unrelated refactor or formatting churn in the same diff.
- **Docs move with behavior**: a change updates any affected guide and reference page in the same change, and [architecture.md](../docs/reference/architecture.md) only when a component or a rule between them changes.
- **Fix gates at the root**: never silence a failing test, `go vet` warning, contrast check or leak-gate finding.
- **Comments only where a tool reads them or a reason the code cannot show.** Not counted: `//go:` and `//nolint` directives, `// @ts-check`, JSDoc type lines (their sentence goes), generated headers, licence notices, and a reason of three lines at most that cites its issue (`#123`); consecutive `//` lines are one comment. Any other comment says why, not what. `tools/comment_guard.py` refuses a directory above its ceiling; a cleanup lot lowers the ceiling of the directories it cleans, and `tools/comment_proof.py` proves that it changed no code.
- **The main chain is watched**: Odea is built with Odea. A change to message delivery, session launch, handoffs or sign-in follows [the main chain](deployment.md#the-main-chain).
