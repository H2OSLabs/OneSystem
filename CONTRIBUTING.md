# Contributing to OneSystem

## Development

- Use Go 1.21 or newer.
- Run `go test ./...` before opening a pull request.
- Keep examples and documentation free of real credentials, tokens, host keys,
  personal data, or private infrastructure exports.

## Security

Do not commit `.env` files, token exports, private keys, production host
inventories, customer data, or generated cloud credentials. Use placeholders in
examples and document the required environment variables instead.

## Pull Requests

- Keep changes focused and explain the user-facing behavior.
- Include tests for behavior changes when practical.
- Update README or docs when commands, configuration, or deployment behavior
  changes.
