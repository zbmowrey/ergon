# Security assessment

Satisfies OSPS SA-03.01 (a security assessment, at least once). Written 2026-12-15 against
`main` at the phase 7 cut; revisited at the final UAT for 1.0.0 (roadmap W7-12) and when the
design changes in a way that moves a trust boundary.

## Scope and trust model

Ergon is a task queue and board for AI worker agents. Version 1 is meant for a **private network
only**: it is not hardened for exposure to the internet (README). The actors are the owner
(dashboard session), worker and conductor agents (bearer tokens with scopes, over REST or MCP) and
the release automation. Data held: task text, results, files, token hashes, audit records.
The design is in [01-architecture.md](01-architecture.md), the interfaces in
[04-api.md](04-api.md) and [05-mcp.md](05-mcp.md).

## Threats considered and mitigations

| Threat | Mitigation | Where |
|---|---|---|
| Task text read by a consumer agent as instructions (prompt injection) | task and result text is delivered as data in a marked field; consumers are told so in the brief and prompts | 05, 08 |
| A token doing more than its scopes | every route and tool checks a scope; scopes are tested per route; tokens are stored hashed and revocable | 04, 05 |
| Taking, holding or finishing another worker's task | leases with fencing; a claim and every write check the holder; expiry returns the task | 02 |
| Data reaching the realtime channel that should not | channels authorise per token; payloads carry ids, not task text | 06 |
| Secrets or private details in the repository | gitleaks on commits and history, a private-detail check | 09#E3 |
| Vulnerable or malicious dependencies | OSV and licence scans, Dependabot, pinned actions and image digests, SBOM per release | 09 |
| Workflow injection and token abuse in CI | zizmor, least-privilege `permissions`, no `pull_request_target` | 09 |
| Tampered release artifacts | keyless signatures and provenance on every release, verified by the scheduled E8 job | 09, 10 |
| A change to `main` bypassing the gates | ruleset: PR only, squash, required checks, no force push or deletion | 09#2.2 |

## Residual risk (accepted)

- No human approving review on merge (Q5 = A): the gates stand in for review. Scorecard's
  Code-Review score stays 0 and the README says so.
- Exposure to the internet is out of scope for v1; running it there is unsupported.
- Single maintainer: a bus-factor risk recorded in [MAINTAINERS.md](../MAINTAINERS.md).

## Review log

| Date | By | Outcome |
|---|---|---|
| 2026-12-15 | W7-07 (agent, for the maintainer) | first assessment; no open findings |
