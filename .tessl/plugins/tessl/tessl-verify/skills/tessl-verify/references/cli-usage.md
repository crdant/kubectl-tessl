# Tessl Change Verify CLI Usage

Use this reference as a thin orientation layer. The `tessl change verify`
command help is the source of truth for flags, examples, and current behavior.
Read the CLI help instead of reconstructing detailed instructions from memory.

`tessl change verify` is the canonical command; `tessl verify` is a back-compat
alias for it, so both forms run the same checks.

## Start With CLI Help

Before answering detailed `tessl change verify` usage questions or running non-trivial
commands, inspect the relevant help:

```sh
tessl change verify --help
tessl change verify lint --help
tessl change verify suggest-scopes --help
```

## CLI Availability

`tessl change verify` is built into the `tessl` CLI — no separate agent CLI or install
step. It reads the standard `TESSL_TOKEN` auth token from the environment.

For GitHub Actions, install the `tessl` CLI in the workflow and provide
`TESSL_TOKEN` as a repository or organization secret.

## Mental Model

`tessl change verify` is an LLM-as-judge review tool being introduced as a CI gate. It
checks source code against checked-in verifier JSON files that are generated
from context rules given to agents. You can also run the same checks locally to
catch issues before a branch reaches CI.

- `tessl.json` is the active project manifest. It defines verifier groups,
  points at verifier file globs, sets severity, and scopes which files are
  inspected. By default, `tessl change verify` runs the current project only.
  Recursive discovery of nested manifests when `--recursive` is used comes
  from `experimental.monorepo.childManifests`. Child directories and their
  manifests must resolve inside the project root, including through symlinks.
- Verifier JSON files are the runtime source of truth for rules. They usually
  live under `verifiers/` and contain the rule, applicability, context, judging
  scope, and checklist. Verifier JSON files do not carry severity — severity is
  repo manifest policy set in `tessl.json`.
- Group `level` sets the default severity (`warn` or `error`) for every
  verifier in the group. A verifier-level `level` entry under
  `verify.groups.<group>.verifiers.<verifier-id>` overrides that default for
  one verifier, so a group can hold both gating and advisory rules without
  being split. `error` findings are CI-blocking (non-zero exit); `warn`
  findings are reported but non-blocking unless `--fail-on-warn` is set.
  Choose `error` for clear, tested requirements with actionable feedback.
  Choose `warn` for advisory suggestions, such as comment-quality feedback,
  where discretion is useful and missed warnings are acceptable. A warning
  can remain advisory indefinitely. Validate either choice against
  representative code; the authoring reference covers preserving the rule's
  rationale during edits. Severity belongs in `tessl.json` as repo policy;
  verifier JSON files describe the rule and why it matters.
- `--level <error|warn>` runs only the verifiers whose effective level
  (verifier override, else group level) matches, case-insensitively. It
  selects before any judging, so other levels make no judge calls and are
  absent from the report, and it intersects `--group`, `--verifier`, a path
  scope, `--all` and `--recursive`. A selection with no matching verifier is
  an empty run, not an error. `--fail-on-warn` still only changes the exit
  code. Use `tessl change verify --all --recursive --level error` to audit
  gating rules only.
- Run and plan accept at most one positional path scope. Extra paths produce
  a usage error.
- `--dry-run` is the cheap safety step. Use it before broad or uncertain runs.
- The result cache lives under `~/.tessl/verify-cache/` (user home, shared
  across all projects); use CLI flags from `tessl change verify --help` when
  cache behavior matters. Judge responses must contain exactly the configured
  checklist names, in any order. Cached responses with invalid names are
  evaluated again and replaced by valid results.

## Existing Verifiers

If the repo already has `tessl.json` and verifier JSON files, the minimal
local preflight workflow is:

```sh
tessl change verify
```

Then review the results and fix any failures before pushing. By default,
`tessl change verify` is change-aware: changed source files are checked by all
applicable verifiers, including added or edited verifier JSON and rules affected
by changes to `tessl.json`. Unchanged files are not checked by default, so
historical violations can remain. Use `--all` for an explicit audit of the
configured file- and paths-scoped verifiers.

`--changed-verifiers-scope` controls changed rules: added or edited verifier
JSON, and verifiers a `tessl.json` verify policy change affects:

- **`diff` (default):** a changed rule checks only the changed files, like every
  other verifier. Use this for incremental adoption without requiring all
  historical violations to be fixed in the rule-changing PR.
- **`all`:** a changed rule checks its full configured scope. Use
  `tessl change verify --changed-verifiers-scope all` when applying or tightening
  a rule should require existing code in that scope to comply.

`--all` audits file- and paths-scoped verifiers whichever value is passed. With `diff`, a change to
verifier files or `tessl.json` only can have zero targets; the run and the
dry-run plan say so. Zero targets is not evidence the rule works. Audit
unchanged code with `tessl change verify --all --verifier <id>`. Diff-scoped
verifiers need representative changes because `--all` skips them. Validate
rule changes using the authoring guidance even when the default diff run passes.
Recurring cleanup is a repository choice, not something the CLI sets up.

In a monorepo, run from the root with `--recursive` when you need to include
the root project and linked child manifests:

```sh
tessl change verify --recursive
```

## New Repo Or New Verifiers

Use this workflow when adding `tessl change verify` to a repo, adding new verifier
rules, or changing verifier scope. Setup is manual: add a `verify` section to
`tessl.json`, then add verifier JSON files.

1. **Add verify config** — add a `verify` block to your `tessl.json` pointing
   at your verifier file globs and setting severity. See `tessl change verify --help`
   for the expected shape.

2. **Add verifier JSON files** — each file describes one rule: instruction,
   applicability, context, scope, and checklist. See
   [verifier-authoring.md](verifier-authoring.md) for authoring guidance.

3. **Lint the verifier files** before running anything else:

   ```sh
   tessl change verify lint <verifier.json>
   ```

4. **Dry-run with --show-files** to inspect scope without spending judge calls:

   ```sh
   tessl change verify --dry-run --all --show-files
   ```

5. **Sample** to check a smaller output set and validate rule wording and scope:

   ```sh
   tessl change verify --all --sample 50
   ```

6. **Full run** once the dry run and sample look right:

   ```sh
   tessl change verify --all
   ```

If the full run is intentionally large, use the CLI help to choose the right
`--max-calls` value:

```sh
tessl change verify --help
```

If verifier scopes look wrong, use scope suggestions or edit `tessl.json` directly:

```sh
tessl change verify suggest-scopes --group <group-id>
```

## Troubleshooting

Treat a `tessl change verify` failure as a real compliance issue first. Read the
failure and the verifier's instruction, `context`, and examples, inspect the
relevant code, and prefer fixing the code so it satisfies the verifier.

Because verifiers use an LLM judge, false positives can happen. Only change a
verifier when the result shows the rule is being applied to the wrong files, the
applicability condition is too broad, or the wording is ambiguous enough that a
correct implementation is being rejected.

When changing a verifier, preserve the invariant. Clarify the rule, narrow its
scope, or improve `relevant_when`; do not weaken the intent just to make the
current change pass. If the task really changes the invariant, call that out as
a behavior or policy change and update the verifier deliberately.

Explain the counterexample that motivates a verifier edit and compare the
original and proposed behavior on the same representative examples. Confirm
that legitimate violations remain detectable and compliant examples pass. Do
not rewrite the rationale to justify an otherwise valid failure. See the
[authoring reference](verifier-authoring.md#preserve-the-rationale-when-editing)
for the comparison and its limits.
