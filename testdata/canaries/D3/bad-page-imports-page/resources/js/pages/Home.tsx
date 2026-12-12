// Canary for gate D3 (docs/09-repo-guard-rails.md section 10), read by `just gates-selftest`.
// Bad input: a page imports another page. Expected rule: D3-page-imports-page.
import { other } from './Other';

export const home = other;
