## Commit

build(mise): Pin benchstat through the Go backend

The bare `benchstat` entry is not in the mise registry, so `mise install` failed on a fresh setup. The `go:` backend
entry installs cleanly from an empty tool directory, which makes the documented workflow true.
