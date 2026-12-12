package feature_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/bootstrap"
	"github.com/zbmowrey/ergon/services"
)

// B3, memory (01#13): a 25 MB file goes in and out while the process's memory stays flat. The
// test client keeps whole bodies in memory, so this test serves a second copy of the
// application on a real listener, over the test client's database copy, and streams both ways
// from a client that keeps nothing but a checksum.

// flatBudget is how far the heap may rise above where it started during one 25 MB transfer:
// a third of the file. Streaming holds a few 256 KiB chunks and their copies (about 2 to 4 MiB
// measured at W1-08); buffering would hold the whole file, which the control below shows the
// sampler sees.
const flatBudget = 8 << 20

const fileSize = 25_000_000

func TestB3A25MBFileGoesInAndOutWithFlatMemory(t *testing.T) {
	// Control: the sampler sees a file held in memory.
	held := make([]byte, 0)
	if base, peak := peakHeap(t, func() { held = bytes.Repeat([]byte{1}, fileSize) }); peak-base < fileSize*9/10 {
		t.Fatalf("the sampler missed a %d-byte buffer (rise %d), so it cannot show memory is flat", fileSize, peak-base)
	}
	held = nil
	_ = held

	client := surfaces(t) // migrates the database copy
	url := config.From(client.Context()).Database.URL
	app, server := serve(t, url)

	probe := postJSON(t, server.URL+"/api/v1/probes", map[string]any{"label": "b3 memory"})
	probeID := field[string](t, probe, "id")
	var fileID string
	t.Cleanup(func() { forget(t, app, probeID, fileID) })

	upBase, upPeak, id, want := uploadBigFile(t, server.URL, probeID)
	fileID = id
	downBase, downPeak := downloadBigFile(t, server.URL, fileID, want)

	t.Logf("B3 memory: upload heap %d KiB -> peak %d KiB (+%d KiB); download %d KiB -> peak %d KiB (+%d KiB); file %d bytes",
		upBase>>10, upPeak>>10, (upPeak-upBase)>>10, downBase>>10, downPeak>>10, (downPeak-downBase)>>10, fileSize)
	if upPeak-upBase > flatBudget || downPeak-downBase > flatBudget {
		t.Errorf("memory did not stay flat: rise of %d and %d bytes, budget %d", upPeak-upBase, downPeak-downBase, flatBudget)
	}
}

// uploadBigFile streams a fileSize-byte file to the probe, returning the heap before and at its
// peak, the new file's id and its checksum.
func uploadBigFile(t *testing.T, base, probeID string) (heapBase, heapPeak uint64, fileID, sum string) {
	t.Helper()
	h := sha256.New()
	var uploaded map[string]any
	heapBase, heapPeak = peakHeap(t, func() {
		req, err := http.NewRequest(http.MethodPost, base+"/api/v1/probes/"+probeID+"/files/upload",
			io.TeeReader(io.LimitReader(pattern{}, fileSize), h))
		if err != nil {
			t.Fatal(err)
		}
		req.ContentLength = fileSize
		uploaded = do(t, req, http.StatusCreated)
	})
	sum = hex.EncodeToString(h.Sum(nil))
	fileID, _ = uploaded["id"].(string)
	if uploaded["size"] != float64(fileSize) || uploaded["sha256"] != sum {
		t.Fatalf("uploaded %v, want sha256 %s", uploaded, sum)
	}
	return heapBase, heapPeak, fileID, sum
}

// downloadBigFile streams the file back and checks its size and checksum, returning the heap
// before and at its peak.
func downloadBigFile(t *testing.T, base, fileID, want string) (heapBase, heapPeak uint64) {
	t.Helper()
	got := sha256.New()
	var n int64
	heapBase, heapPeak = peakHeap(t, func() {
		req, err := http.NewRequest(http.MethodGet, base+"/api/v1/probe-files/"+fileID+"/content", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+probeToken)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("download: %d", res.StatusCode)
		}
		if n, err = io.Copy(got, res.Body); err != nil {
			t.Fatal(err)
		}
	})
	if n != fileSize || hex.EncodeToString(got.Sum(nil)) != want {
		t.Fatalf("downloaded %d bytes with another checksum", n)
	}
	return heapBase, heapPeak
}

// serve builds the application again, as tests.New does, on the database at url, and serves
// it on a real listener.
func serve(t *testing.T, url string) (*laravel.App, *httptest.Server) {
	t.Helper()
	env := config.ReadTestingEnv(config.Root()).With(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": url,
		"BROADCAST_CONNECTION": "discard", "CACHE_STORE": "memory", "QUEUE_CONNECTION": "sync",
		"SESSION_DRIVER": "memory", "OTEL_SDK_DISABLED": "true", "LOG_LEVEL": "warning",
		services.ProbeTokenEnv: probeToken,
	})
	options := bootstrap.Options()
	options.Env = env
	options.Config = config.FromEnv(env)
	options.Logger = slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelWarn}))
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app)
	t.Cleanup(func() {
		server.Close()
		_ = app.Close()
	})
	return app, server
}

// forget deletes the rows the test committed (this application runs outside the test client's
// transaction).
func forget(t *testing.T, app *laravel.App, probeID, fileID string) {
	ctx := app.Context(context.Background())
	for _, q := range []struct{ sql, id string }{
		{"DELETE FROM probe_chunks WHERE blob_id = $1", fileID},
		{"DELETE FROM probe_files WHERE id = $1", fileID},
		{"DELETE FROM probes WHERE id = $1", probeID},
	} {
		if q.id == "" {
			continue
		}
		if _, err := db.From(ctx).ExecContext(ctx, q.sql, q.id); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}
}

func postJSON(t *testing.T, url string, body any) map[string]any {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return do(t, req, http.StatusCreated)
}

func do(t *testing.T, req *http.Request, status int) map[string]any {
	t.Helper()
	req.Header.Set("Authorization", "Bearer "+probeToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s: %d %.300s", req.Method, req.URL.Path, res.StatusCode, b)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%s %s: not JSON: %.300s", req.Method, req.URL.Path, b)
	}
	return out
}

// peakHeap runs fn and returns the heap before it and its highest point while fn ran, sampled
// every millisecond. The collector runs at GOGC=10 meanwhile, so the peak is close to what is
// live and not garbage waiting for the next cycle.
func peakHeap(t *testing.T, fn func()) (base, peak uint64) {
	t.Helper()
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	runtime.GC()
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() uint64 {
		metrics.Read(sample)
		return sample[0].Value.Uint64()
	}
	base = read()
	peak = base
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				peak = max(peak, read())
			}
		}
	})
	fn()
	close(stop)
	wg.Wait()
	return base, max(peak, read())
}
