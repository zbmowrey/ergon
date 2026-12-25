package memory

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Store holds rows in maps. It is also its own unit of work: units run one at a time, and a
// unit whose function fails leaves the rows as they were before it began. The task number
// sequence is outside the rows, so a number is never handed out twice (as a database sequence).
type Store struct {
	unit sync.Mutex // one unit of work at a time
	mu   sync.Mutex // guards rows and number

	rows           rows
	number         int64
	questionNumber int64
}

// rows is everything a unit of work may roll back.
type rows struct {
	tasks  map[uuid.UUID]domain.Task
	actors map[uuid.UUID]domain.Actor
	lanes  map[uuid.UUID]domain.Lane
	tags   map[string]domain.Tag
	// attachments are kept in the order they were added; blobs are a file's bytes by id.
	attachments []domain.Attachment
	blobs       map[uuid.UUID][]byte
	// links are kept in the order they were added.
	links []domain.Link
	// comments are kept in the order they were added.
	comments []domain.Comment
	// attempts are kept in the order they were claimed.
	attempts []domain.Attempt
	// questions are kept in the order they were asked.
	questions []domain.Question
	events    []domain.Event // in seq order: events[i].Seq is i+1
	keys      map[keyOf]ops.IdempotencyRecord
	settings  map[string]ops.StoredSetting
	// credentials are kept by id (04#3.1).
	credentials map[uuid.UUID]domain.Credential
	// views are kept by id (07#8).
	views map[uuid.UUID]domain.View
	// runs are kept in the order they were first reported (02#22).
	runs []domain.ScheduledRun
	// passkeys and challenges are kept in the order they were added (02#11.1).
	passkeys   []domain.Passkey
	challenges []domain.PasskeyChallenge
}

type keyOf struct {
	actor uuid.UUID
	key   string
}

// clone copies the maps and the event list; the values in them are never changed in place.
func (r rows) clone() rows {
	return rows{
		tasks: maps.Clone(r.tasks), actors: maps.Clone(r.actors), lanes: maps.Clone(r.lanes), tags: maps.Clone(r.tags), attachments: slices.Clone(r.attachments), blobs: maps.Clone(r.blobs), links: slices.Clone(r.links), comments: slices.Clone(r.comments), attempts: slices.Clone(r.attempts), questions: slices.Clone(r.questions), events: slices.Clone(r.events), keys: maps.Clone(r.keys),
		settings: maps.Clone(r.settings), credentials: maps.Clone(r.credentials), views: maps.Clone(r.views), runs: slices.Clone(r.runs),
		passkeys: slices.Clone(r.passkeys), challenges: slices.Clone(r.challenges),
	}
}

// New returns a store with no rows but the built-in ones the first migrations write.
func New() *Store {
	s := &Store{rows: rows{
		tasks: map[uuid.UUID]domain.Task{}, actors: map[uuid.UUID]domain.Actor{},
		lanes: map[uuid.UUID]domain.Lane{}, tags: map[string]domain.Tag{},
		keys: map[keyOf]ops.IdempotencyRecord{}, settings: map[string]ops.StoredSetting{},
		credentials: map[uuid.UUID]domain.Credential{}, blobs: map[uuid.UUID][]byte{},
		views: map[uuid.UUID]domain.View{},
	}}
	for _, a := range append(domain.BuiltinActors(builtAt), domain.SmokeActor(builtAt)) {
		s.rows.actors[a.ID] = a
	}
	anyLane := domain.BuiltinLane()
	s.rows.lanes[anyLane.ID] = anyLane
	for _, v := range domain.BuiltinViews(domain.ViewsBuiltAt()) {
		s.rows.views[v.ID] = v
	}
	return s
}

// builtAt is when a memory store's built-in rows were written: a fixed time, as a test wants.
var builtAt = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // a fixed time; time.Time cannot be a const

var (
	_ ops.UnitOfWork       = (*Store)(nil)
	_ ops.TaskStore        = (*Store)(nil)
	_ ops.ActorStore       = (*Store)(nil)
	_ ops.LaneStore        = (*Store)(nil)
	_ ops.TagStore         = (*Store)(nil)
	_ ops.EventStore       = (*Store)(nil)
	_ ops.IdempotencyStore = (*Store)(nil)
	_ ops.SettingStore     = (*Store)(nil)
	_ ops.CredentialStore  = (*Store)(nil)
	_ ops.ViewStore        = (*Store)(nil)
	_ ops.RunStore         = (*Store)(nil)
)

type unitKey struct{}

// Do runs fn atomically: on an error or a panic every change fn made is undone.
func (s *Store) Do(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if ctx.Value(unitKey{}) == s {
		return fn(ctx)
	}
	s.unit.Lock()
	defer s.unit.Unlock()

	s.mu.Lock()
	saved := s.rows.clone()
	s.mu.Unlock()
	restore := func() {
		s.mu.Lock()
		s.rows = saved
		s.mu.Unlock()
	}
	defer func() {
		if p := recover(); p != nil {
			restore()
			panic(p)
		}
	}()
	if err := fn(context.WithValue(ctx, unitKey{}, s)); err != nil {
		restore()
		return err
	}
	return nil
}

// ErrDuplicate is returned for a second row with an id that exists.
var ErrDuplicate = errors.New("memory: duplicate key")
