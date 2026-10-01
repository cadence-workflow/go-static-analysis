# go-static-analysis

Static analysis for [Cadence](https://github.com/cadence-workflow/cadence) workflows.

Cadence replays workflow code against its recorded history. The code has to make the same decisions in the same order on every replay. This repository holds the checkers that find replay hazards before they ship: an antipattern linter for a single revision, and a version-gate checker that compares two revisions.

The checkers were copied from the code on `main` in Uber's monorepo. The internship branch is intentionally not part of this copy.

## Development

```bash
go test ./...
```

Go 1.23 or newer.

## Layout

| Path | Role |
|---|---|
| `internal/domain` | Workflow domain: seed from workflow entry points, follow calls, stop at activities. |
| `internal/cadenceids` | Cadence API identities (`workflow.Context`, activities, decision ops). |
| `internal/finding` | Result type shared by both checkers. |
| `internal/loader` | Loads source into typed syntax trees, including the GOPATH fixtures. |
| `internal/suppress` | `//nondet:ignore`, SideEffect exemptions, and the YAML allowlist. |
| `internal/rules`, `internal/ruleset`, `internal/antipattern` | Bucket 1: antipattern rules and the driver that attaches call chains. |
| `cmd/antipatterncheck` | Bucket 1 command line. |
| `analyzer/workflowcheck` | `go/analysis` shim so Bucket 1 can run under golangci-lint. |
| `internal/skeleton`, `internal/versiongate` | Bucket 2: decision skeletons and the old-vs-new version-gate diff. |
| `cmd/versiongatecheck` | Bucket 2 command line. |
| `testdata/src` | Hermetic workflow fixtures and a stub Cadence SDK. |

The monorepo Bazel package driver is not part of this copy. It calls an internal `gopackagesdriver` that does not exist outside go-code.
