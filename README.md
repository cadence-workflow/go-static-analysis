# go-static-analysis

Static analysis for [Cadence](https://github.com/cadence-workflow/cadence) workflows.

Cadence replays workflow code against its recorded history. The code has to make the same decisions in the same order on every replay. This repository will hold the checkers that find replay hazards before they ship: an antipattern linter for a single revision, and a version-gate checker that compares two revisions.

The checkers are moving here from Uber's monorepo, from the code on `main`, in a sequence of pull requests. The internship branch is intentionally not part of this move.

## Development

```bash
go test ./...
```

Go 1.23 or newer.

## Layout

This pull request is the shared engine the checkers sit on. The checkers themselves follow in later pull requests.

| Path | Role |
|---|---|
| `internal/domain` | Workflow domain: seed from workflow entry points, follow calls, stop at activities. |
| `internal/cadenceids` | Cadence API identities (`workflow.Context`, activities, decision ops). |
| `internal/finding` | Result type shared by both checkers. |
| `internal/loader` | Loads source into typed syntax trees, including the GOPATH fixtures. |
| `internal/suppress` | `//nondet:ignore`, SideEffect exemptions, and the YAML allowlist. |
| `testdata/src` | Hermetic workflow fixtures and a stub Cadence SDK. |

The monorepo Bazel package driver is not part of this copy. It calls an internal `gopackagesdriver` that does not exist outside go-code.
