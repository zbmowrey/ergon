// For Dependabot's pull requests only: ci.yml's commit-format job picks this file when the pull
// request's author is dependabot[bot], and on main when the commit that landed is Dependabot's.
// Dependabot writes its own titles and cannot be told to shorten them; a grouped update runs past
// 72 characters ("build(deps): bump github.com/jackc/pgx/v5 from 5.12.0 to 5.13.0 in the
// go-minor-patch group across 1 directory" is 116, PR #25). So the header length is not a rule
// here. Every other rule (type, scope, subject) stays, and people's commits keep the 72 limit.
import base from './commitlint.config.js';

export default {
    ...base,
    rules: { ...base.rules, 'header-max-length': [0] },
};
