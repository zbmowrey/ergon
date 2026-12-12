// Canary for gate D3 (docs/09-repo-guard-rails.md section 10), read by `just gates-selftest`.
// Bad input, the other half of the cycle.
import { a } from './a';

export const b = (): string => (a.name === '' ? '' : 'b');
