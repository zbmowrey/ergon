# Ergon docs

The design of Ergon, written before the first line of code and kept current as it is built.
Decisions and their reasons are in [decisions.md](decisions.md).

| Doc | What it covers |
|---|---|
| [00-product-brief.md](00-product-brief.md) | The product in ten minutes |
| [01-architecture.md](01-architecture.md), [adr/ADR-001-stack.md](adr/ADR-001-stack.md) | Architecture and the stack decision |
| [02-domain-model.md](02-domain-model.md) | Tasks, attempts, events, statuses and the glossary |
| [03-definition-of-done.md](03-definition-of-done.md) | What "done" means for a story, a phase and a release |
| [04-api.md](04-api.md), [openapi.yaml](openapi.yaml) | The REST API; `openapi.yaml` is generated from the catalogue (PL-7), and [openapi-draft.yaml](openapi-draft.yaml) is 04's draft, the target for operations not yet shipped (P2-i) |
| [05-mcp.md](05-mcp.md) | The MCP server |
| [06-realtime.md](06-realtime.md) | Live updates on the dashboard |
| [07-dashboard-views.md](07-dashboard-views.md), [wireframes/](wireframes/index.html) | The dashboard's views |
| [08-conductor-integration.md](08-conductor-integration.md) | How an agent dispatcher works with Ergon |
| [09-repo-guard-rails.md](09-repo-guard-rails.md) | The repository's gates and open-source standards |
| [osps-baseline.md](osps-baseline.md) | The OSPS Baseline Level 2 report, control by control |
| [10-hosting-and-deploy.md](10-hosting-and-deploy.md) | Hosting and deploying Ergon |
| [11-roadmap.md](11-roadmap.md) | The build phases |
| [12-sign-in-page.md](12-sign-in-page.md) | The sign-in page: layout, states, words, colours |
| [requirements/](requirements/traceability.md) | Producer, Consumer, Observer and system requirements, with traceability |

Some docs refer to planning files and a deployment record that were kept outside this repository
because they name private infrastructure; those references are historical.
