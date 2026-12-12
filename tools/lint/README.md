# Lint tools

A separate module, so the linters' own dependencies never change the versions the application
builds with. Run through `just` (`go tool -modfile=tools/lint/go.mod <tool>`).

- golangci-lint (depguard): the role map's import rules, per file.
- go-arch-lint: the role map's components; also fails a package that belongs to no role.

Both configs are generated from `tools/rolemap/roles.json`; see `tools/rolemap`.
