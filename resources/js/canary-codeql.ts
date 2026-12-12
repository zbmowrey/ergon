// Canary E1-codeql (task 20261212-102, DOD-P-5): code from the address bar is run.
// CodeQL must refuse it (js/code-injection). This pull request is never merged.
export function runFromHash(): unknown {
    // oxlint-disable-next-line no-eval
    return eval(window.location.hash.slice(1));
}
