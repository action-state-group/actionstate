- Building the core capsulectl from capsule-evidence main works again (#1297): the set-up scripts `go get` the `cmd/capsulectl`
  package, so go.sum gets what it imports (capsule-evidence#1173 added imports the module-path form missed).
- The modules need Go 1.27.5 (#1297): capsule-evidence main requires 1.27.3, which CI could not build with Go 1.27.0.
