# go-static-analysis

Static analysis for [Cadence](https://github.com/cadence-workflow/cadence) workflows.

Cadence replays workflow code against its recorded history. The code has to make the same decisions in the same order on every replay. This repository holds the checkers that find replay hazards before they ship: an antipattern linter for a single revision, and a version-gate checker that compares two revisions.

## Checkers

- **`antipatterncheck`** — flags replay hazards in the workflow path of a single revision: `time.Now`, goroutines, `map` range, `rand`, direct environment reads, and similar non-deterministic calls.
- **`versiongatecheck`** — compares two revisions and flags decision changes in a workflow that are not guarded by a `workflow.GetVersion` gate.

## Suppression

A finding can be suppressed inline with a `//nondet:ignore` comment on the offending line. See `internal/suppress` for the exact matching behavior, SideEffect exemptions, and the YAML allowlist.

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
| `internal/rules`, `internal/ruleset`, `internal/antipattern` | Antipattern rules and the driver that attaches call chains. |
| `cmd/antipatterncheck` | The antipattern command line. |
| `analyzer/workflowcheck` | `go/analysis` shim so the antipattern checker can run under golangci-lint. |
| `internal/skeleton`, `internal/versiongate` | Decision skeletons and the old-vs-new version-gate diff. |
| `cmd/versiongatecheck` | The version-gate command line. |
| `testdata/src` | Hermetic workflow fixtures and a stub Cadence SDK. |

Both checkers load code through the standard `go/packages` loader, in either module mode or `-gopath` mode.
