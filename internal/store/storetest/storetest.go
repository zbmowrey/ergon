package storetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Subject is one store under test: its storage ports and the unit of work its rows join.
type Subject struct {
	Probes      ops.ProbeStore
	Files       ops.ProbeFileStore
	Blobs       ops.Blobs
	Unit        ops.UnitOfWork
	Tasks       ops.TaskStore
	Events      ops.EventStore
	Idempotency ops.IdempotencyStore
	Settings    ops.SettingStore
}

// Run runs the contract suite. newSubject returns a store with no rows; it is called once per
// case.
func Run(t *testing.T, newSubject func(t *testing.T) Subject) {
	t.Helper()
	cases := []struct {
		name string
		fn   func(t *testing.T, s Subject)
	}{
		{"ProbeRoundTripsEveryColumnType", probeRoundTrip},
		{"ProbeEmptyValuesReadBackEmpty", probeEmptyValues},
		{"ProbeMissingIsNotFound", probeMissing},
		{"ProbeDuplicateIDIsRefused", probeDuplicate},
		{"ProbeCountCountsCommittedRows", probeCount},
		{"UnitCommitsOnSuccess", unitCommits},
		{"UnitRollsBackOnError", unitRollsBack},
		{"UnitRollsBackOnPanic", unitRollsBackOnPanic},
		{"UnitReadsItsOwnWrites", unitReadsOwnWrites},
		{"ProbeFileRoundTrips", probeFileRoundTrip},
		{"ProbeFileMissingIsNotFound", probeFileMissing},
		{"BlobRoundTripsEverySize", blobRoundTrip},
		{"BlobNeverStoredReadsEmpty", blobMissing},
		{"BlobRollsBackWithItsUnit", blobRollsBack},
		{"BlobPutStopsAtTheReadersError", blobReaderError},
	}
	cases = append(cases, taskCases...)
	cases = append(cases, eventCases...)
	cases = append(cases, coreCases...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.fn(t, newSubject(t)) })
	}
}

var errBoom = errors.New("storetest: the unit's function failed")

func fullProbe() domain.Probe {
	seen := time.Date(2026, 12, 12, 1, 2, 3, 456789000, time.UTC)
	return domain.Probe{
		ID:        uuid.Must(uuid.NewV7()),
		Label:     "probe ünïcödé 日本 🙂",
		Tags:      []string{"plain", "with space", "quote\"", "back\\slash", "{brace}", "comma,", "NULL", ""},
		Payload:   json.RawMessage(`{"nested":{"list":[1,2.5,"three",null,true]},"text":"ü\n"}`),
		Bytes:     allBytes(),
		CreatedAt: time.Date(2026, 12, 12, 0, 0, 0, 123456000, time.UTC),
		SeenAt:    &seen,
	}
}

func allBytes() []byte {
	b := make([]byte, 256)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

// equal compares two probes. JSON is compared by meaning: PostgreSQL's jsonb does not keep
// white space or key order.
func equal(t *testing.T, got, want domain.Probe) {
	t.Helper()
	var gj, wj any
	if err := json.Unmarshal(got.Payload, &gj); err != nil {
		t.Fatalf("payload read back is not JSON: %v", err)
	}
	if err := json.Unmarshal(want.Payload, &wj); err != nil {
		t.Fatalf("payload written is not JSON: %v", err)
	}
	if !reflect.DeepEqual(gj, wj) {
		t.Errorf("payload: got %s, want %s", got.Payload, want.Payload)
	}
	if got.ID != want.ID || got.Label != want.Label {
		t.Errorf("id, label: got %v %q, want %v %q", got.ID, got.Label, want.ID, want.Label)
	}
	if !reflect.DeepEqual(got.Tags, want.Tags) {
		t.Errorf("tags: got %#v, want %#v", got.Tags, want.Tags)
	}
	if !bytes.Equal(got.Bytes, want.Bytes) || got.Bytes == nil {
		t.Errorf("bytes: got %v, want %v (never nil)", got.Bytes, want.Bytes)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || got.CreatedAt.Location() != time.UTC {
		t.Errorf("created_at: got %v, want %v in UTC", got.CreatedAt, want.CreatedAt)
	}
	switch {
	case (got.SeenAt == nil) != (want.SeenAt == nil):
		t.Errorf("seen_at: got %v, want %v", got.SeenAt, want.SeenAt)
	case got.SeenAt != nil && (!got.SeenAt.Equal(*want.SeenAt) || got.SeenAt.Location() != time.UTC):
		t.Errorf("seen_at: got %v, want %v in UTC", *got.SeenAt, *want.SeenAt)
	}
}

func insert(t *testing.T, s Subject, p domain.Probe) {
	t.Helper()
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Probes.InsertProbe(ctx, p) })
	if err != nil {
		t.Fatalf("InsertProbe: %v", err)
	}
}

func get(t *testing.T, s Subject, id uuid.UUID) domain.Probe {
	t.Helper()
	p, err := s.Probes.Probe(context.Background(), id)
	if err != nil {
		t.Fatalf("Probe(%s): %v", id, err)
	}
	return p
}

func probeRoundTrip(t *testing.T, s Subject) {
	want := fullProbe()
	insert(t, s, want)
	equal(t, get(t, s, want.ID), want)
}

func probeEmptyValues(t *testing.T, s Subject) {
	want := domain.NewProbe(uuid.Must(uuid.NewV7()), time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), domain.ProbeInput{Label: "empty"})
	insert(t, s, want)
	got := get(t, s, want.ID)
	equal(t, got, want)
	if got.Tags == nil {
		t.Error("tags: an empty list read back as nil")
	}
}

func probeMissing(t *testing.T, s Subject) {
	_, err := s.Probes.Probe(context.Background(), uuid.Must(uuid.NewV7()))
	if !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("want ops.ErrNotFound, got %v", err)
	}
}

func probeDuplicate(t *testing.T, s Subject) {
	p := fullProbe()
	insert(t, s, p)
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Probes.InsertProbe(ctx, p) })
	if err == nil {
		t.Fatal("a second row with the same id was stored")
	}
}

func probeCount(t *testing.T, s Subject) {
	count := func() int {
		t.Helper()
		n, err := s.Probes.CountProbes(context.Background())
		if err != nil {
			t.Fatalf("CountProbes: %v", err)
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatalf("an empty store counts %d probes", n)
	}
	insert(t, s, fullProbe())
	insert(t, s, fullProbe())
	_ = s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := s.Probes.InsertProbe(ctx, fullProbe()); err != nil {
			return err
		}
		return errBoom
	})
	if n := count(); n != 2 {
		t.Fatalf("want 2 probes (a rolled-back row is not counted), got %d", n)
	}
}

func unitCommits(t *testing.T, s Subject) {
	p := fullProbe()
	insert(t, s, p)
	get(t, s, p.ID)
}

func unitRollsBack(t *testing.T, s Subject) {
	kept, lost := fullProbe(), fullProbe()
	insert(t, s, kept)
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := s.Probes.InsertProbe(ctx, lost); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Do: want the function's error, got %v", err)
	}
	if _, err := s.Probes.Probe(context.Background(), lost.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("a failed unit's row survived (rule OP-3): %v", err)
	}
	get(t, s, kept.ID) // the row committed before is untouched
}

func unitRollsBackOnPanic(t *testing.T, s Subject) {
	lost := fullProbe()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Do swallowed the panic")
			}
		}()
		_ = s.Unit.Do(context.Background(), func(ctx context.Context) error {
			if err := s.Probes.InsertProbe(ctx, lost); err != nil {
				return err
			}
			panic("storetest: the unit's function panicked")
		})
	}()
	if _, err := s.Probes.Probe(context.Background(), lost.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("a panicking unit's row survived: %v", err)
	}
}

func unitReadsOwnWrites(t *testing.T, s Subject) {
	p := fullProbe()
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if err := s.Probes.InsertProbe(ctx, p); err != nil {
			return err
		}
		got, err := s.Probes.Probe(ctx, p.ID)
		if err != nil {
			return err
		}
		equal(t, got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
}

func probeFileRoundTrip(t *testing.T, s Subject) {
	p := fullProbe()
	insert(t, s, p)
	want := domain.ProbeFile{
		ID: uuid.Must(uuid.NewV7()), ProbeID: p.ID, Size: 3, SHA256: sha256.Sum256([]byte("abc")),
		MediaType: "text/plain; charset=utf-8", CreatedAt: time.Date(2026, 12, 12, 1, 2, 3, 456789000, time.UTC),
	}
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Files.InsertProbeFile(ctx, want) })
	if err != nil {
		t.Fatalf("InsertProbeFile: %v", err)
	}
	got, err := s.Files.ProbeFile(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("ProbeFile: %v", err)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || got.CreatedAt.Location() != time.UTC {
		t.Errorf("created_at: got %v, want %v in UTC", got.CreatedAt, want.CreatedAt)
	}
	got.CreatedAt = want.CreatedAt
	if got != want {
		t.Errorf("read back %+v, wrote %+v", got, want)
	}
}

func probeFileMissing(t *testing.T, s Subject) {
	_, err := s.Files.ProbeFile(context.Background(), uuid.Must(uuid.NewV7()))
	if !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("want ops.ErrNotFound, got %v", err)
	}
}

// blobSizes cross the chunk sizes a store is likely to use (64 KiB to 1 MiB) and their edges.
var blobSizes = []int{0, 1, 255, 64<<10 + 1, 256<<10 - 1, 256 << 10, 256<<10 + 1, 3<<20 + 7} //nolint:gochecknoglobals // a read-only list of blob sizes the suite walks

func patterned(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

func readBlob(t *testing.T, s Subject, id uuid.UUID) []byte {
	t.Helper()
	r, err := s.Blobs.OpenBlob(context.Background(), id)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	defer func() { _ = r.Close() }()
	// A small buffer, so a reader that hands out whole chunks is read in many pieces.
	got, err := io.ReadAll(iotest.OneByteReader(io.LimitReader(r, 1<<10)))
	if err != nil {
		t.Fatalf("reading the blob: %v", err)
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("reading the blob: %v", err)
	}
	return append(got, rest...)
}

func blobRoundTrip(t *testing.T, s Subject) {
	for _, size := range blobSizes {
		want := patterned(size)
		id := uuid.Must(uuid.NewV7())
		var n int64
		err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
			var err error
			n, err = s.Blobs.PutBlob(ctx, id, iotest.HalfReader(bytes.NewReader(want)))
			return err
		})
		if err != nil {
			t.Fatalf("PutBlob(%d bytes): %v", size, err)
		}
		if n != int64(size) {
			t.Errorf("PutBlob(%d bytes) says it stored %d", size, n)
		}
		if got := readBlob(t, s, id); !bytes.Equal(got, want) {
			t.Errorf("blob of %d bytes read back as %d bytes, not the same", size, len(got))
		}
	}
}

func blobMissing(t *testing.T, s Subject) {
	if got := readBlob(t, s, uuid.Must(uuid.NewV7())); len(got) != 0 {
		t.Errorf("a blob never stored read back %d bytes", len(got))
	}
}

func blobRollsBack(t *testing.T, s Subject) {
	id := uuid.Must(uuid.NewV7())
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		if _, err := s.Blobs.PutBlob(ctx, id, bytes.NewReader(patterned(300<<10))); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Do: want the function's error, got %v", err)
	}
	if got := readBlob(t, s, id); len(got) != 0 {
		t.Errorf("a failed unit's blob survived with %d bytes (rule OP-3)", len(got))
	}
}

func blobReaderError(t *testing.T, s Subject) {
	errRead := errors.New("storetest: the body broke")
	id := uuid.Must(uuid.NewV7())
	body := io.MultiReader(bytes.NewReader(patterned(300<<10)), iotest.ErrReader(errRead))
	err := s.Unit.Do(context.Background(), func(ctx context.Context) error {
		_, err := s.Blobs.PutBlob(ctx, id, body)
		return err
	})
	if !errors.Is(err, errRead) {
		t.Fatalf("PutBlob: want the reader's error, got %v", err)
	}
	if got := readBlob(t, s, id); len(got) != 0 {
		t.Errorf("a blob whose reader failed kept %d bytes", len(got))
	}
}
