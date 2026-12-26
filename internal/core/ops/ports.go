package ops

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
)

// The ports the core declares (docs/01-architecture.md section 6, rule PK-2). The composition
// root fills them; the core never reads the environment, the framework or the system clock.

// Clock answers "now". Every time the core writes or compares comes from it (rule PL-2).
type Clock interface {
	Now() time.Time
}

// IDs makes new row ids (UUIDv7 in production, a counting source in tests).
type IDs interface {
	New() uuid.UUID
}

// Secrets makes the random bytes of a new credential's secret (crypto/rand in production, a
// counting source in tests).
type Secrets interface {
	Random() [32]byte
}

// UnitOfWork runs fn atomically (SP-4): every store call made with the context fn receives
// joins one transaction, which commits when fn returns nil and rolls back otherwise. It may run
// fn again after a deadlock, so fn must have no effect outside the database (rule PL-3).
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Signal tells listeners that something was committed (SP-6): the four fields of rule E-8 and
// nothing else (RT-03). It is an allow-list, filled from a committed event by SignalOf; a field
// added here is a change of the envelope (RT-E4).
type Signal struct {
	TaskID      *uuid.UUID
	Action      string
	Seq         *int64
	TaskVersion *int64
}

// SignalOf is the signal of one committed event (E-8): its task, action, seq and the task's
// version after it, and nothing else of the event.
func SignalOf(e domain.Event) Signal {
	s := Signal{Action: e.Action, Seq: &e.Seq}
	if e.TaskID != nil {
		id := *e.TaskID
		s.TaskID = &id
	}
	if e.TaskVersion != nil {
		v := *e.TaskVersion
		s.TaskVersion = &v
	}
	return s
}

// Signals receives the signals of one committed unit of work, once, after the commit (PL-3).
// A lost signal is not a lost change (PL-4), so it returns nothing to act on.
type Signals interface {
	Committed(ctx context.Context, signals []Signal)
}

// ErrNotFound is what a store returns when no row matches.
var ErrNotFound = errors.New("store: no such row")

// TaskOrder reads and holds the one order of tasks (13.5) for the writes that place a task in it.
type TaskOrder interface {
	// LastOrdinal is the greatest ordinal, byte by byte, of the tasks with priority p, "" when
	// there are none (OR-1).
	LastOrdinal(ctx context.Context, p domain.Priority) (string, error)
	// OrdinalNext is the ordinal beside of in band p, leaving task except out: the least above of
	// when above, else the greatest below it; "" when there is none. of "" is the band's edge, so
	// it reads the band's first ordinal (above) or its last (below). task.move reads a task's
	// neighbours with it (OR-2).
	OrdinalNext(ctx context.Context, p domain.Priority, of string, above bool, except uuid.UUID) (string, error)
	// LockOrder holds the order for the unit of work of ctx. Every write that gives a task an
	// ordinal takes it before it reads one, so two writes never pick the same place (P-07
	// criterion 3), and so does every write that gives a task a new external_ref (01#7.3).
	LockOrder(ctx context.Context) error
}

// TaskStore keeps task rows (01#7.2). A task's tags travel with its row; its key is not stored
// (the core derives it from the prefix setting and the number).
type TaskStore interface {
	TaskOrder
	// NextTaskNumber takes the next number of the instance's one sequence. A number is never
	// handed out twice, even when the unit that took it rolls back (gaps are allowed).
	NextTaskNumber(ctx context.Context) (int64, error)
	// InsertTask stores a new task with its tags.
	InsertTask(ctx context.Context, t domain.Task) error
	// Task reads one task with its tags, or returns ErrNotFound. Key is left empty.
	Task(ctx context.Context, id uuid.UUID) (domain.Task, error)
	TaskLocker
	// UpdateTask writes t, its tags included, over the stored task with its id (ErrNotFound when
	// there is none). The core never changes a task's number, filer or creation time.
	UpdateTask(ctx context.Context, t domain.Task) error
	TaskFinder
	TaskCounter
	// ListTasks reads at most q.Limit tasks that q.Query matches, in its order, after q.After when
	// it is set, each with its tags; the key is left empty. The PostgreSQL store reads the page in
	// one statement, whatever its size (04#7, 01#7.5).
	ListTasks(ctx context.Context, q TaskListQuery) ([]domain.Task, error)
	// SearchTasks reads at most q.Limit tasks that q.Filter keeps and whose words hold q.Phrase,
	// best first, then in the one order, each with its tags; the key is left empty (04#7.6).
	SearchTasks(ctx context.Context, q TaskSearchQuery) ([]domain.SearchHit, error)
}

// TaskLocker reads tasks under a lock of their row, held until the unit ends (01#7.3).
type TaskLocker interface {
	// TaskForUpdate is Task with the task's row lock, held until the unit ends, so two writes of
	// one task run one after the other.
	TaskForUpdate(ctx context.Context, id uuid.UUID) (domain.Task, error)
	// LockTaskKey takes the stronger row lock that a change of the task's external_ref needs. It
	// comes before any other lock of a row, so no write asks for more than it holds (01#7.3).
	LockTaskKey(ctx context.Context, id uuid.UUID) error
	// ParentTask is Task for a task about to get a child, read once a pull of it or a change of its
	// external_ref has ended; none begins until the unit ends.
	ParentTask(ctx context.Context, id uuid.UUID) (domain.Task, error)
}

// TaskCounter counts task rows.
type TaskCounter interface {
	// CountTasks is the number of tasks not deleted.
	CountTasks(ctx context.Context) (int, error)
	// CountTasksByStatus is the number of tasks not deleted in each status; a status with none
	// may be absent.
	CountTasksByStatus(ctx context.Context) (map[domain.Status]int, error)
}

// TaskSearchQuery is a search: the phrase, the filters and how many hits at most.
type TaskSearchQuery struct {
	Phrase string
	Filter domain.TaskFilter
	Limit  int
}

// TaskFinder finds tasks by number or reference without reading them.
type TaskFinder interface {
	// TaskIDByNumber and TaskIDByExternalRef find a task's id, or return ErrNotFound.
	TaskIDByNumber(ctx context.Context, number int64) (uuid.UUID, error)
	TaskIDByExternalRef(ctx context.Context, ref string) (uuid.UUID, error)
	// NearestTaskNumbers reads the numbers of at most limit tasks not deleted, nearest to n first
	// (a tie: the lower number first), for the closest keys of a not_found (P-20 criterion 2).
	NearestTaskNumbers(ctx context.Context, n int64, limit int) ([]int64, error)
}

// TaskListQuery selects a page of tasks: domain.ListTasks is its rule.
type TaskListQuery struct {
	Query domain.TaskQuery
	After *domain.Position
	Limit int
}

// AttemptStore keeps the attempts (02#10). An attempt is never deleted: once ended it is a record.
type AttemptStore interface {
	// InsertAttempt stores a new attempt. A second open attempt of one task is refused by the store
	// (I-3).
	InsertAttempt(ctx context.Context, a domain.Attempt) error
	// Attempt reads one attempt by its id, or returns ErrNotFound.
	Attempt(ctx context.Context, id uuid.UUID) (domain.Attempt, error)
	// UpdateAttempt writes what an attempt's life changes over the stored attempt with its id: its
	// state, outcome, session fields, times, counts, lease and end. Who claimed it, for which task
	// and lane, and what it was told never change.
	UpdateAttempt(ctx context.Context, a domain.Attempt) error
	// TaskAttempts reads one task's attempts by number.
	TaskAttempts(ctx context.Context, task uuid.UUID) ([]domain.Attempt, error)
	// OpenAttempts reads the attempts not ended, oldest claim first: of the lanes named, or of every
	// lane when lanes is nil.
	OpenAttempts(ctx context.Context, lanes []string) ([]domain.Attempt, error)
	// ListAttempts reads the attempts the query keeps, oldest claim first (attempt.list, W4-05).
	ListAttempts(ctx context.Context, q AttemptQuery) ([]domain.Attempt, error)
	// ExpiredAttempts reads at most limit claimed or running attempts whose lease ran out by now,
	// soonest expiry first (CL-8).
	ExpiredAttempts(ctx context.Context, now time.Time, limit int) ([]domain.Attempt, error)
}

// ClaimQuery is what a pull asks for (CL-1, LN-1): tasks of these lanes, eligible at Now, for a
// holder of AgentKind; AnyKind leaves the agent kind out (queue.peek).
type ClaimQuery struct {
	Lanes     []string
	AgentKind *string
	AnyKind   bool
	Now       time.Time
	// Approved passes over a task that needs an approval and has none (02#11.1, PK-5).
	Approved bool
}

// Queue picks tasks for a claim (01#7.3).
type Queue interface {
	// ClaimNext locks and returns the first eligible task of q in the one order (13.5), passing over
	// a task another unit holds at this instant (CL-2); ErrNotFound when there is none.
	ClaimNext(ctx context.Context, q ClaimQuery) (uuid.UUID, error)
	// EligibleTasks reads the first limit eligible tasks of q in pull order, without locks, and how
	// many there are in all (queue.peek).
	EligibleTasks(ctx context.Context, q ClaimQuery, limit int) ([]uuid.UUID, int, error)
}

// ActorStore keeps the actors (02#3). An actor is never deleted: events point at it. The built-in
// actors (domain.BuiltinActors) are there from the first migration.
type ActorStore interface {
	// Actor and ActorByHandle read one actor, or return ErrNotFound.
	Actor(ctx context.Context, id uuid.UUID) (domain.Actor, error)
	ActorByHandle(ctx context.Context, handle string) (domain.Actor, error)
	// Actors reads every actor, by handle.
	Actors(ctx context.Context) ([]domain.Actor, error)
	// PutActor stores a, as a new actor or in place of the one with its id; the handle and
	// is_owner of a stored actor never change.
	PutActor(ctx context.Context, a domain.Actor) error
}

// CredentialStore keeps the credentials (04#3.1). A credential is never deleted, and what it was
// issued with never changes: only last_used_at and the revocation are written again.
type CredentialStore interface {
	// Credential and CredentialByHash read one credential, or return ErrNotFound.
	Credential(ctx context.Context, id uuid.UUID) (domain.Credential, error)
	CredentialByHash(ctx context.Context, secretHash string) (domain.Credential, error)
	// Credentials reads the credentials newest first: every one, or the actor's own when actor
	// is not nil.
	Credentials(ctx context.Context, actor *uuid.UUID) ([]domain.Credential, error)
	// PutCredential stores c, as a new credential or in place of the one with its id (only its
	// last_used_at and revocation change).
	PutCredential(ctx context.Context, c domain.Credential) error
	// TouchCredential sets last_used_at to at, unless it is at or after at already.
	TouchCredential(ctx context.Context, id uuid.UUID, at time.Time) error
}

// LaneStore keeps the lanes (02#6). A lane is never deleted; the built-in lane any is there from
// the first migration.
type LaneStore interface {
	// Lanes reads every lane, archived ones too, by position and then key.
	Lanes(ctx context.Context) ([]domain.Lane, error)
	// PutLane stores l, as a new lane or in place of the one with its id; a key never changes.
	PutLane(ctx context.Context, l domain.Lane) error
	// LockLanes holds the lanes for the unit of work of ctx, so a rule over several lanes (LN-3)
	// is decided on lanes no other unit is changing.
	LockLanes(ctx context.Context) error
}

// ViewStore keeps the saved views (07#8): the three built-in ones the migration writes, and the
// owner's.
type ViewStore interface {
	// Views reads every view, hidden ones too, by position and then name.
	Views(ctx context.Context) ([]domain.View, error)
	// PutView stores v, as a new view or in place of the one with its id.
	PutView(ctx context.Context, v domain.View) error
	// DeleteView removes the view with id; a built-in view is never removed.
	DeleteView(ctx context.Context, id uuid.UUID) error
	// LockViews holds the views for the unit of work of ctx, so a rule over several views (one
	// name, one default) is decided on views no other unit is changing.
	LockViews(ctx context.Context) error
}

// RunStore keeps the scheduled runs (02#22). No task, attempt or queue read touches them (RU-1).
type RunStore interface {
	// Run and FindRun read one run, or return ErrNotFound.
	Run(ctx context.Context, id uuid.UUID) (domain.ScheduledRun, error)
	FindRun(ctx context.Context, reporter uuid.UUID, source, runID string) (domain.ScheduledRun, error)
	// PutRun stores r, as a new run or over the one with its id. A stored run that has ended, or
	// whose seq is not lower than r's, is left as it is (RU-3, RU-4).
	PutRun(ctx context.Context, r domain.ScheduledRun) error
	// RedactRun writes r's job, title, model and outcome over the stored run with its id, ended or
	// not (E-7). ErrNotFound when there is none.
	RedactRun(ctx context.Context, r domain.ScheduledRun) error
	// ListRuns reads at most q.Limit runs that q matches, newest start first, then by id.
	ListRuns(ctx context.Context, q RunQuery) ([]domain.ScheduledRun, error)
	// LastRunReport is when the source (nil: any) last had a report applied, or ErrNotFound.
	LastRunReport(ctx context.Context, source *string) (time.Time, error)
	// LockRuns holds the runs for the unit of work of ctx, so first reports of one run queue up.
	LockRuns(ctx context.Context) error
}

// RunQuery selects a page of runs: of the source when set, of the states named (every one when
// none), that ended at or after EndedFrom and before EndedBefore when set, after the run the page
// before ended with.
type RunQuery struct {
	Source                 *string
	States                 []domain.RunState
	EndedFrom, EndedBefore *time.Time
	After                  *domain.ScheduledRun
	Limit                  int
}

// TagStore keeps the tags (02#6). A tag is created the first time a task uses it.
type TagStore interface {
	// Tag reads one tag by name, or returns ErrNotFound.
	Tag(ctx context.Context, name string) (domain.Tag, error)
	// Tags reads at most q.Limit tags whose name sorts after q.After, by name, with their use.
	Tags(ctx context.Context, q TagQuery) ([]TagUse, error)
	// PutTag stores t in place of the tag with its id; a name never changes.
	PutTag(ctx context.Context, t domain.Tag) error
	// AddTags stores each tag whose name is not there yet, and leaves the others alone.
	AddTags(ctx context.Context, tags []domain.Tag) error
}

// AttachmentStore keeps the attachments (02#9). An attachment is never deleted: removal sets
// removed_at, and the row and its bytes stay.
type AttachmentStore interface {
	// InsertAttachment stores a new attachment.
	InsertAttachment(ctx context.Context, a domain.Attachment) error
	// Attachment reads one attachment by its id, or returns ErrNotFound.
	Attachment(ctx context.Context, id uuid.UUID) (domain.Attachment, error)
	// UpdateAttachment writes a's role, title, description and removal over the stored attachment
	// with its id (ErrNotFound when there is none); nothing else of an attachment changes.
	UpdateAttachment(ctx context.Context, a domain.Attachment) error
	// TaskAttachments reads one task's attachments, removed ones too, oldest first.
	TaskAttachments(ctx context.Context, task uuid.UUID) ([]domain.Attachment, error)
	// ListAttachments reads at most q.Limit of one task's attachments that q matches, oldest first
	// (created_at, then id), after q.After when it is set, in one statement.
	ListAttachments(ctx context.Context, q AttachmentQuery) ([]domain.Attachment, error)
	// TaskFile reads the task's file whose checksum is sha256, or returns ErrNotFound (AT-2).
	TaskFile(ctx context.Context, task uuid.UUID, sha256 string) (domain.Attachment, error)
	// FileBytes is the size of every stored file added up, removed ones included, since their
	// bytes stay (attachments.max_total_bytes); a redacted file's bytes are gone.
	FileBytes(ctx context.Context) (int64, error)
	// RedactAttachment writes a's text fields and RedactedAt over the stored attachment (E-7); when
	// RedactedAt is set, the file's bytes are deleted. ErrNotFound when there is none.
	RedactAttachment(ctx context.Context, a domain.Attachment) error
}

// AttachmentQuery selects a page of one task's attachments: of the kind and role when set, the
// removed ones only when Removed, after the attachment the page before ended with.
type AttachmentQuery struct {
	Task       uuid.UUID
	Kind, Role *string
	Removed    bool
	After      *domain.Attachment
	Limit      int
}

// Blobs keeps file bytes (01#8, the blob port: put a stream, open a stream). Memory per transfer
// stays a few chunks, whatever the file's size.
type Blobs interface {
	// PutBlob stores what r yields until EOF under id, as a stream, inside the unit of work of ctx,
	// and returns how many bytes it stored. An error from r ends it with that error.
	PutBlob(ctx context.Context, id uuid.UUID, r io.Reader) (int64, error)
	// OpenBlob streams the bytes stored under id. Bytes are read as the reader is read, on ctx; an
	// id with nothing stored reads as empty.
	OpenBlob(ctx context.Context, id uuid.UUID) (io.ReadCloser, error)
}

// CommentStore keeps the comments (02#8). A comment is never deleted (CM-3).
type CommentStore interface {
	// InsertComment stores a new comment.
	InsertComment(ctx context.Context, c domain.Comment) error
	// Comment reads one comment by its id, or returns ErrNotFound.
	Comment(ctx context.Context, id uuid.UUID) (domain.Comment, error)
	// UpdateComment stores an edited comment's body, edited_at and version.
	UpdateComment(ctx context.Context, c domain.Comment) error
	// TaskComments reads at most q.Limit of one task's comments that q matches, oldest first
	// (created_at, then id), after q.After when it is set, in one statement.
	TaskComments(ctx context.Context, q CommentQuery) ([]domain.Comment, error)
	// LastComments reads one task's last n comments (at most PageMax), oldest first (created_at,
	// then id): the summary view's notes (P-20).
	LastComments(ctx context.Context, task uuid.UUID, n int) ([]domain.Comment, error)
	// RedactComment writes c's body over the stored comment with its id (E-7), the one change of a
	// comment; ErrNotFound when there is none.
	RedactComment(ctx context.Context, c domain.Comment) error
}

// CommentQuery selects a page of one task's comments: of the kinds named (every kind when none),
// added later than Since when it is set, oldest first or Newest first, and after the comment the
// page before ended with, in that order.
type CommentQuery struct {
	Task   uuid.UUID
	Kinds  []string
	Since  *time.Time
	Newest bool
	After  *domain.Comment
	Limit  int

	// Attempt keeps only the comments written while working it.
	Attempt *uuid.UUID
}

// TagQuery selects a page of tags by name.
type TagQuery struct {
	After string
	Limit int
}

// TagUse is a tag and how many tasks hold it.
type TagUse struct {
	Tag  domain.Tag
	Uses int
}

// LinkStore keeps the links between tasks (02#7).
type LinkStore interface {
	// InsertLink stores a new link.
	InsertLink(ctx context.Context, l domain.Link) error
	// Link reads one link by its id, or returns ErrNotFound.
	Link(ctx context.Context, id uuid.UUID) (domain.Link, error)
	// FindLink reads the link of kind from one task to another, or returns ErrNotFound.
	FindLink(ctx context.Context, from, to uuid.UUID, kind string) (domain.Link, error)
	// DeleteLink removes a link (LK-4).
	DeleteLink(ctx context.Context, id uuid.UUID) error
	// TaskLinks reads a task's links from either end, oldest first.
	TaskLinks(ctx context.Context, task uuid.UUID) ([]domain.Link, error)
	// DependsOn reads the depends_on links out of one task.
	DependsOn(ctx context.Context, task uuid.UUID) ([]domain.Link, error)
	// DependsOnOf reads the depends_on links out of any of tasks, by the task they leave, then the
	// task they point at: one read for a page of flags (W6-04).
	DependsOnOf(ctx context.Context, tasks []uuid.UUID) ([]domain.Link, error)
	// LockGraph takes the instance's graph lock until the unit of work ends (01#7.3), so two
	// graph edits cannot each pass the cycle check and together close a loop (I-13).
	LockGraph(ctx context.Context) error
}

// EventStore keeps the audit events (02#12). Nothing changes or removes one (E-3).
type EventStore interface {
	// AppendEvent gives e the next seq, stores it and, for an event about a task, sets the
	// task's last_event_seq to it; it returns the seq. It must run inside a unit of work, as the
	// last write of it: the counter stays taken until the commit, so units that write events
	// commit in seq order and seq has no gaps (AR-08).
	AppendEvent(ctx context.Context, e domain.Event) (int64, error)
	// Events returns, in seq order, at most q.Limit events that match q.
	Events(ctx context.Context, q EventQuery) ([]domain.Event, error)
	// HighWaterSeq is the highest seq committed: every event up to it can be read (04#7.5).
	HighWaterSeq(ctx context.Context) (int64, error)
	// RedactEvents replaces every value of field with domain.RedactedMarker in the events about
	// the row of entity with id (E-7), a null value left null: the one change an event takes.
	RedactEvents(ctx context.Context, entity domain.Entity, id uuid.UUID, field string) error
	// StatusMoves are the status events of the live tasks q selects, by task id, each task's
	// oldest first (07#10, E-6), each task marked Parent when it is a group or has live children
	// (DV-10). The event that files a task moves from domain.StatusNew.
	StatusMoves(ctx context.Context, q MoveQuery) ([]TaskMoves, error)
}

// MoveQuery selects the tasks whose status moves are read: those with a move out of a status at
// or after ExitedSince (zero: any), and of Tasks (nil: any).
type MoveQuery struct {
	ExitedSince time.Time
	Tasks       []uuid.UUID
}

// TaskMoves is one task's status moves, oldest first.
type TaskMoves struct {
	Task   uuid.UUID
	Parent bool
	Moves  []flow.Move
}

// EventQuery selects events: seq above After and at most Through, and the filters that are set.
type EventQuery struct {
	After, Through int64
	Limit          int
	TaskID         *uuid.UUID
	Action         *string
	Entity         *domain.Entity
}

// IdempotencyRecord is what Ergon remembers of a write sent with a key (04#4): which operation,
// a fingerprint of its input and the answer to replay. A key belongs to one actor (IK-3).
type IdempotencyRecord struct {
	Actor       uuid.UUID
	Key         string
	Operation   string
	Fingerprint [32]byte
	Answer      []byte
	CreatedAt   time.Time
}

// IdempotencyStore keeps the idempotency records.
type IdempotencyStore interface {
	// TryLockIdempotencyKey takes the key's lock for the unit of work of ctx, without waiting:
	// false means a unit that is still running holds it (IK-5).
	TryLockIdempotencyKey(ctx context.Context, actor uuid.UUID, key string) (bool, error)
	// IdempotencyRecord reads the record of the actor's key, or returns ErrNotFound.
	IdempotencyRecord(ctx context.Context, actor uuid.UUID, key string) (IdempotencyRecord, error)
	// PutIdempotencyRecord stores r, in place of an earlier record of the same actor and key.
	PutIdempotencyRecord(ctx context.Context, r IdempotencyRecord) error
	// DeleteIdempotencyRecords deletes at most limit records created at or before through, oldest
	// first, and returns how many; one that a running call holds is left for the next time.
	DeleteIdempotencyRecords(ctx context.Context, through time.Time, limit int) (int, error)
}

// StoredSetting is a setting that was set: its key, its JSON value and when it was set.
type StoredSetting struct {
	Key       string
	Value     json.RawMessage
	UpdatedAt time.Time
}

// SettingStore keeps the settings of 02#18 that were set; a setting never set has its default.
type SettingStore interface {
	// Setting reads a setting's JSON value, or returns ErrNotFound when it was never set.
	Setting(ctx context.Context, key string) (json.RawMessage, error)
	// Settings reads every setting that was set, by key.
	Settings(ctx context.Context) ([]StoredSetting, error)
	// PutSetting stores a setting's value as of at.
	PutSetting(ctx context.Context, key string, value json.RawMessage, at time.Time) error
}

// MediaTypes names a file's media type from its first bytes (01#4's media sniffer). The standard
// library's detector lives in net/http, so the composition root passes it in.
type MediaTypes interface {
	MediaType(head []byte) string
}

// MediaTypeFunc is a function as MediaTypes.
type MediaTypeFunc func(head []byte) string

// MediaType calls f.
func (f MediaTypeFunc) MediaType(head []byte) string { return f(head) }

// QuestionStore keeps the questions (02#11). A question is never deleted: an answer or a
// withdrawal closes it.
type QuestionStore interface {
	// NextQuestionNumber takes the next number of the instance's one sequence of questions; a number
	// is never handed out twice (RF-09).
	NextQuestionNumber(ctx context.Context) (int64, error)
	// InsertQuestion stores a new question.
	InsertQuestion(ctx context.Context, q domain.Question) error
	// Question reads one question by its id, or returns ErrNotFound. Key is left empty.
	Question(ctx context.Context, id uuid.UUID) (domain.Question, error)
	// QuestionIDByNumber finds a question's id by its number, or returns ErrNotFound.
	QuestionIDByNumber(ctx context.Context, number int64) (uuid.UUID, error)
	// UpdateQuestion writes what an answer or a withdrawal changes over the stored question with its
	// id: state, answer, chosen option, who answered and when, the revision, the note and closed_at.
	UpdateQuestion(ctx context.Context, q domain.Question) error
	// TaskQuestions reads one task's questions by number.
	TaskQuestions(ctx context.Context, task uuid.UUID) ([]domain.Question, error)
	// ListQuestions reads at most q.Limit questions that q.Filter keeps, by number, after q.After.
	ListQuestions(ctx context.Context, q QuestionQuery) ([]domain.Question, error)
}

// QuestionQuery selects a page of questions: the filter, after the number the page before ended
// with (0 for the first page), at most Limit.
type QuestionQuery struct {
	Filter domain.QuestionFilter
	After  int64
	Limit  int
}

// PasskeyStore holds the owner's passkeys and the challenges Ergon gave out (02#11.1). Its calls run
// inside a unit of work.
type PasskeyStore interface {
	// PutPasskey stores a new passkey, or the counter, last use and removal of a stored one.
	PutPasskey(ctx context.Context, k domain.Passkey) error
	// Passkeys reads every passkey, removed ones too, oldest first, and locks them for the unit.
	Passkeys(ctx context.Context) ([]domain.Passkey, error)
	// InsertPasskeyChallenge stores a new challenge.
	InsertPasskeyChallenge(ctx context.Context, c domain.PasskeyChallenge) error
	// PasskeyChallenge reads one challenge, used or not, and locks it, or returns ErrNotFound.
	PasskeyChallenge(ctx context.Context, challenge []byte) (domain.PasskeyChallenge, error)
	// UsePasskeyChallenge marks the challenge used by the passkey at now, or returns ErrNotFound when it
	// is not there or was used before.
	UsePasskeyChallenge(ctx context.Context, challenge []byte, passkey uuid.UUID, now time.Time) error
	// DropPasskeyChallenges deletes the unused challenges of op that end at until or before.
	DropPasskeyChallenges(ctx context.Context, op string, until time.Time) error
}
