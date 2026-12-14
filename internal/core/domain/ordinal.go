package domain

import (
	"errors"
	"strings"
)

// ordinalDigits are the digits of an ordinal's integer part, in byte order.
const ordinalDigits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// ordinalHeads are the head letters: the n-th gives an integer part of n+1 digits.
const ordinalHeads = "abcdefghijklmnopqrstuvwxyz"

// firstOrdinal is the ordinal of the first task in an empty band: the middle of the one-digit
// integers, so task.move has room above and below it.
const firstOrdinal = "aV"

// OrdinalAfter returns an ordinal that sorts after last, byte by byte: where a new task goes,
// at the end of its priority band (OR-1). last is the band's greatest ordinal, "" for an empty
// band.
//
// An ordinal is a head letter, a to z, that gives the length of the integer part after it (a
// is one digit), then the integer in base 62, then any fraction task.move adds between two
// neighbours. A longer integer has a later head letter, so byte order is number order, and
// ordinals grow with the logarithm of the tasks filed, not their count. The result drops any
// fraction of last.
func OrdinalAfter(last string) string {
	n, digits, ok := ordinalInteger(last)
	if !ok {
		if last == "" {
			return firstOrdinal
		}
		return last + "V" // not an ordinal this function made: still sorts after it
	}
	b := []byte(digits)
	for i := len(b) - 1; i >= 0; i-- {
		d := strings.IndexByte(ordinalDigits, b[i])
		if d < len(ordinalDigits)-1 {
			b[i] = ordinalDigits[d+1]
			return string(last[0]) + string(b)
		}
		b[i] = ordinalDigits[0]
	}
	if n == len(ordinalHeads) {
		return last + "V" // 62^26 tasks: unreachable, and still after last
	}
	return ordinalHeads[n:n+1] + "1" + strings.Repeat("0", n) // every digit was the last one
}

// ErrNoOrdinal is OrdinalBetween's failure: lo does not sort before hi, or one of them holds a
// byte that is not an ordinal digit, so no ordinal the core makes fits between them.
var ErrNoOrdinal = errors.New("domain: no ordinal fits between the two")

// OrdinalBetween returns an ordinal that sorts after lo and before hi, byte by byte: where
// task.move puts a task between two neighbours (OR-2). lo "" is the start of the band; hi "" is
// its end, and then the result is OrdinalAfter(lo). Below hi it is the shortest string of
// ordinal digits above lo, taking the middle digit where there is room, and it never ends in the
// lowest digit, so another ordinal always fits below it too.
func OrdinalBetween(lo, hi string) (string, error) {
	if hi == "" {
		return OrdinalAfter(lo), nil
	}
	if lo >= hi {
		return "", ErrNoOrdinal
	}
	var b []byte
	bounded := true // hi still bounds the digits after b
	for i := 0; ; i++ {
		dl, okL := ordinalDigit(lo, i, -1)
		dh, okH := ordinalDigit(hi, i, len(ordinalDigits))
		if !bounded {
			dh, okH = len(ordinalDigits), true
		}
		if !okL || !okH {
			return "", ErrNoOrdinal
		}
		if low := max(dl+1, 1); low < dh {
			return string(append(b, ordinalDigits[(low+dh-1)/2])), nil
		}
		b = append(b, ordinalDigits[max(dl, 0)])
		bounded = bounded && max(dl, 0) == dh
	}
}

// ordinalDigit is the value of s's i-th digit, past the end the value given, and false for a byte
// that is not a digit or a bounding hi that ends before a gap is found.
func ordinalDigit(s string, i, past int) (int, bool) {
	if i >= len(s) {
		return past, past < 0
	}
	d := strings.IndexByte(ordinalDigits, s[i])
	return d, d >= 0
}

// ordinalInteger splits an ordinal's integer part off: its length and its digits.
func ordinalInteger(s string) (int, string, bool) {
	if len(s) < 2 {
		return 0, "", false
	}
	n := strings.IndexByte(ordinalHeads, s[0]) + 1
	if n == 0 {
		return 0, "", false
	}
	if len(s) < 1+n {
		return 0, "", false
	}
	digits := s[1 : 1+n]
	for i := range len(digits) {
		if strings.IndexByte(ordinalDigits, digits[i]) < 0 {
			return 0, "", false
		}
	}
	return n, digits, true
}
