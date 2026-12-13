package domain

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// A cursor (04#7.1) is keyset: the position of a page's last task and the name of the query it was
// made with, as base64url JSON. It does not expire, and it is valid only with that query. The
// query's name is the adapter's: a fingerprint of the arguments as sent (transport.TaskListArgs).

// Cursor is where a page ended.
type Cursor struct {
	Query    string   `json:"q"`
	Position Position `json:"p"`
}

// errCursor is any string that is not a cursor of the query.
var errCursor = errors.New("domain: not a cursor of this task.list")

// EncodeCursor is the cursor that continues the query named query after position p.
func EncodeCursor(query string, p Position) string {
	b, _ := json.Marshal(Cursor{Query: query, Position: p}) //nolint:errchkjson // plain values always encode
	return base64.RawURLEncoding.EncodeToString(b)
}

// ParseCursor reads a cursor and returns the position it continues from, refusing one that is not
// a cursor, was made under another query, or holds a position s cannot hold.
func (s TaskSort) ParseCursor(cursor, query string) (Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return Position{}, errCursor
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c Cursor
	if err := dec.Decode(&c); err != nil || dec.More() {
		return Position{}, errCursor
	}
	p := c.Position
	if c.Query != query || p.Number < 1 || !s.fits(p) {
		return Position{}, errCursor
	}
	if p.At != nil {
		at := StorageTime(*p.At)
		p.At = &at
	}
	return p, nil
}

// cursorOrdinalMax is the longest ordinal a task holds (the column's check).
const cursorOrdinalMax = 500

// fits reports whether p holds only what s's key compares, each within its range.
func (s TaskSort) fits(p Position) bool {
	switch s.Key {
	case SortOrder:
		return p.Rank >= 0 && p.Rank <= 3 && p.Ordinal != "" && len(p.Ordinal) <= cursorOrdinalMax &&
			!strings.ContainsRune(p.Ordinal, 0) && p.At == nil
	case SortNumber:
		return p.Rank == 0 && p.Ordinal == "" && p.At == nil
	case SortCreatedAt, SortUpdatedAt, SortStatusChangedAt:
		return p.Rank == 0 && p.Ordinal == "" && p.At != nil
	case SortDueAt:
		return p.Rank == 0 && p.Ordinal == ""
	}
	return false
}
