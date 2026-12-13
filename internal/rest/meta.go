package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// settingSet is PUT /settings/{key} with {"value": ..., "reason": ...}: the setting as GET /meta
// shows it (04#6.1).
func (a *api) settingSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Value  json.RawMessage `json:"value"`
		Reason *string         `json:"reason"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	s, err := a.core.SetSetting(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.SettingSetInput{
		Key: r.PathValue("key"), Value: body.Value, Reason: body.Reason,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// metaDescribe is GET /meta: the enums, the fields with their rules, every limit and every setting
// with its value (04#6.2, S-08 criterion 4).
func (a *api) metaDescribe(w http.ResponseWriter, r *http.Request) {
	m, err := a.core.DescribeMeta(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}
