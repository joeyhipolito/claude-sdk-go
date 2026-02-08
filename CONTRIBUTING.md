# Contributing to claude-sdk-go

Thanks for your interest in contributing! This document covers the basics.

## Development Setup

```bash
git clone https://github.com/joeyhipolito/claude-sdk-go.git
cd claude-sdk-go
go build ./...
```

Requires Go 1.21+. No external dependencies.

## Making Changes

1. Fork the repo and create a branch from `main`
2. Make your changes
3. Run `gofmt -w .` to format code
4. Run `go vet ./...` to check for issues
5. Run `go test ./...` to ensure tests pass
6. Submit a pull request

## Code Style

- Follow standard Go conventions (`gofmt`)
- Keep the zero-dependency constraint — standard library only
- Export only what consumers need
- Add tests for new functionality
- Document exported types and functions

## Reporting Issues

Open an issue with:
- What you expected to happen
- What actually happened
- Steps to reproduce
- Your Go version, OS, and Claude Code CLI version

## License

By contributing, you agree that your contributions will be licensed under the MIT License.
