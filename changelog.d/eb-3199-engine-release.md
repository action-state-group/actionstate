- The engine Go module can be released alone: the `release engine` workflow creates one `engine/go/vX.Y.Z` tag at a
  commit of main that `engine.yml` passed, after a reviewer approves it. A company release refuses a Go tag that
  already sits on another commit, before it publishes anything (actionstate#3199).
