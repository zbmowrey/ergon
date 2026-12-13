package domain

// StatusGroup is a status's group (02#5); open is every group but closed.
type StatusGroup string

// The status groups.
const (
	GroupBacklog StatusGroup = "backlog"
	GroupQueued  StatusGroup = "queued"
	GroupActive  StatusGroup = "active"
	GroupWaiting StatusGroup = "waiting"
	GroupClosed  StatusGroup = "closed"
	GroupOpen    StatusGroup = "open"
)

// StatusesOf lists the statuses of a group, and false for a word that names none.
func StatusesOf(g StatusGroup) ([]Status, bool) {
	switch g {
	case GroupBacklog:
		return []Status{StatusInbox}, true
	case GroupQueued:
		return []Status{StatusReady}, true
	case GroupActive:
		return []Status{StatusClaimed, StatusInProgress}, true
	case GroupWaiting:
		return []Status{StatusNeedsOwner, StatusBlocked, StatusInReview}, true
	case GroupClosed:
		return []Status{StatusDone, StatusDropped}, true
	case GroupOpen:
		return []Status{StatusInbox, StatusReady, StatusClaimed, StatusInProgress, StatusNeedsOwner, StatusBlocked, StatusInReview}, true
	}
	return nil, false
}
