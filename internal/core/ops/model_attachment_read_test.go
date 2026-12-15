package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The model's attachment.get (TS-2, W3-05): it answers from the attachments
// the model holds, and writes nothing.

// attachmentGet reads one of the model's attachments by its id, or an id that is none.
func (m *model) attachmentGet(rt *rapid.T) {
	c := caller(rt)
	ref, want := "nope", (*domain.Attachment)(nil)
	if len(m.attachments) > 0 && !sometimes(rt, 6, "an unknown attachment") {
		a := rapid.SampledFrom(m.attachments).Draw(rt, "attachment")
		ref, want = a.ID.String(), &a
	} else if sometimes(rt, 2, "an id") {
		ref = harness.CountingID(99999).String()
	}
	before := m.written()
	got, err := m.h.GetAttachment(context.Background(), c, ref)
	m.nothingWritten(rt, before, "attachment.get")
	switch code := m.admits(rt, c, domain.CapRead); {
	case code != "":
		refusedWith(rt, "attachment.get", err, code)
	case want == nil:
		refusedWith(rt, "attachment.get "+ref, err, domain.CodeNotFound)
	case err != nil || !reflect.DeepEqual(got, *want):
		rt.Fatalf("attachment.get %s answered %+v (error %v); want %+v", ref, got, err, *want)
	}
}
