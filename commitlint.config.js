// Conventional Commits 1.0, as docs/09-repo-guard-rails.md section 2.1 sets out.
// The scope list is provisional until the package map settles (01-architecture.md section 4).
export default {
  extends: ["@commitlint/config-conventional"],
  rules: {
    "type-enum": [
      2,
      "always",
      ["feat", "fix", "perf", "refactor", "docs", "test", "build", "ci", "chore", "revert"],
    ],
    "scope-enum": [
      2,
      "always",
      ["core", "api", "mcp", "web", "ui", "realtime", "store", "deploy", "deps", "ci", "docs", "release"],
    ],
    "header-max-length": [2, "always", 72],
    // Dependabot writes "Bump x from a to b" and cannot be told otherwise, so a capital first
    // word is allowed; start case, PascalCase and upper case stay banned.
    "subject-case": [2, "never", ["start-case", "pascal-case", "upper-case"]],
    // The squash commit's body is the pull request description, which is Markdown whose
    // paragraphs are not hard-wrapped; line length is not a rule there.
    "body-max-line-length": [0],
    "footer-max-line-length": [0],
  },
};
