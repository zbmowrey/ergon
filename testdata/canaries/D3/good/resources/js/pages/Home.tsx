// Canary for gate D3 (docs/09-repo-guard-rails.md section 10), read by `just gates-selftest`.
// Good input: a page imports a component, never another page.
import { label } from '../components/label';

export const home = label;
