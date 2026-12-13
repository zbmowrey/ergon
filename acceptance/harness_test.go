package acceptance_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// baseURL is the Ergon the suite drives: one this package built and started, or the one
// ERGON_ACCEPTANCE_URL names (an instance already running, as the deploy smoke TS-15 will use).
// token is the bearer the suite sends: the owner's token, which the bootstrap command prints for
// the Ergon the suite starts, or ERGON_ACCEPTANCE_TOKEN for a running instance. envToken is the
// environment's token the suite hands its Ergon, which speaks as the read-only smoke actor (P2-h).
var baseURL, token, envToken string

// bin is the binary the suite built, "" when it drives a running instance; runEnv its environment.
var (
	bin    string
	runEnv []string
)

// TestMain builds Ergon from the module root with go build, starts it on a free local port and
// stops it after the tests; it migrates DATABASE_URL's database first. The suite reaches it only over HTTP (and, from W1-08, MCP): it
// imports nothing from this module (TS-12, D-23). DATABASE_URL is passed through from the
// environment; lease tests shorten the lease by setting, since a built Ergon has no fake clock.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if u := os.Getenv("ERGON_ACCEPTANCE_URL"); u != "" {
		baseURL, token = u, os.Getenv("ERGON_ACCEPTANCE_TOKEN")
		return m.Run()
	}
	dir, err := os.MkdirTemp("", "ergon-acceptance-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "acceptance:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stop, logPath, err := start(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "acceptance: could not start Ergon:", err)
		printLog(logPath)
		return 1
	}
	code := m.Run()
	// The owner's token goes with the run, so the next run's bootstrap finds the owner holding none
	// (decision W2-14e) on a database used before.
	if err := revokeToken(); err != nil {
		fmt.Fprintln(os.Stderr, "acceptance: could not revoke the run's owner token:", err)
		code = 1
	}
	if err := stop(); err != nil {
		fmt.Fprintln(os.Stderr, "acceptance: Ergon did not stop cleanly:", err)
		code = 1
	}
	if code != 0 {
		printLog(logPath)
	}
	return code
}

// start builds the binary into dir, runs it and waits until /up answers 200.
func start(dir string) (stop func() error, logPath string, err error) {
	if bin, err = build(dir); err != nil {
		return nil, "", err
	}
	port, key, err := secrets()
	if err != nil {
		return nil, "", err
	}
	logPath = filepath.Join(dir, "ergon.log")
	logFile, err := os.Create(logPath) // #nosec G304 -- a file in this run's own temporary folder
	if err != nil {
		return nil, "", err
	}
	baseURL = "http://127.0.0.1:" + strconv.Itoa(port)
	env := append(os.Environ(),
		"APP_ENV=testing",
		"APP_KEY=base64:"+base64.StdEncoding.EncodeToString(key),
		"APP_URL="+baseURL,
		"SERVER_HOST=127.0.0.1",
		"SERVER_PORT="+strconv.Itoa(port),
		"LOG_CHANNEL=stderr",
		"ERGON_PROBE_TOKEN="+envToken, // the skeleton's bearer, the smoke actor's for one release (P2-h)
	)
	runEnv = env
	if err = prepare(bin, env); err != nil {
		_ = logFile.Close()
		return nil, logPath, err
	}
	srv := exec.Command(bin) // #nosec G204 -- the binary this run just built
	srv.Env = env
	srv.Stdout, srv.Stderr = logFile, logFile
	if err := srv.Start(); err != nil {
		_ = logFile.Close()
		return nil, logPath, err
	}
	done := make(chan error, 1)
	go func() { done <- srv.Wait(); _ = logFile.Close() }()
	stop = func() error {
		_ = srv.Process.Signal(os.Interrupt)
		select {
		case err := <-done:
			var exit *exec.ExitError
			if errors.As(err, &exit) && !exit.Exited() {
				return nil // ended by the signal
			}
			return err
		case <-time.After(25 * time.Second):
			_ = srv.Process.Kill()
			if waitErr := <-done; waitErr != nil {
				return fmt.Errorf("killed after 25 s: %w", waitErr)
			}
			return errors.New("killed after 25 s")
		}
	}
	if err := waitUp(done); err != nil {
		_ = stop()
		return nil, logPath, err
	}
	return stop, logPath, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("listener address is %T, not a TCP address", l.Addr())
	}
	return addr.Port, nil
}

// waitUp polls /up for up to 60 s, and gives up at once if the process ends.
func waitUp(done <-chan error) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			return fmt.Errorf("Ergon exited before it answered /up: %w", err)
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/up", nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				cancel()
				return nil
			}
		}
		cancel()
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("/up did not answer 200 within 60 s")
}

func printLog(path string) {
	if path == "" {
		return
	}
	b, err := os.ReadFile(path) // #nosec G304 -- this run's own log
	if err == nil {
		fmt.Fprintf(os.Stderr, "acceptance: Ergon's log:\n%s\n", b)
	}
}

// get sends a GET to Ergon and returns the status and body.
func get(t *testing.T, path string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s: read the body: %v", path, err)
	}
	return resp.StatusCode, string(body)
}

// migrate runs the built binary's migrate --force with env.
func migrate(bin string, env []string) error {
	cmd := exec.Command(bin, "migrate", "--force") // #nosec G204 -- the binary this run just built
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("migrate --force: %w\n%s", err, out)
	}
	return nil
}

// prepare readies the database as a deploy does, and takes the owner's token. The story tests
// write tasks, so the database gets the store's schema first (migrate --force); they read only
// what they wrote, so a database used before is fine.
func prepare(bin string, env []string) error {
	if err := migrate(bin, env); err != nil {
		return err
	}
	var err error
	token, err = ownerToken(bin, env)
	return err
}

// ownerToken runs the built binary's bootstrap command (S-02 criterion 4) and returns the token it
// prints on stdout.
func ownerToken(bin string, env []string) (string, error) {
	cmd := exec.Command(bin, "credential:owner-token") // #nosec G204 -- the binary this run just built
	cmd.Env = env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("credential:owner-token: %w\n%s", err, stderr.String())
	}
	return strings.TrimSpace(string(out)), nil
}

// revokeToken revokes the credential token speaks with, when the suite started Ergon itself.
func revokeToken() error {
	if os.Getenv("ERGON_ACCEPTANCE_URL") != "" || token == "" {
		return nil
	}
	status, me := call(http.MethodGet, "/actors/me", nil)
	cred, _ := me["credential"].(map[string]any)
	id, _ := cred["id"].(string)
	if status != http.StatusOK || id == "" {
		return fmt.Errorf("actor.me: %d %v", status, me)
	}
	if status, body := call(http.MethodPost, "/credentials/"+id+"/revoke", map[string]any{"reason": "the acceptance run ended"}); status != http.StatusOK {
		return fmt.Errorf("credential.revoke: %d %v", status, body)
	}
	return nil
}

// secrets picks this run's port and makes its APP_KEY and the environment's token (envToken).
func secrets() (port int, key []byte, err error) {
	if port, err = freePort(); err != nil {
		return 0, nil, err
	}
	key, raw := make([]byte, 32), make([]byte, 24)
	if _, err = rand.Read(key); err != nil {
		return 0, nil, err
	}
	if _, err = rand.Read(raw); err != nil {
		return 0, nil, err
	}
	envToken = base64.RawURLEncoding.EncodeToString(raw)
	return port, key, nil
}

// build builds Ergon from the module root into dir and returns the binary's path.
func build(dir string) (string, error) {
	out := filepath.Join(dir, "ergon")
	cmd := exec.Command("go", "build", "-o", out, ".") //nolint:gosec // G204: fixed arguments; out is a path in this run's own temporary folder
	cmd.Dir = ".."
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %w\n%s", err, msg)
	}
	return out, nil
}
