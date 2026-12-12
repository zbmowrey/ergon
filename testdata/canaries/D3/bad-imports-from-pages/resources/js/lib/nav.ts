// Canary for gate D3 (docs/09-repo-guard-rails.md section 10), read by `just gates-selftest`.
// Bad input: lib imports from pages/. Expected rule: D3-imports-from-pages.
import { home } from '../pages/Home';

export const first = home;
