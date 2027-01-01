# Verifiers

How to write `tessl change verify` verifiers for the candidates routed to
verifiers, choose how each should run on pull requests, and test it against
the repository's code and history.

Follow the `tessl-verify` skill for the file format, `relevant_when`,
checklist, scopes, content filters, enforcement and tuning. This page
adds only what `prepare-repo` needs on top. Read
`tessl change verify --help` before running anything.

The `tessl-verify` skill does not ship with this plugin. The skills check in
[step 1](../SKILL.md#1-baseline) checks for it and handles a missing one.

Each section belongs to one step of the skill:

- **Step 4 (route):** use this page only to decide that a candidate belongs in
  the verifier tier. Write nothing yet.
- **Step 6 (apply):** sections 1 and 2, on the apply branch, only for the
  verifiers the user confirmed in step 5. They write the files, edit
  `tessl.json`, and run only free lint and dry-run commands.
- **Step 7 (try the checks):** sections 3 and 4. Section 3 is the session's
  paid run, 3 sample calls and 1 replay call per new verifier, run again
  once for a verifier that is tuned, announced in the last proposal message
  of step 5. Section 4 runs only free lint and dry-run commands.

Write nothing and run no paid command before the user confirms in step 5.

The sample command below passes `--verifier <id>` once for each new
verifier, so verifiers already in a reused group are not judged or billed and
do not mix into the results.

## 1. Write one file per rule

1. Pick a group name for this batch, such as the repository or the area the
   rules cover. Reuse an existing group in `tessl.json` when the new rules fit
   its `include` globs.
2. Write one verifier JSON per picked candidate under `verifiers/<group>/`,
   named for the rule in kebab case, such as
   `verifiers/core/errors-name-a-next-step.json`. The file name, without
   `.json`, is the verifier id.
3. Write `context` from the candidate's evidence. Explain why the rule
   matters, whether the team requires it or allows discretion, and any
   legitimate exceptions. Say where it was seen, such as "Raised in review
   on #31, #40, and #52" or "The `lint` job failed on this in 6 pull
   requests". For a bots-only candidate,
   write "Review bots flagged this on #31 and #40". Name pull requests
   and CI runs by number or link. Never paste review text, author names, or
   anything else from `evidence.json`.
4. When a lint rule or test enforces the whole rule (see
   [routing](routing.md#one-home-per-rule)), add a `covered_by` link, as in
   [Coverage links](#coverage-links).
5. Run `tessl change verify lint <file>` on each new file. Fix every error
   before going on.

## 2. Register the group

Edit the root `tessl.json`. Add or extend `verify.groups.<group>` and keep
every other key in the file as it is. When the repository has no
`tessl.json`, create it with only the `verify` block; no other key is
required.

- **`path`**: the glob for the group's files, such as
  `verifiers/<group>/*.json`.
- **`include`**: globs for the source the rules apply to. Leave out tests,
  fixtures, generated files, and vendored code unless a rule governs them, by
  adding them to `exclude`. A diff-scope verifier whose rule names a
  companion file, such as the test a fix must add or the doc it must update,
  needs those files inside its `include`, or the judge never sees them in
  the diff. Give it its own group when the group's `exclude` drops them.
- **`content`**: a prefilter, only when a rule applies just to files that
  contain certain code, such as `{ "containsAny": ["new UserFacingError("] }`.
  Put it on the group when it fits every rule, or under
  `verifiers.<verifier-id>.content` when it fits one. It must match every file
  that could break the rule; when you cannot be sure of that, leave it out.
- **`level`**: use the enforcement proposed to the user. Choose `error` for
  a clear requirement the team wants to gate and `warn` for a suggestion
  where discretion is useful. A suggestion can stay advisory indefinitely.
  Preserve a reused group's level. Set `verifiers.<verifier-id>.level`
  when an individual rule differs from the group default. Validate both
  levels in section 3 before keeping the verifier.

Then run `tessl change verify --dry-run --all --show-files --group <group>`.
Check that each verifier lists the files you meant it to, and none that are
empty or wrong. Narrow `include` or the content filter until it does.

## 3. Sample and replay

Each new verifier gets one batch of paid calls: a sample of 3 of its own
files, which shows it is quiet on code that is fine, and one replay of the
change it came from, which shows it catches the mistake. Prepare everything
for free first, spend once, then tune once with both results in view.

### Pick the replay

For each verifier, pick one pull request or commit from its evidence that
broke the rule before its fix: a fix pull request for the rule's mistake, or
a fix commit from `fixCommits`. The pre-fix state is the fix's parent commit,
or the merge commit's first parent for a pull request. When no evidence shows
the rule being broken, because the evidence is pull requests that follow it,
pick one of those and expect a pass.

### Prepare, free

Replay in a temporary Git worktree outside the repository, detached at the
pre-fix commit. Copy in the new verifier files and the edited `tessl.json`
and commit them, so the verifiers are not themselves changed files. For a
diff-scope verifier, apply the fix on top and commit that too.

Then dry-run every replay in one pass, before any paid call:

- **File scope:**
  `tessl change verify --dry-run --all --group <group> --verifier <id> --include <file>`
  with the file the fix changed.
- **Diff scope:**
  `tessl change verify --dry-run --base <the verifiers commit> --group <group> --verifier <id>`.

A replay goes on only when its plan says 1 matching file and 1 judge call.
A plan with 0 files means the path or the working directory is wrong; fix it
before spending. A diff-scope plan that lists the fix but not its test or
doc means the group's `include` drops the companion file; fix the group as
section 2 says.

### Spend

Run, per verifier:

- the sample, `tessl change verify --all --group <group> --verifier <id> --sample 3`,
  one command per verifier so each is judged on 3 of its own files;
- the replay, the dry-run command above without `--dry-run`, with
  `--report-json` to a file outside the repository.

That is 4 judge calls per file-scope verifier. Diff-scope verifiers do not
run with `--all`, so they get no sample: 1 call, and the replay is their
only test. The sample is deterministic: sampling again after a tune judges
the same files.

### Sort

Each sample failure is one of:

- **The code is fine**: the verifier overreaches.
- **A real violation**: the rule holds and existing code breaks it. Note the
  file for the pull request.

Each replay is one of:

- **Caught:** it failed the pre-fix code or the violating diff. Report it as
  "caught #N as it was before the fix".
- **Missed:** it passed code that breaks the rule, or judged it not relevant.
  Confirm the violation in the replayed code itself, not from what the fix
  says.
- **Expected pass:** the evidence follows the rule and the verifier passed
  it. Report it as "passed #N, which follows the rule; no past change broke
  it, so the catch is untested". A failure here is a false alarm.

### Tune once

A verifier with an overreach, a miss, or a replay false alarm gets one tune
with the `tessl-verify` skill, written so the new wording passes the code
that is fine and still catches the replay. Then rerun its sample and its
replay together, 4 more calls, or 1 for diff scope.

Leave out a verifier that still raises false alarms or misses a known
violation. Report the counterexample. If no example demonstrates that
the verifier catches a violation, report the gap and leave it out for
further testing. In either case, remove the new file and its override,
and undo any registration added solely for it. Restore any context line
removed as part of the same proposal. Preserve existing rules.

Remove each worktree when done.

### Report the evidence

Keep the intended level when the findings are valid. A clean sample does
not make a suggestion mandatory. A real violation in an unchanged file
does not prevent adopting a tested requirement at `error`. By default,
`--changed-verifiers-scope diff` checks changed files, so a rule-only
pull request can have zero targets. That is why the sample and replay matter.

Report each level and its rationale, the sample and replay results, the
replayed commit and the judge calls spent. Identify existing violations
of requirements for separate remediation. If a full inventory is needed,
recommend a separate `--all` audit for file- or paths-scoped rules.
Diff-scoped rules need representative changes. Do not run an extra audit
as part of this session.

## 4. Lint again

Run `tessl change verify lint` on every new or changed verifier file, then
`tessl change verify --dry-run --all --group <group>` to check that
`tessl.json` still loads.

## Coverage links

A `covered_by` entry tells verify that a lint rule or test already enforces
the rule, so the judge is skipped while the link is fresh. Each entry has:

- **`type`**: `lint`, `test`, or `other`.
- **`target`**: the repository-relative path of the lint rule or test file.
- **`hash`**: `sha256:` and the hex SHA-256 of the target file's bytes.
- **`verifier_fingerprint`**: `sha256:` and the hex SHA-256 of the verifier's
  rule. Build the hashed text from the trimmed `instruction`, then for each
  checklist item, in order, its `name`, trimmed `rule`, and trimmed
  `relevant_when` (empty when absent) joined by newlines. Join those parts
  with `\n---\n`.
- **`note`**: optional, what the target checks.

Compute both hashes with a short script once the verifier's wording is final.
`tessl change verify lint` prints each link as `rule fresh` or `rule-stale`;
fix a `rule-stale` link before going on. Lint does not check `target` or
`hash`, so then run `tessl change verify --dry-run --all --group <group>` and
confirm the verifier shows covered targets and no `coverage=target-stale` or
`coverage=rule-stale`. Editing the rule or the target later makes the link
stale, and the judge runs again.
