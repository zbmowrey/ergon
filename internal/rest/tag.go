package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// tagUpdate is PATCH /tags/{tag}: description and color, each set when present and cleared when
// null, and reason. It answers 200 with the tag.
func (a *api) tagUpdate(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	in := ops.TagUpdateInput{Name: r.PathValue("tag"), Patch: domain.TagPatch{}}
	for name, raw := range body {
		var v *string
		if err := json.Unmarshal(raw, &v); err != nil {
			badParameter(w, r, name, domain.FieldWrongType, name+" must be a string or null.")
			return
		}
		if name == "reason" {
			in.Reason = v
			continue
		}
		in.Patch[name] = v
	}
	tag, err := a.core.UpdateTag(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	answer := transport.TagJSON(tag, 0)
	delete(answer, "uses") // a write answers the row; use is a read's (tag.list)
	writeJSON(w, http.StatusOK, answer)
}
