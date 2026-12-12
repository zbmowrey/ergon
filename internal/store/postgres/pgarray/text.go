// Package pgarray reads and writes PostgreSQL text[] values through database/sql without a
// second driver (decision W1-07b, check B6 of docs/01-architecture.md section 13).
package pgarray

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Text is a one-dimensional text[] with no null elements. Nil and empty both write as {} and
// an empty array reads back as an empty, non-nil slice.
type Text []string //nolint:recvcheck // database/sql needs Value on the value and Scan on the pointer

// Value writes the array as PostgreSQL's array literal, every element quoted.
func (t Text) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range t {
		if strings.IndexByte(s, 0) >= 0 || !utf8.ValidString(s) {
			return nil, fmt.Errorf("pgarray: element %d is not UTF-8 without NUL bytes, which text needs", i)
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		for j := 0; j < len(s); j++ {
			if s[j] == '"' || s[j] == '\\' {
				b.WriteByte('\\')
			}
			b.WriteByte(s[j])
		}
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

// Scan reads PostgreSQL's text form of a one-dimensional text[].
func (t *Text) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	case nil:
		return errors.New("pgarray: NULL where a text[] was expected")
	default:
		return fmt.Errorf("pgarray: cannot read %T as text[]", src)
	}
	out, err := parse(s)
	if err != nil {
		return err
	}
	*t = out
	return nil
}

// parse reads {a,"b c",...}. It refuses nested arrays, explicit bounds and NULL elements.
func parse(s string) (Text, error) {
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, fmt.Errorf("pgarray: %q is not a one-dimensional array literal", s)
	}
	body := s[1 : len(s)-1]
	out := Text{}
	if body == "" {
		return out, nil
	}
	for i := 0; ; {
		var (
			elem string
			err  error
		)
		if body[i] == '"' {
			elem, i, err = quoted(body, i+1)
		} else {
			elem, i, err = unquoted(body, i)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, elem)
		if i == len(body) {
			return out, nil
		}
		if body[i] != ',' {
			return nil, fmt.Errorf("pgarray: unexpected %q at %d", body[i], i)
		}
		i++
		if i == len(body) {
			return nil, errors.New("pgarray: array ends with a comma")
		}
	}
}

// quoted reads a quoted element whose opening quote is just before i.
func quoted(body string, i int) (string, int, error) {
	var b strings.Builder
	for i < len(body) {
		switch c := body[i]; c {
		case '\\':
			if i+1 == len(body) {
				return "", 0, errors.New("pgarray: escape at the end of the array")
			}
			b.WriteByte(body[i+1])
			i += 2
		case '"':
			return b.String(), i + 1, nil
		default:
			b.WriteByte(c)
			i++
		}
	}
	return "", 0, errors.New("pgarray: unterminated quoted element")
}

// unquoted reads an element up to the next comma. PostgreSQL quotes any element that is empty
// or holds a quote, a backslash, a brace, a comma or white space, so none of those appear here.
func unquoted(body string, i int) (string, int, error) {
	j := strings.IndexByte(body[i:], ',')
	if j < 0 {
		j = len(body) - i
	}
	elem := body[i : i+j]
	switch {
	case elem == "":
		return "", 0, errors.New("pgarray: empty unquoted element")
	case strings.EqualFold(elem, "NULL"):
		return "", 0, errors.New("pgarray: NULL element in a text[] that holds none")
	case strings.ContainsAny(elem, "{}\"\\"):
		return "", 0, fmt.Errorf("pgarray: nested or malformed element %q", elem)
	}
	return elem, i + j, nil
}
