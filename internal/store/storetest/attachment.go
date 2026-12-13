package storetest

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var attachmentCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"AttachmentsAreKeptByTaskOldestFirst", attachmentsByTask},
}

func attachmentsByTask(t *testing.T, s Subject) {
	ctx := context.Background()
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	link := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Kind: domain.AttachmentLink, Role: domain.RoleContext,
		Title: new("Spec"), URL: new("https://example.com/spec"), AddedBy: domain.OwnerActorID(), CreatedAt: at,
	}
	commit := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Kind: domain.AttachmentCommit, Role: domain.RoleEvidence,
		Description: new("The fix"), Repo: new("zbmowrey/ergon"), Ref: new("0123abc"), Locator: new("L10-L20"),
		AddedBy: domain.OwnerActorID(), CreatedAt: at.Add(1000),
	}
	elsewhere := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: two.ID, Kind: domain.AttachmentKnowledge, Role: domain.RoleOther,
		ExternalSystem: new("know"), ExternalID: new("ergon-map"), AddedBy: domain.OwnerActorID(), CreatedAt: at,
	}
	if err := unit(t, s, func(ctx context.Context) error {
		for _, tk := range []domain.Task{one, two} {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		for _, a := range []domain.Attachment{commit, link, elsewhere} {
			if err := s.Attachments.InsertAttachment(ctx, a); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertAttachment: %v", err)
	}
	got, err := s.Attachments.TaskAttachments(ctx, one.ID)
	if want := []domain.Attachment{link, commit}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("TaskAttachments:\n got %+v %v\nwant %+v", got, err, want)
	}
	if none, err := s.Attachments.TaskAttachments(ctx, uuid.Must(uuid.NewV7())); err != nil || len(none) != 0 {
		t.Errorf("TaskAttachments of a task with none: %v %v", none, err)
	}
}
