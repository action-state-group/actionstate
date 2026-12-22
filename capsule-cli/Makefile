.PHONY: build install test check check-light

# capsulectl only. The plugins' sources are in ../deal/go, ../judge/go and ../internal/plugin, and
# ../plugin/go/scripts/release-build.sh builds them; `capsulectl plugin install` places a built copy.
build:
	go build -o capsulectl ./cmd/capsulectl

install:
	go install ./cmd/capsulectl

test:
	bash scripts/test.sh

# Every pull request job but seal-pr-capsule, both test passes included
# (scripts/check.sh).
check:
	bash scripts/check.sh

# Before every push: the quality checks and the tests the change touches
# (scripts/check.sh --light).
check-light:
	bash scripts/check.sh --light
