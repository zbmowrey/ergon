// Canary for gate D3 (docs/09-repo-guard-rails.md section 10), read by `just gates-selftest`.
// Bad input: a imports b and b imports a. Expected rule: D3-no-cycles.
import { b } from './b';

export const a = (): string => b();
