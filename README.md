# kubectl-tessl

A kubectl plugin that links the pods a [Tessl](https://tessl.io) customer
controller runs work in to the Tessl runs behind them. For any worker pod it
shows which project, environment and action the work is for, who asked for
it, and how the run is going.

The controller labels every worker Job and pod with the org, the controller,
the kind of work (`tessl.io/owner-kind`), the Tessl run (`tessl.io/owner-id`)
and the attempt. Nothing on the pod names the project or action, so this
plugin follows the run id to the Tessl API.

## Install

Download the archive for your platform from the
[releases page](https://github.com/crdant/kubectl-tessl/releases), unpack it
and put `kubectl-tessl` anywhere on your PATH.

Releases after v0.1.0 carry signed [SLSA](https://slsa.dev) Build Level 3
provenance, which shows the archives were built from this repository by its
Release workflow. Check an archive with
[slsa-verifier](https://github.com/slsa-framework/slsa-verifier) before you
install it:

```sh
slsa-verifier verify-artifact kubectl-tessl_linux_amd64.tar.gz \
  --provenance-path kubectl-tessl.intoto.jsonl \
  --source-uri github.com/crdant/kubectl-tessl \
  --source-tag <release tag>
```

or with the GitHub CLI, which also works for v0.1.0 (Build Level 2):

```sh
gh attestation verify kubectl-tessl_linux_amd64.tar.gz --repo crdant/kubectl-tessl
```

With Go 1.27 or later you can build it instead:

```sh
go install github.com/crdant/kubectl-tessl@latest
kubectl tessl --help
```

Or from a checkout:

```sh
make build
cp bin/kubectl-tessl ~/.local/bin/   # anywhere on your PATH
```

## Commands

```sh
# Every worker pod in the cluster, with its run's status, project and label
kubectl tessl runs

# The Tessl run behind a pod, and the pods behind a run.
# Takes a pod or Job name, a run id or an attempt id.
kubectl tessl describe tessl-run-fecd08ff49bbc24df161f374ab1e54f2ec68e081-x7k2p
kubectl tessl describe 01a2c40b-69d8-753b-b1e0-d268d969b8b6

# The run's log as the run page in Tessl shows it: tasks, agent messages,
# tool calls. Comes from Tessl, so it outlives the pod. -f follows a live run.
kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6 -f
kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6 --full   # whole tool output
kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6 --raw    # JSON lines

# The worker pod's own Kubernetes log (bootstrap and runner output)
kubectl tessl logs 01a2c40b-69d8-753b-b1e0-d268d969b8b6 --worker
```

`runs` and `describe` take `-o json`. Every command takes the usual kubectl
flags (`--context`, `--kubeconfig`, `-n`). Without `-n` the plugin looks in
every namespace, since worker pods live in the runs namespace the chart
creates rather than your usual one.

A run id still resolves after its pods are gone. `logs --worker` needs the
pod, so it works only until the chart's `ttlSecondsAfterFinished` removes it.

## Tessl credentials

The plugin finds credentials the way the Tessl CLI does:

1. An API key in `TESSL_TOKEN` (or the deprecated `TESSL_API_TOKEN`).
2. Otherwise your CLI login in `~/.tessl/api-credentials.json`
   (`TESSL_GLOBAL_DIR` and `TESSL_ENV` move it, as for the CLI). Its region
   picks the API host; `TESSL_API_BASE_URL` overrides that.

The plugin does not refresh a login. When the access token has expired it
stops and asks you to run `tessl whoami`, which refreshes it.

You see only the runs your Tessl account can see.

## Limits

- Only launch runs (factory work) are looked up in Tessl. Eval solves
  (`eval_solution`) and Code Review runs (`code_review_run`) show their
  Kubernetes details and owner id.
- `logs` covers launch runs only; for other kinds use `--worker`.
- Run details come from Tessl's `/experimental/launch-runs` API, which can
  change without notice. If the plugin starts failing against Tessl, that is
  the likely cause.

## Development

```sh
make build   # bin/kubectl-tessl
make test
make vet
make snapshot   # a local GoReleaser build of every platform, in dist/
```

### Releasing

Push a version tag and the Release workflow builds archives for Linux, macOS
and Windows (amd64 and arm64) and publishes them as a GitHub release.
Separate jobs, which never run the build's code, sign the archives'
provenance; the release stays a draft until they finish:

```sh
git tag v0.1.0
git push origin v0.1.0
```

Tags with a suffix such as `v0.2.0-rc.1` are published as prereleases.

## License

Apache License 2.0. See [LICENSE](LICENSE).
