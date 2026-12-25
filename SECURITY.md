# Security policy

## Supported versions

Only the latest 1.x release receives security fixes. The 0.x releases are no longer supported.

## Reporting a vulnerability

Please do not open a public issue. Report privately through GitHub's private vulnerability
reporting: <https://github.com/zbmowrey/ergon/security/advisories/new>.

What to expect:

- an acknowledgement within 5 business days;
- an assessment within 30 days;
- coordinated disclosure within 90 days of the report, sooner when a fix ships earlier.

## How advisories are published

Confirmed vulnerabilities are published as GitHub Security Advisories on the repository
(<https://github.com/zbmowrey/ergon/security/advisories>), with a CVE requested for the affected
versions when one applies. An advisory names the affected and fixed versions, the severity, the
fix and credit to the reporter if they wish. It is published when the fixed release is available,
or at the latest at the end of the 90-day window above, and is mentioned in that release's
changelog entry. Reports found not to be vulnerabilities are closed with the reason, privately.
The assessment of the whole product is in [docs/security-assessment.md](docs/security-assessment.md).

## Scope

In scope: the Ergon service, its REST API and MCP server, the dashboard, and the release
artifacts (binaries, container image, signatures and provenance).

Areas of particular interest:

- task text being treated as instructions by a consumer agent (prompt injection through a task);
- token scopes: a token doing more than its scopes allow;
- lease and claim abuse: taking, keeping or finishing work that is not yours;
- data reaching the realtime channel that should not.
