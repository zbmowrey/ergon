// Canary E1-codeql (task 20261212-102, DOD-P-5): a command built from a request parameter.
// CodeQL must refuse it (go/command-injection). This pull request is never merged.
package main

import (
	"net/http"
	"os/exec"
)

func main() {
	http.HandleFunc("/run", func(w http.ResponseWriter, r *http.Request) {
		out, _ := exec.Command("sh", "-c", r.URL.Query().Get("cmd")).Output() //nolint:gosec // the canary
		_, _ = w.Write(out)
	})
	_ = http.ListenAndServe("127.0.0.1:8080", nil) //nolint:gosec // the canary
}
