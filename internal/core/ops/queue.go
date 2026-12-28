package ops

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The queue's operations (02#16): queue.claim gives a consumer a task and a lease (CL-1 to CL-5,
// T-05); queue.peek shows what a claim would take, claiming nothing.
const (
	OpQueueClaim = domain.OpQueueClaim
	OpQueuePeek  = domain.OpQueuePeek
)

// PeekDefault and PeekMax are queue.peek's next tasks per lane (05#9.2).
const (
	PeekDefault = 5
	PeekMax     = 20
)

// QueueClaim is what queue.claim takes: a lane (required unless a task is named, CL-3), whether a
// lane's accepts_from may serve (LN-2), the task to claim by id or key, the holder's handle when a
// dispatcher claims for a worker (CL-5), and the attempt's session fields (04#3.3: the body wins).
type QueueClaim struct {
	Lane            *string `json:"lane,omitempty"`
	IncludeAccepted bool    `json:"include_accepted,omitempty"`
	Task            *string `json:"task,omitempty"`
	Holder          *string `json:"holder,omitempty"`
	WorkerLabel     *string `json:"worker_label,omitempty"`
	SessionRef      *string `json:"session_ref,omitempty"`
	Model           *string `json:"model,omitempty"`
	Reason          *string `json:"reason,omitempty"`
	// MaxBytes is the claim's bundle budget (task.bundle's max_bytes); it is not part of the claim.
	MaxBytes int `json:"-"`
	// CutBundle applies the requested wire format's budget before saving a receipt.
	CutBundle func(BundleRead, domain.Surface) domain.Bundle `json:"-"`
}

// LeaseTerms is what a holder must keep (CL-4): when the lease runs out, the heartbeat interval to
// keep and when a silent holder reads as late.
type LeaseTerms struct {
	ExpiresAt        *time.Time `json:"expires_at"`
	HeartbeatSeconds int64      `json:"heartbeat_seconds"`
	LateAfterSeconds int64      `json:"late_after_seconds"`
}

// AttemptView is an attempt as the surfaces show it (05#6 AttemptView): its row, the actors by
// handle and the lease state the clock reads.
type AttemptView struct {
	Attempt          domain.Attempt    `json:"attempt"`
	Holder           string            `json:"holder"`
	ClaimedBy        string            `json:"claimed_by"`
	EndedBy          *string           `json:"ended_by,omitempty"`
	LeaseState       domain.LeaseState `json:"lease_state"`
	HeartbeatSeconds int64             `json:"heartbeat_seconds"`
}

// ClaimAnswer is queue.claim's answer: the attempt, its task, the lease and the bundle; or, with
// nothing to claim, claimed false with how many ready tasks of the lane wait, by what they wait on
// (C-02 criterion 5). Accepted says the task came from a lane the claim's lane accepts from (LN-2).
type ClaimAnswer struct {
	Claimed  bool           `json:"claimed"`
	Accepted bool           `json:"accepted,omitempty"`
	Waiting  map[string]int `json:"waiting,omitempty"`
	Attempt  *AttemptView   `json:"attempt,omitempty"`
	Task     *domain.Task   `json:"task,omitempty"`
	Lease    *LeaseTerms    `json:"lease,omitempty"`
	// Older receipts and callers without bundle access have no snapshot.
	Bundle *BundleRead `json:"bundle,omitempty"`
}

// ClaimTask is queue.claim (T-05): the first eligible task of the lane, or the task named, now
// claimed with a new attempt and a lease, and its context bundle (CL-4). A pull that finds nothing
// is an answer, not a refusal (CL-2).
func (c *Core) ClaimTask(ctx context.Context, caller domain.Caller, in QueueClaim) (ClaimAnswer, error) {
	var replay bool
	if caller.Replayed == nil {
		caller.Replayed = &replay
	}
	out, err := write(ctx, c, caller, writeOp[QueueClaim, ClaimAnswer]{
		op: OpQueueClaim, in: in, validate: func(in QueueClaim) error {
			if err := checkClaim(in); err != nil {
				return err
			}
			_, err := bundleBudget(caller.Surface, in.MaxBytes)
			return err
		},
		// A named claim reads the task's children, so it is under the graph lock as filing one is (PC-3).
		body: underGraph(c, func(in QueueClaim) bool { return in.Task != nil }, func(ctx context.Context, in QueueClaim, now time.Time) (ClaimAnswer, []effect, error) {
			return c.claim(ctx, caller, in, now)
		}),
		snapshot: func(ctx context.Context, out *ClaimAnswer) error {
			return c.claimSnapshot(ctx, caller, in, out)
		},
	})
	if err != nil || !out.Claimed {
		return out, err
	}
	if out.Attempt != nil {
		// JSON null decodes to a nonempty RawMessage. A fresh claim has no usage.
		if string(out.Attempt.Attempt.Detail) == "null" {
			out.Attempt.Attempt.Detail = nil
		}
		slog.InfoContext(ctx, "attempt: claimed", "task_id", out.Attempt.Attempt.TaskID.String(), "attempt_id", out.Attempt.Attempt.ID.String(), "lane", out.Attempt.Attempt.Lane)
	}
	if err := c.trimReplay(ctx, caller, in, &out); err != nil {
		return ClaimAnswer{}, err
	}
	return out, nil
}

// claimSnapshot reads after event sequencing, inside the claim transaction (IK-4).
func (c *Core) claimSnapshot(ctx context.Context, caller domain.Caller, in QueueClaim, out *ClaimAnswer) error {
	if !out.Claimed {
		return nil
	}
	b, err := c.ReadBundle(ctx, caller, TaskBundle{Task: out.Task.ID.String(), MaxBytes: in.MaxBytes})
	if r, ok := domain.RefusalOf(err); ok && r.Code == domain.CodeForbidden {
		return nil
	}
	if err != nil {
		return err
	}
	if caller.IdempotencyKey != "" {
		if in.CutBundle != nil {
			b.Bundle = in.CutBundle(b, caller.Surface)
		} else {
			b.Bundle = domain.CutBundle(b.Bundle, b.Budget, bundleSize)
		}
	}
	out.Bundle = &b
	return nil
}

// bundleSize is a bundle's length as JSON; one that cannot be encoded fits no budget.
func bundleSize(bundle domain.Bundle) int { return jsonSize(bundle) }

func jsonSize(v any) int {
	data, err := json.Marshal(v)
	if err != nil {
		return math.MaxInt
	}
	return len(data)
}

// trimReplay holds a replayed claim's bundle to what the caller may read and asked for now. A
// replay may use a token with narrower scopes. Never substitute live task data.
func (c *Core) trimReplay(ctx context.Context, caller domain.Caller, in QueueClaim, out *ClaimAnswer) error {
	if !*caller.Replayed || out.Bundle == nil {
		return nil
	}
	if err := c.authorize(ctx, caller, OpTaskBundle); err != nil {
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeForbidden {
			return err
		}
		out.Bundle = nil
		return nil
	}
	budget, _ := bundleBudget(caller.Surface, in.MaxBytes)
	out.Bundle.Budget = min(out.Bundle.Budget, budget)
	return nil
}

// checkClaim is queue.claim's pure validation: a lane or a task, and session fields of one line
// that the attempt can keep.
func checkClaim(in QueueClaim) error {
	var p []domain.FieldProblem
	if in.Lane == nil && in.Task == nil {
		p = append(p, domain.FieldProblem{Field: InheritLane, Code: domain.FieldRequired, Problem: "is required unless a task is named (CL-3)"})
	}
	for name, v := range map[string]*string{"worker_label": in.WorkerLabel, "session_ref": in.SessionRef, "model": in.Model, "holder": in.Holder} {
		if v != nil && (strings.TrimSpace(*v) == "" || len(*v) > domain.SessionMax || strings.ContainsAny(*v, "\n\r")) {
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldMalformed, Problem: "must be one line of 1 to 200 characters"})
		}
	}
	if len(p) == 0 {
		return domain.CheckReason(in.Reason) // every write takes a reason (OP-7)
	}
	slices.SortFunc(p, func(a, b domain.FieldProblem) int { return strings.Compare(a.Field, b.Field) })
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the claim is not valid", Fields: p}
}

// claim is queue.claim's body, in the unit of work: the holder, the lane, the task (pulled or
// named), then the attempt and the move.
func (c *Core) claim(ctx context.Context, caller domain.Caller, in QueueClaim, now time.Time) (ClaimAnswer, []effect, error) {
	holder, err := c.claimHolder(ctx, caller, in.Holder)
	if err != nil {
		return ClaimAnswer{}, nil, err
	}
	lane, err := c.claimLane(ctx, in.Lane)
	if err != nil {
		return ClaimAnswer{}, nil, err
	}
	var (
		t        domain.Task
		accepted bool
		s        = claimScope{lane: lane, includeAccepted: in.IncludeAccepted, holder: holder, now: now}
	)
	if in.Task != nil {
		t, err = c.claimNamed(ctx, *in.Task, s)
	} else {
		var found bool
		t, accepted, found, err = c.pull(ctx, *lane, in.IncludeAccepted, holder, now)
		if err == nil && !found {
			waiting, werr := c.waiting(ctx, *lane, now)
			return ClaimAnswer{Waiting: waiting}, nil, werr
		}
	}
	if err != nil {
		return ClaimAnswer{}, nil, err
	}
	ans, effects, err := c.claimTask(ctx, caller, in, t, s)
	ans.Accepted = accepted
	return ans, effects, err
}

// claimHolder is CL-5: the caller holds its own claim; naming another actor needs dispatch.
func (c *Core) claimHolder(ctx context.Context, caller domain.Caller, handle *string) (domain.Actor, error) {
	me, err := c.ports.Actors.Actor(ctx, caller.ActorID)
	if err != nil {
		return me, err
	}
	if handle == nil || *handle == me.Handle {
		// A claim for oneself needs consume; dispatch alone only names another holder (CL-5).
		if !me.Can(domain.CapConsume) || (caller.Scopes != nil && !slices.Contains(caller.Scopes, domain.CapConsume)) {
			return domain.Actor{}, &domain.RefusalError{
				Code: domain.CodeForbidden, Capability: domain.CapConsume, Detail: "claiming for yourself needs the consume capability; a dispatcher names the holder (CL-5)",
			}
		}
		return me, heldRefusal(me)
	}
	if !me.Can(domain.CapDispatch) || (caller.Scopes != nil && !slices.Contains(caller.Scopes, domain.CapDispatch)) {
		return domain.Actor{}, &domain.RefusalError{
			Code: domain.CodeForbidden, Capability: domain.CapDispatch, Detail: "claiming for another holder needs the dispatch capability (CL-5)",
		}
	}
	h, err := c.actorByHandle(ctx, *handle, true)
	if err != nil {
		return domain.Actor{}, err
	}
	if h.DisabledAt != nil {
		return domain.Actor{}, claimField("holder", domain.FieldNoSuchRow, "names a disabled actor")
	}
	return *h, heldRefusal(*h)
}

// heldRefusal is C-18 criterion 1: nothing is claimed for a held worker, and the refusal says why.
func heldRefusal(a domain.Actor) error {
	if a.HeldAt == nil {
		return nil
	}
	reason := ""
	if a.HeldReason != nil {
		reason = *a.HeldReason
	}
	return &domain.RefusalError{Code: domain.CodeActorHeld, Detail: a.Handle + " is held: " + reason, HeldReason: reason}
}

// claimLane finds the lane asked for; a lane that does not exist or is archived is refused with
// the lanes that can be asked for (C-01 criterion 5).
func (c *Core) claimLane(ctx context.Context, key *string) (*domain.Lane, error) {
	if key == nil {
		return nil, nil //nolint:nilnil // a claim by id names no lane
	}
	lanes, err := c.ports.Lanes.Lanes(ctx)
	if err != nil {
		return nil, err
	}
	var valid []string
	for _, l := range lanes {
		if l.ArchivedAt != nil {
			continue
		}
		if l.Key == *key {
			return &l, nil
		}
		valid = append(valid, l.Key)
	}
	return nil, claimField("lane", domain.FieldNoSuchRow, "is not a lane that gives claims; the lanes are "+strings.Join(valid, ", "))
}

// pull is CL-2 and LN-2: the first eligible task of the lane and any, or when none and the claim
// says include_accepted, of the lanes it accepts from.
func (c *Core) pull(ctx context.Context, l domain.Lane, includeAccepted bool, holder domain.Actor, now time.Time) (domain.Task, bool, bool, error) {
	q := ClaimQuery{Lanes: []string{l.Key, domain.LaneAny}, AgentKind: holder.AgentKind, Now: now, Approved: true}
	id, err := c.ports.Queue.ClaimNext(ctx, q)
	accepted := false
	if errors.Is(err, ErrNotFound) && includeAccepted && len(l.AcceptsFrom) > 0 {
		q.Lanes, accepted = l.AcceptsFrom, true
		id, err = c.ports.Queue.ClaimNext(ctx, q)
	}
	if errors.Is(err, ErrNotFound) {
		return domain.Task{}, false, false, nil
	}
	if err != nil {
		return domain.Task{}, false, false, err
	}
	t, err := c.ports.Tasks.Task(ctx, id) // ClaimNext holds its row lock
	return t, accepted, true, err
}

// claimNamed is CL-3: the task named, locked; refused task_held while someone holds it, or
// not_eligible with what is in the way.
func (c *Core) claimNamed(ctx context.Context, ref string, s claimScope) (domain.Task, error) {
	t, err := c.taskForUpdate(ctx, ref)
	if err != nil {
		return t, err
	}
	if t.CurrentAttemptID != nil {
		a, aerr := c.ports.Attempts.Attempt(ctx, *t.CurrentAttemptID)
		if aerr != nil {
			return t, aerr
		}
		return t, domain.TaskHeldError("someone else holds the task", c.handleOf(ctx, a.Holder), &a)
	}
	facts, err := c.eligibilityFacts(ctx, &t)
	if err != nil {
		return t, err
	}
	because := domain.NotEligibleBecause(&t, facts, s.now)
	if fits, _ := domain.LaneFits(t.Lane, deref(s.lane), s.includeAccepted); s.lane != nil && !fits {
		because = append(because, domain.NotEligibleLane)
	}
	if !domain.AgentKindFits(&t, s.holder.AgentKind) {
		because = append(because, domain.NotEligibleAgentKind)
	}
	if len(because) > 0 {
		return t, domain.NotEligibleError(because)
	}
	return t, nil
}

// claimScope is what a claim is made under: the lane it names, whether the lanes it accepts from
// count, the holder and the time.
type claimScope struct {
	lane            *domain.Lane
	includeAccepted bool
	holder          domain.Actor
	now             time.Time
}

// claimTask creates the attempt and moves t to claimed, with one event (T-05, CL-4).
func (c *Core) claimTask(ctx context.Context, caller domain.Caller, in QueueClaim, t domain.Task, s claimScope) (ClaimAnswer, []effect, error) {
	lane, holder, now := s.lane, s.holder, s.now
	step, err := domain.Transit(&t, domain.Move{Op: OpQueueClaim})
	if err != nil {
		return ClaimAnswer{}, nil, err
	}
	terms, err := c.leaseTerms(ctx, deref(t.Lane))
	if err != nil {
		return ClaimAnswer{}, nil, err
	}
	a := c.newAttempt(caller, in, &t, holder, now)
	if lane != nil {
		a.Lane = lane.Key
	}
	a.Renew(now, terms.lease)
	a.LastHeartbeatAt, a.HeartbeatCount = nil, 0
	if err = c.ports.Attempts.InsertAttempt(ctx, a); err != nil {
		return ClaimAnswer{}, nil, err
	}
	before, after := t, t
	domain.ApplyStep(&after, step, now)
	after.CurrentAttemptID, after.AttemptCount = &a.ID, a.Number
	after.Version, after.UpdatedAt, after.LastActivityAt = t.Version+1, now, now
	if err = c.ports.Tasks.UpdateTask(ctx, after); err != nil {
		return ClaimAnswer{}, nil, err
	}
	view := c.attemptView(ctx, a, now, terms)
	e := attemptEvent(OpQueueClaim, &before, &after, a.ID, in.Reason)
	after.Key = t.Key
	if after.Key == "" {
		after.Key, err = c.taskKey(ctx, after.Number)
	}
	return ClaimAnswer{Claimed: true, Attempt: &view, Task: &after, Lease: terms.wire(a.LeaseExpiresAt)}, []effect{{event: e, task: &after}}, err
}

// newAttempt is the attempt a claim of t creates (CL-4): the next number, the holder, both lanes
// and the contract it was told.
func (c *Core) newAttempt(caller domain.Caller, in QueueClaim, t *domain.Task, holder domain.Actor, now time.Time) domain.Attempt {
	session := func(body *string, header string) *string {
		if body != nil {
			return body
		}
		return text(header)
	}
	return domain.Attempt{
		ID: c.ports.IDs.New(), TaskID: t.ID, Number: t.AttemptCount + 1, State: domain.AttemptClaimed,
		ClaimedBy: caller.ActorID, Holder: holder.ID, WorkerLabel: session(in.WorkerLabel, caller.WorkerLabel),
		SessionRef: session(in.SessionRef, caller.SessionRef), AgentKind: holder.AgentKind, Model: in.Model,
		Lane: deref(t.Lane), TaskLane: deref(t.Lane), TaskVersionAtClaim: t.Version, ContractSnapshot: contractSnapshot(t),
		ClaimedAt: domain.StorageTime(now), NotifiedSeq: t.LastEventSeq,
	}
}

// contractSnapshot is the work contract, routing and estimates as they were at the claim: what
// the attempt was told (02#10.1).
func contractSnapshot(t *domain.Task) json.RawMessage {
	keep := []string{
		"goal", "scope", "allowed_changes", "verification", "prohibited", "data_handling", "known_context",
		"deliverable", "escalation", InheritLane, "reasoning_effort", "agent_kind", "review_required",
		"effort", "impact", "confidence", "risk", "reversible", "expected_minutes",
	}
	snap := map[string]any{}
	for _, f := range domain.TaskFields() {
		if slices.Contains(keep, f.Name) {
			snap[f.Name] = f.Get(t)
		}
	}
	b, err := json.Marshal(snap)
	if err != nil {
		panic("ops: a task's contract has no JSON form") // field values are JSON values
	}
	return b
}

// eligibilityFacts reads what CL-1 needs beyond t's row: a child, its dependencies' statuses, its
// lane archived.
func (c *Core) eligibilityFacts(ctx context.Context, t *domain.Task) (domain.EligibilityFacts, error) {
	ready, err := c.readyFacts(ctx, t)
	f := domain.EligibilityFacts{HasChildren: ready.HasChildren, LaneArchived: ready.LaneArchived, Approval: true}
	if err != nil {
		return f, err
	}
	f.Dependencies, err = c.dependencyStatuses(ctx, t)
	return f, err
}

func (c *Core) dependencyStatuses(ctx context.Context, t *domain.Task) ([]domain.Status, error) {
	var statuses []domain.Status
	deps, err := c.ports.Links.DependsOn(ctx, t.ID)
	for _, l := range deps {
		if err != nil {
			break
		}
		var d domain.Task
		d, err = c.ports.Tasks.Task(ctx, l.To)
		statuses = append(statuses, d.Status)
	}
	return statuses, err
}

// waiting counts the ready tasks of a lane and any that cannot be claimed, by what they wait on
// (C-02 criterion 5). It reads at most a page of them.
func (c *Core) waiting(ctx context.Context, l domain.Lane, now time.Time) (map[string]int, error) {
	ready, err := c.ports.Tasks.ListTasks(ctx, TaskListQuery{Query: domain.TaskQuery{
		Filter: domain.TaskFilter{Statuses: []domain.Status{domain.StatusReady}, Lanes: []string{l.Key, domain.LaneAny}},
		Sort:   domain.TaskSort{Key: domain.SortOrder},
	}, Limit: domain.PageMax})
	out := map[string]int{}
	for _, t := range ready {
		if err != nil {
			break
		}
		var f domain.EligibilityFacts
		f, err = c.eligibilityFacts(ctx, &t)
		for _, why := range domain.NotEligibleBecause(&t, f, now) {
			out[why]++
		}
	}
	return out, err
}

func claimField(name string, code domain.FieldCode, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: "the claim is not valid",
		Fields: []domain.FieldProblem{{Field: name, Code: code, Problem: problem}},
	}
}

// handleOf is an actor's handle, or its id when it cannot be read.
func (c *Core) handleOf(ctx context.Context, id uuid.UUID) string {
	a, err := c.ports.Actors.Actor(ctx, id)
	if err != nil {
		return id.String()
	}
	return a.Handle
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
