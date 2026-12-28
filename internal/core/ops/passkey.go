package ops

import (
	"bytes"
	"context"
	"encoding/base32"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// PasskeyPrompt is what the browser needs to ask for the owner's passkey: the challenge, the site's id
// and the keys that may answer (for a new passkey, the ones the owner has already).
type PasskeyPrompt struct {
	Challenge   []byte
	PartyID     string
	Credentials [][]byte
}

// PasskeyRequired reports whether approvals and risky answers need the owner's passkey.
func (c *Core) PasskeyRequired() bool { return c.ports.PasskeyRequired }

// PromptApproval gives the challenge for one decision on one task's approval (02#11.1): in is the call
// as task.decide_approval will get it, including the task version the owner saw.
func (c *Core) PromptApproval(ctx context.Context, caller domain.Caller, in TaskDecideApproval) (PasskeyPrompt, error) {
	if err := checkDecision(in); err != nil {
		return PasskeyPrompt{}, err
	}
	return c.prompt(ctx, caller, OpTaskDecideApproval, func(ctx context.Context) (domain.ApprovalIntent, error) {
		t, err := c.taskForUpdate(ctx, in.Task)
		if err == nil {
			err = checkReviewed(t.Version, in.ExpectedVersion)
		}
		return approvalIntent(&t, in), err
	})
}

// PromptAnswer gives the challenge for one answer to one question: in is the call as question.answer
// will get it.
func (c *Core) PromptAnswer(ctx context.Context, caller domain.Caller, in QuestionAnswer) (PasskeyPrompt, error) {
	if err := domain.CheckAnswer(in.Answer, in.ChosenOption); err != nil {
		return PasskeyPrompt{}, err
	}
	return c.prompt(ctx, caller, OpQuestionAnswer, func(ctx context.Context) (domain.ApprovalIntent, error) {
		q, t, err := c.questionForUpdate(ctx, in.Question)
		if err == nil && q.NeedsPasskey() {
			err = checkReviewed(t.Version, in.ExpectedVersion)
		}
		if err == nil {
			err = domain.CheckChosen(&q, in.ChosenOption)
		}
		return answerIntent(&q, in), err
	})
}

// approvalIntent is a decision on t as a signature covers it: the task's version stands for all of it,
// since every change of a task moves its version.
func approvalIntent(t *domain.Task, in TaskDecideApproval) domain.ApprovalIntent {
	in.Task = t.ID.String()
	return domain.ApprovalIntent{Op: OpTaskDecideApproval, Entity: t.ID, Revision: t.Version, Decision: in}
}

// answerIntent is an answer to q as a signature covers it, with the question's words and its state.
func answerIntent(q *domain.Question, in QuestionAnswer) domain.ApprovalIntent {
	in.Question = q.ID.String()
	return domain.ApprovalIntent{
		Op: OpQuestionAnswer, Entity: q.ID, Revision: q.AnswerRevision,
		Request: []any{q.Body, q.Options, q.Recommendation, q.State}, Decision: in,
	}
}

func (c *Core) prompt(
	ctx context.Context, caller domain.Caller, op string, intent func(context.Context) (domain.ApprovalIntent, error),
) (PasskeyPrompt, error) {
	if err := c.authorize(ctx, caller, op); err != nil {
		return PasskeyPrompt{}, err
	}
	if err := ownerSession(caller); err != nil {
		return PasskeyPrompt{}, err
	}
	var out PasskeyPrompt
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		in, err := intent(ctx)
		if err != nil {
			return err
		}
		live, err := c.livePasskeys(ctx)
		if err == nil && len(live) == 0 {
			err = domain.PasskeyRefused("none is registered yet; run passkey:enrol on Ergon's console")
		}
		if err != nil {
			return err
		}
		nonce := c.ports.Secrets.Random()
		challenge, err := domain.ApprovalChallenge(nonce[:], in)
		if err != nil {
			return err
		}
		out = c.promptOf(challenge, live)
		now := c.now()
		if err := c.ports.Passkeys.DropPasskeyChallenges(ctx, op, now); err != nil {
			return err
		}
		return c.ports.Passkeys.InsertPasskeyChallenge(ctx, domain.PasskeyChallenge{
			Challenge: challenge, Nonce: nonce[:], Op: op, Entity: &in.Entity, CreatedAt: now, ExpiresAt: now.Add(domain.PasskeyTTL),
		})
	})
	return out, err
}

func (c *Core) promptOf(challenge []byte, keys []domain.Passkey) PasskeyPrompt {
	p := PasskeyPrompt{Challenge: challenge, PartyID: c.ports.PasskeyParty.ID, Credentials: [][]byte{}}
	for _, k := range keys {
		p.Credentials = append(p.Credentials, k.CredentialID)
	}
	return p
}

// ownerSession refuses every caller but the owner's own browser session: any token, whatever its
// scopes, and anyone who speaks for the owner.
func ownerSession(caller domain.Caller) error {
	if caller.Surface == domain.SurfaceUI && caller.Credential == uuid.Nil && caller.Scopes == nil &&
		caller.ActorID == domain.OwnerActorID() && caller.OnBehalfOf == "" {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeForbidden, Detail: "only the owner decides this, on Ergon's own page (Waiting on me) with their passkey; no token can, whatever its scopes"}
}

// ownerPasskey is the check of 02#11.1, inside the unit that writes the decision: with the setting on,
// the caller is the owner's browser session and brings a passkey's answer to a challenge Ergon gave for
// exactly this intent, not yet used. With the setting off it allows everything, as before.
func (c *Core) ownerPasskey(ctx context.Context, caller domain.Caller, intent domain.ApprovalIntent, now time.Time) error {
	if !c.ports.PasskeyRequired {
		return nil
	}
	if err := ownerSession(caller); err != nil {
		return err
	}
	a := caller.Passkey
	if a == nil {
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: "this decision needs your passkey: decide it in Waiting on me"}
	}
	challenge, err := domain.SignedChallenge(a.ClientData)
	if err != nil {
		return err
	}
	given, err := c.liveChallenge(ctx, challenge, now)
	if err != nil {
		return err
	}
	want, err := domain.ApprovalChallenge(given.Nonce, intent)
	if err != nil {
		return err
	}
	live, err := c.livePasskeys(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(k domain.Passkey) bool { return bytes.Equal(k.CredentialID, a.CredentialID) })
	if i < 0 {
		return domain.PasskeyRefused("it is not one of the owner's")
	}
	k := live[i]
	if k.SignCount, err = c.ports.PasskeyParty.CheckAssertion(k, *a, want); err != nil {
		return err
	}
	k.LastUsedAt = &now
	return errors.Join(c.ports.Passkeys.PutPasskey(ctx, k), c.ports.Passkeys.UsePasskeyChallenge(ctx, challenge, k.ID, now))
}

func (c *Core) liveChallenge(ctx context.Context, challenge []byte, now time.Time) (domain.PasskeyChallenge, error) {
	given, err := c.ports.Passkeys.PasskeyChallenge(ctx, challenge)
	if errors.Is(err, ErrNotFound) || (err == nil && !given.Live(now)) {
		return given, domain.PasskeyRefused("its challenge or code is unknown, used or too old; start again")
	}
	return given, err
}

func (c *Core) livePasskeys(ctx context.Context) ([]domain.Passkey, error) {
	all, err := c.ports.Passkeys.Passkeys(ctx)
	return slices.DeleteFunc(all, func(k domain.Passkey) bool { return k.RemovedAt != nil }), err
}

// EnrolPasskey makes the one-time code that lets the owner's browser register a passkey. Only the
// console may: a session alone, or a tab that drives it, cannot add a key of its own.
func (c *Core) EnrolPasskey(ctx context.Context, caller domain.Caller) (string, error) {
	if err := c.onConsole(caller); err != nil {
		return "", err
	}
	random := c.ports.Secrets.Random()
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random[:20]) // 160 bits: 32 characters
	err := c.passkeyWrite(ctx, caller, func(ctx context.Context, now time.Time) (*domain.Event, error) {
		return domain.PasskeyEvent(domain.OpPasskeyEnrol, nil, nil), errors.Join(c.dropCodes(ctx, now), c.ports.Passkeys.InsertPasskeyChallenge(ctx, domain.PasskeyChallenge{
			Challenge: domain.EnrolmentChallenge(code), Nonce: []byte{}, Op: domain.OpPasskeyEnrol, CreatedAt: now, ExpiresAt: now.Add(domain.EnrolmentTTL),
		}))
	})
	var groups []string
	for g := range slices.Chunk([]byte(code), 4) {
		groups = append(groups, string(g))
	}
	return strings.Join(groups, "-"), err
}

// passkeyWrite is one change of the owner's passkeys with its event, in one unit.
func (c *Core) passkeyWrite(ctx context.Context, caller domain.Caller, change func(context.Context, time.Time) (*domain.Event, error)) error {
	var signals []Signal
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		now := c.now()
		e, err := change(ctx, now)
		if err == nil {
			signals, err = c.record(ctx, caller, []effect{{event: e}}, now)
		}
		return err
	})
	if err == nil {
		c.ports.Signals.Committed(ctx, signals)
	}
	return err
}

// dropCodes ends every enrolment code still unused: one code at a time, and none outlives a removal.
func (c *Core) dropCodes(ctx context.Context, now time.Time) error {
	return c.ports.Passkeys.DropPasskeyChallenges(ctx, domain.OpPasskeyEnrol, now.Add(domain.EnrolmentTTL))
}

func (c *Core) onConsole(caller domain.Caller) error {
	if caller.Surface != domain.SurfaceSystem || caller.ActorID != domain.OwnerActorID() {
		return &domain.RefusalError{Code: domain.CodeForbidden, Detail: "passkeys are managed on Ergon's console only"}
	}
	if c.ports.PasskeyParty == (domain.RelyingParty{}) {
		return domain.ErrNoRelyingParty
	}
	return nil
}

// PromptEnrolment gives the challenge for a new passkey against the console's code, which stays unused.
func (c *Core) PromptEnrolment(ctx context.Context, caller domain.Caller, code string) (PasskeyPrompt, error) {
	if err := ownerSession(caller); err != nil {
		return PasskeyPrompt{}, err
	}
	var out PasskeyPrompt
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		given, err := c.enrolment(ctx, code, c.now())
		if err != nil {
			return err
		}
		live, err := c.livePasskeys(ctx)
		out = c.promptOf(given.Challenge, live)
		return err
	})
	return out, err
}

func (c *Core) enrolment(ctx context.Context, code string, now time.Time) (domain.PasskeyChallenge, error) {
	given, err := c.liveChallenge(ctx, domain.EnrolmentChallenge(code), now)
	if err == nil && given.Op != domain.OpPasskeyEnrol {
		err = domain.PasskeyRefused("the code is not one for a new passkey")
	}
	return given, err
}

// RegisterPasskey keeps the new passkey the owner's browser made, and uses up the console's code.
func (c *Core) RegisterPasskey(ctx context.Context, caller domain.Caller, in domain.PasskeyRegistration) (domain.Passkey, error) {
	if err := ownerSession(caller); err != nil {
		return domain.Passkey{}, err
	}
	var k domain.Passkey
	err := c.passkeyWrite(ctx, caller, func(ctx context.Context, now time.Time) (*domain.Event, error) {
		given, err := c.enrolment(ctx, in.Code, now)
		if err != nil {
			return nil, err
		}
		if k, err = c.ports.PasskeyParty.CheckRegistration(in, given.Challenge); err != nil {
			return nil, err
		}
		all, err := c.ports.Passkeys.Passkeys(ctx)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(all, func(old domain.Passkey) bool { return bytes.Equal(old.CredentialID, k.CredentialID) }) {
			return nil, domain.PasskeyRefused("it is registered already, or was and is removed")
		}
		k.ID, k.CreatedAt = c.ports.IDs.New(), now
		if err = c.ports.Passkeys.PutPasskey(ctx, k); err != nil {
			return nil, err
		}
		return domain.PasskeyEvent(domain.OpPasskeyRegister, nil, &k), c.ports.Passkeys.UsePasskeyChallenge(ctx, given.Challenge, k.ID, now)
	})
	return k, err
}

// ListPasskeys reads every passkey for the console, removed ones too, oldest first.
func (c *Core) ListPasskeys(ctx context.Context, caller domain.Caller) ([]domain.Passkey, error) {
	if err := c.onConsole(caller); err != nil {
		return nil, err
	}
	var all []domain.Passkey
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) (err error) {
		all, err = c.ports.Passkeys.Passkeys(ctx)
		return err
	})
	return all, err
}

// RemovePasskey ends the passkey with id: it signs nothing from now on. Its row stays. An enrolment
// code still open ends with it.
func (c *Core) RemovePasskey(ctx context.Context, caller domain.Caller, id string) error {
	if err := c.onConsole(caller); err != nil {
		return err
	}
	return c.passkeyWrite(ctx, caller, func(ctx context.Context, now time.Time) (*domain.Event, error) {
		live, err := c.livePasskeys(ctx)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(live, func(k domain.Passkey) bool { return k.ID.String() == id })
		if i < 0 {
			return nil, &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no passkey " + id + " is in use"}
		}
		k := live[i]
		k.RemovedAt = &now
		return domain.PasskeyEvent(domain.OpPasskeyRemove, &live[i], &k), errors.Join(c.dropCodes(ctx, now), c.ports.Passkeys.PutPasskey(ctx, k))
	})
}
