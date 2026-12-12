package domain

import "strings"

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
