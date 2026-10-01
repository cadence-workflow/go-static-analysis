# go-static-analysis

Static analysis for [Cadence](https://github.com/cadence-workflow/cadence) workflows.

Cadence replays workflow code against its recorded history. The code has to make the same decisions in the same order on every replay. This repository will hold the checkers that find replay hazards before they ship: an antipattern linter for a single revision, and a version-gate checker that compares two revisions.

The checkers are moving here from Uber's monorepo, from the code on `main`, in a sequence of pull requests. The internship branch is intentionally not part of this move.

## Development

```bash
go test ./...
```

Go 1.23 or newer.
