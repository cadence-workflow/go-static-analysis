# go-static-analysis

Static analysis for [Cadence](https://github.com/cadence-workflow/cadence) workflows.

Cadence replays workflow code against its recorded history. The code has to make the same decisions in the same order on every replay. This repository will hold the checkers that find replay hazards before they ship: an antipattern linter for a single revision, and a version-gate checker that compares two revisions.

## Development

```bash
go test ./...
```

Go 1.23 or newer.
