package domain

import "slices"

// Bundle is the context bundle (02#16.3, 04#8, 05#9.3): everything a Consumer needs to do a task,
// in one read. It holds the sections whose rows exist; the open attempt and notices are read with
// the claim (P2-e, decisions W3-04a and W4-20a).
type Bundle struct {
	Task Task
	// Flags are the task's flags at the clock (02#15).
	Flags FlagSet
	// Parents are the chain of parents, nearest first: key, title and goal.
	Parents []BundleTask
	// Dependencies are the tasks this one depends_on: key, title and status.
	Dependencies []BundleTask
	// Links are its other links, from either end.
	Links []BundleLink
	// EarlierAttempts are its ended attempts with their results, newest first (04#8).
	EarlierAttempts []BundleAttempt
	// Comments are its comments, oldest first.
	Comments []BundleComment
	// Attachments are its attachments of role context that are not removed.
	Attachments []BundleAttachment
	// Questions are its questions with their answers, open ones first (04#8; never cut).
	Questions []BundleQuestion
	// Operations are the operations on the task the caller may call now (available_operations).
	Operations []string
	// Cuts are what was left out to keep within the budget, in the cut order.
	Cuts []Cut
}

// BundleTask is a related task as the bundle shows it; Goal is shown for a parent only.
type BundleTask struct {
	Key    string
	Title  string
	Status Status
	Goal   *string
}

// BundleLink is one of the task's other links: its kind, the other task, and whether the other
// task links to this one (Inbound) or this one to it.
type BundleLink struct {
	Kind    string
	Inbound bool
	Other   BundleTask
}

// BundleAttempt is an ended attempt, with its result, and the handle of the actor who ended it.
type BundleAttempt struct {
	Attempt Attempt
	EndedBy *string
}

// BundleComment is a comment and its author's handle.
type BundleComment struct {
	Comment Comment
	Author  string
}

// BundleQuestion is a question and the handles of its asker, its answerer and whom a relayed answer
// was given for.
type BundleQuestion struct {
	Question           Question
	AskedBy            string
	AnsweredBy         *string
	AnsweredOnBehalfOf *string
}

// BundleAttachment is an attachment and, for a text file of at most BundleTextMax bytes, its text.
type BundleAttachment struct {
	Attachment Attachment
	Text       *string
}

// Cut is one cut of the bundle: the section, how many of its items lost their part (Omitted)
// and how many it had (Of).
type Cut struct {
	Section string
	Omitted int
	Of      int
}

// The sections a cut names (04#8).
const (
	SectionAttachments = "attachments"
	SectionComments    = "comments"
	SectionEarlier     = "earlier_attempts"
	SectionLinks       = "links"
)

// BundleCommentsKept is how many of the latest comments a cut always keeps, BundleAttemptsKept how
// many of the latest earlier attempts, and BundleTextMax the largest text file whose text the
// bundle holds (04#8).
const (
	BundleCommentsKept = 20
	BundleAttemptsKept = 3
	BundleTextMax      = 32 << 10
)

// CutBundle keeps b within budget as size measures it (the bytes of the surface's encoding), by
// cutting in the one order of MCP-11 until it fits: the attachments' text, then the oldest
// comments down to the latest BundleCommentsKept, then the earlier attempts down to the latest
// BundleAttemptsKept, then the links. The dependencies' results (5th) are not in the bundle yet. The task, its parents and its
// dependencies are never cut, so a bundle exceeds its budget only by those. Each cut is listed in
// Cuts; b's own slices are not changed.
func CutBundle(b Bundle, budget int, size func(Bundle) int) Bundle {
	for _, cut := range []func(Bundle, int, func(Bundle) int) Bundle{cutTexts, cutComments, cutEarlier, cutLinks} {
		if size(b) <= budget {
			return b
		}
		b = cut(b, budget, size)
	}
	return b
}

// cutTexts drops every attachment's text and keeps its fields (1st).
func cutTexts(b Bundle, _ int, _ func(Bundle) int) Bundle {
	n := 0
	out := slices.Clone(b.Attachments)
	for i := range out {
		if out[i].Text != nil {
			out[i].Text = nil
			n++
		}
	}
	if n == 0 {
		return b
	}
	b.Attachments = out
	b.Cuts = append(slices.Clone(b.Cuts), Cut{Section: SectionAttachments, Omitted: n, Of: len(out)})
	return b
}

// cutComments drops the fewest oldest comments that bring b within budget, keeping the latest
// BundleCommentsKept whatever the size (2nd).
func cutComments(b Bundle, budget int, size func(Bundle) int) Bundle {
	n := len(b.Comments)
	if n <= BundleCommentsKept {
		return b
	}
	drop := func(k int) Bundle {
		c := b
		c.Comments = b.Comments[k:]
		c.Cuts = append(slices.Clone(b.Cuts), Cut{Section: SectionComments, Omitted: k, Of: n})
		return c
	}
	lo, hi := 1, n-BundleCommentsKept // the size falls as more are dropped: the least k that fits
	for lo < hi {
		mid := (lo + hi) / 2
		if size(drop(mid)) <= budget {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return drop(lo)
}

// cutEarlier keeps the latest BundleAttemptsKept earlier attempts (3rd); they are newest first.
func cutEarlier(b Bundle, _ int, _ func(Bundle) int) Bundle {
	n := len(b.EarlierAttempts)
	if n <= BundleAttemptsKept {
		return b
	}
	b.Cuts = append(slices.Clone(b.Cuts), Cut{Section: SectionEarlier, Omitted: n - BundleAttemptsKept, Of: n})
	b.EarlierAttempts = b.EarlierAttempts[:BundleAttemptsKept]
	return b
}

// cutLinks leaves the other links out (4th).
func cutLinks(b Bundle, _ int, _ func(Bundle) int) Bundle {
	if len(b.Links) == 0 {
		return b
	}
	b.Cuts = append(slices.Clone(b.Cuts), Cut{Section: SectionLinks, Omitted: len(b.Links), Of: len(b.Links)})
	b.Links = nil
	return b
}
