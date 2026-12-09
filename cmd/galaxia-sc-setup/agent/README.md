The release workflow puts `galaxia-sc-agent`, built for the Raspberry Pi, in this folder before it builds
`galaxia-sc-setup`, which then carries it inside. To do the same by hand, from the repository's root:

    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o cmd/galaxia-sc-setup/agent/galaxia-sc-agent ./cmd/galaxia-sc-agent

Without it, `galaxia-sc-setup` looks for `bin/galaxia-sc-agent` beside itself, or takes `-agent <file>`.
