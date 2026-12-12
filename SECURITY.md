# Security policy

## Supported versions

Ergon is pre-1.0. Only the latest minor release receives security fixes.

## Reporting a vulnerability

Please do not open a public issue. Report privately through GitHub's private vulnerability
reporting: <https://github.com/zbmowrey/ergon/security/advisories/new>.

What to expect:

- an acknowledgement within 5 business days;
- an assessment within 30 days;
- coordinated disclosure within 90 days of the report, sooner when a fix ships earlier.

## Scope

In scope: the Ergon service, its REST API and MCP server, the dashboard, and the release
artifacts (binaries, container image, signatures and provenance).

Areas of particular interest:

- task text being treated as instructions by a consumer agent (prompt injection through a task);
- token scopes: a token doing more than its scopes allow;
- lease and claim abuse: taking, keeping or finishing work that is not yours;
- data reaching the realtime channel that should not.
