package ops

import "github.com/zbmowrey/ergon/internal/core/domain"

// Kind says whether an operation reads or writes.
type Kind string

// The two kinds.
const (
	KindRead  Kind = "read"
	KindWrite Kind = "write"
)

// Entry is one operation in the catalogue (rule PL-6). The REST routes, the MCP tools, the
// parity test and the refusal suite are driven from this list.
type Entry struct {
	Name     string
	Kind     Kind
	Surfaces []domain.Surface
	// Needs is the capability a caller's actor must hold (02#16.2, Who).
	Needs domain.Capability
	// Also is a second capability that lets a call through step 2; the operation then decides by
	// the row (comment.add: consume only on a task the caller holds, C-08 criterion 4).
	Also domain.Capability
	// Relay says the operation lists relay (OP-8): a caller with relay may make it on_behalf_of
	// the owner, and for an operation that needs admin, relay so stands in for it (A-3).
	Relay   bool
	Summary string
}

// The task core's first operations (W2-11), offered on REST and MCP by W2-12 (the switch).
const (
	OpTaskCreate  = domain.OpTaskCreate
	OpTaskUpdate  = "task.update"
	OpTaskGet     = "task.get"
	OpTaskHistory = "task.history"
	OpEventList   = "event.list"
	// OpTaskCount is the live page's prop and the ticks' working query (W2-12; decision W2-12e).
	OpTaskCount = "task.count"
	// OpAttachmentAdd points a task at something outside Ergon (P-12).
	OpAttachmentAdd = "attachment.add"
)

// api and apiMCP are the surfaces of an operation on REST only (the set-up writes, MCP-16) and on
// both (PH-05).
var (
	api    = []domain.Surface{domain.SurfaceAPI}                    //nolint:gochecknoglobals // read-only; Catalogue() hands out copies
	apiUI  = []domain.Surface{domain.SurfaceAPI, domain.SurfaceUI}  //nolint:gochecknoglobals // read-only; Catalogue() hands out copies
	ui     = []domain.Surface{domain.SurfaceUI}                     //nolint:gochecknoglobals // read-only; Catalogue() hands out copies
	apiMCP = []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP} //nolint:gochecknoglobals // read-only; Catalogue() hands out copies
)

var catalogue = []Entry{ //nolint:gochecknoglobals // the operation catalogue is a read-only table (docs/05); Catalogue() hands out copies
	{
		Name: OpTaskCreate, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "File one task (T-01) and return it with its id, key and status",
	},
	{
		Name: OpTaskCreateBatch, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP,
		Summary: "File up to 50 tasks in one call, all or none; parents and links may name another item as @name",
	},
	{
		Name: OpTaskUpdate, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Relay: true,
		Summary: "Change the named fields of a task, null to clear; once set, owner_words changes only for the owner",
	},
	{
		Name: OpTaskTag, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP,
		Summary: "Add tags to a task; names that differ only in case or the spaces around them are one tag",
	},
	{
		Name: OpTaskUntag, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP,
		Summary: "Take tags away from a task; a name it does not hold changes nothing",
	},
	{
		Name: OpTaskGet, Kind: KindRead, Needs: domain.CapRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read one task by its id or its key",
	},
	{
		Name: OpTaskList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Read a page of tasks by the filters, open ones unless closed are asked for, in the one order unless another is",
	},
	{
		Name: OpTaskBundle, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Everything needed to do a task in one read, as data or the Markdown brief, within a byte budget",
	},
	{
		Name: OpTaskSearch, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Find tasks whose words hold a phrase, best first, before filing one; a miss is an empty list",
	},
	{
		Name: OpTaskHistory, Kind: KindRead, Needs: domain.CapRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read a page of one task's events in seq order",
	},
	{
		Name: OpEventList, Kind: KindRead, Needs: domain.CapRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP},
		Summary: "Read the events after a seq, in seq order, with no gaps (S-12)",
	},
	{
		Name: OpTaskCount, Kind: KindRead, Needs: domain.CapRead, Surfaces: []domain.Surface{domain.SurfaceUI, domain.SurfaceSystem},
		Summary: "Count the tasks not deleted: the live page's prop and the ticks' query, until flow.summary (phase 5)",
	},
	{
		Name: OpAttachmentAdd, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP,
		Summary: "Point a task at something outside Ergon: a web address, a path, a commit, a pull request or a knowledge-base id; nothing is fetched",
	},
	{Name: OpAttachmentUpload, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Store a file of up to 25 MB on a task; the same file twice on one task is stored once"},
	{Name: OpAttachmentUpdate, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Change an attachment's title, description or role; for the actor who added it or an admin"},
	{Name: OpAttachmentRemove, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Hide an attachment from the bundle and the default lists; its row and bytes stay; for the actor who added it or an admin"},
	{Name: OpAttachmentList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read a page of one task's attachments, oldest first, of a kind or role; removed ones only when asked"},
	{Name: OpAttachmentGet, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read one attachment's fields by its id; never its bytes"},
	{Name: OpAttachmentDownload, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read a file's bytes: REST streams them; MCP gives text 256 KB a call, other bytes up to 1 MB"},
	{Name: OpTaskReady, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Move an inbox task to ready when the ready rule holds, or to needs_owner while its approval is pending (T-02, T-03)"},
	{
		Name: OpTaskDecideApproval, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiMCP, Relay: true,
		Summary: "The owner approves or declines a task waiting in needs_owner: approved goes on to ready, declined to inbox (AP-2)",
	},
	{
		Name: OpReviewAccept, Kind: KindWrite, Needs: domain.CapAdmin, Also: domain.CapProduce, Surfaces: apiMCP, Relay: true,
		Summary: "Accept the work of a task in review: it is done, resolution completed; not by the attempt's own holder (T-18)",
	},
	{
		Name: OpReviewRequestChanges, Kind: KindWrite, Needs: domain.CapAdmin, Also: domain.CapProduce, Surfaces: apiMCP, Relay: true,
		Summary: "Send a task in review back to ready with a note the next attempt reads; not by the attempt's own holder (T-19)",
	},
	{Name: OpTaskUnready, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Send a ready task back to inbox (T-04)"},
	{Name: OpTaskBlock, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Stop an inbox or ready task with a reason and what it waits for (T-20)"},
	{Name: OpTaskUnblock, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Let a blocked task go on: back to inbox, or to ready while the ready rule holds (T-21)"},
	{
		Name: OpCommentAdd, Kind: KindWrite, Needs: domain.CapProduce, Also: domain.CapConsume, Surfaces: apiMCP, Relay: true,
		Summary: "Add a note of a kind to a task, open or closed; a correction replies to the old one; without produce, only on a task you hold",
	},
	{
		Name: OpCommentEdit, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Relay: true,
		Summary: "Replace the body of a comment you wrote (the owner's, for one made for the owner); the old body stays in the history",
	},
	{Name: OpCommentList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read a page of one task's comments, oldest or newest first, by kind, attempt and time"},
	{Name: OpTaskClose, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Mark a task done by hand, without an attempt's result, with a reason (T-23)"},
	{Name: OpTaskReopen, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Bring a done or dropped task back to inbox, or to ready when asked and the ready rule holds (T-24)"},
	{Name: OpTaskDelete, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiUI, Summary: "Hide a done or dropped task from every list, board and count, with a reason; nothing is removed (DL-1)"},
	{Name: OpTaskRestore, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiUI, Summary: "Bring a deleted task back as it was (DL-3)"},
	{Name: OpTaskDrop, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Close a task that will not be worked, with a resolution and a reason; duplicate and superseded name the other task and link it"},
	{Name: OpTaskMove, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Place a task just before or after another task, taking its priority, or at the top or bottom of a priority"},
	{Name: OpLinkAdd, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Relate two tasks: depends_on, duplicate_of, supersedes, follow_up_of or related_to"},
	{Name: OpLinkRemove, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: apiMCP, Summary: "Remove a link: both tasks lose it, and its event keeps what it was"},
	{Name: OpActorSave, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: api, Summary: "Create an actor by its handle, or change its name, kind of agent and capabilities"},
	{Name: OpActorDisable, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: api, Summary: "Disable an actor: it can no longer call Ergon, and its history stays"},
	{Name: OpActorHold, Kind: KindWrite, Needs: domain.CapDispatch, Also: domain.CapAdmin, Surfaces: apiMCP, Summary: "Hold a borrowed worker with a reason: no claim is made for it and its open attempt is not late"},
	{Name: OpActorUnhold, Kind: KindWrite, Needs: domain.CapDispatch, Also: domain.CapAdmin, Surfaces: apiMCP, Summary: "Let a held worker go: it can claim again"},
	{Name: OpActorList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read every actor, by handle"},
	{Name: OpActorMe, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read the caller's own actor: who it is and what it may do"},
	{Name: OpAdminRedact, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: api, Summary: "Replace private content stored by mistake with a marker in its row and every event that held it; a file's content is deleted (E-7)"},
	{Name: OpLaneSave, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: api, Summary: "Create a lane by its key, or change it; a guarded lane is never accepted from (LN-3)"},
	{Name: OpLaneArchive, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: api, Summary: "Archive a lane: it takes no new task, and its tasks stay readable"},
	{Name: OpLaneList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read the lanes by position, archived ones when asked"},
	{Name: OpTagUpdate, Kind: KindWrite, Needs: domain.CapProduce, Surfaces: api, Summary: "Set a used tag's description and color"},
	{Name: OpTagList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read a page of tags by name, each with how many tasks hold it"},
	{Name: OpSettingSet, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiUI, Summary: "Give a setting a new value of its kind and within its rule; meta.describe lists them"},
	{Name: OpMetaDescribe, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read what is valid: the enums, the task's fields with their rules, every limit and every setting with its value"},
	// The credential family is on REST and the dashboard, never MCP (F-04, MCP-16).
	{Name: OpCredentialIssue, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiUI, Summary: "Issue a token for an actor with chosen scopes; its secret is shown once"},
	// list and revoke: admin for any credential, any actor for its own (04#3.1); read is the floor
	// every actor holds, and the row rule is the operation's (decision W2-14d).
	{Name: OpCredentialList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiUI, Summary: "Read the credentials, newest first and without secrets: all for an admin, else the caller's own"},
	{Name: OpCredentialRevoke, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiUI, Summary: "Revoke a credential with a reason: the next call with it is refused, and its row stays"},
	// The view family: writes on the dashboard, view.save and the read on REST too (07#8, F-04, MCP-16, W6-03d).
	{Name: OpViewSave, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiUI, Summary: "Save a view under a name, or replace one at the version read; a name in use is refused duplicate"},
	{Name: OpViewDelete, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: ui, Summary: "Delete a saved view; a built-in one is hidden, never deleted"},
	{Name: OpViewSetDefault, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: ui, Summary: "Make a view the one the dashboard opens at /; the one before stops being the default"},
	{Name: OpViewMove, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: ui, Summary: "Put a view at a new position in the views menu"},
	{Name: OpViewList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiUI, Summary: "Read the saved views and the built-in ones in menu order, so a caller can link to a view by name"},
	{
		// Also dispatch: a dispatcher claims for a named holder without consume of its own (CL-5, 08#2.1).
		Name: OpQueueClaim, Kind: KindWrite, Needs: domain.CapConsume, Also: domain.CapDispatch, Surfaces: apiMCP,
		Summary: "Claim the next ready task of a lane, or one by id, with a lease to keep by heartbeat; nothing ready is an answer, not an error",
	},
	{
		Name: OpQueuePeek, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "See what a claim would take in a lane, or every lane: how many are eligible, the next ones, the open attempts",
	},
	{
		Name: OpAttemptStart, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Start a claimed attempt: the task goes to in_progress; for the attempt's holder or who claimed it",
	},
	{
		Name: OpAttemptHeartbeat, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Keep an attempt's lease alive, with an optional progress note; revives an expired attempt nobody took",
	},
	{
		Name: OpAttemptNudge, Kind: KindWrite, Needs: domain.CapDispatch, Surfaces: apiMCP,
		Summary: "Record a probe or a nudge sent to a silent holder: the attempt's nudge count goes up; for the dispatcher that claimed it",
	},
	{
		Name: OpAttemptRecordUsage, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Record what an attempt cost: tokens, cost, turns, tool calls, active time; open or ended, figures not sent stay empty",
	},
	{
		Name: OpAttemptFinish, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Hand in an attempt's result: done ends the task (or sends it to review), partial, blocked and failed block it for a Producer",
	},
	{
		Name: OpAttemptRelease, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Give a claimed task back with a reason: it is ready again in its old place; another's only with force",
	},
	{Name: OpAttemptGet, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP, Summary: "Read one attempt by its id: holder, session, lease state at the clock, progress and how it ended, with its task"},
	{
		Name: OpAttemptList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Read a page of attempts by task, holder, claimer, lane, state, outcome or lease state, oldest heartbeat first",
	},
	// question.ask and question.withdraw: the attempt's actors or the asker, else produce; the op checks the row (W4-06a).
	{
		Name: OpQuestionAsk, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Ask the owner a question on a task, with options and a recommendation; a blocking one makes the task wait in needs_owner",
	},
	{
		Name: OpQuestionAnswer, Kind: KindWrite, Needs: domain.CapAdmin, Surfaces: apiMCP, Relay: true,
		Summary: "Record the owner's answer word for word; the task goes back to work when nothing else waits; a second answer only as a revision",
	},
	{
		Name: OpQuestionWithdraw, Kind: KindWrite, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Withdraw an open question with a note: for its asker or a Producer; the task goes on as after an answer",
	},
	{
		Name: OpQuestionList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiMCP,
		Summary: "Read a page of questions by state, task and blocking, oldest first; with no filter, the open ones: what waits for the owner",
	},
	{Name: OpRunList, Kind: KindRead, Needs: domain.CapRead, Surfaces: apiUI, Summary: "Read a page of the scheduled runs, newest start first, with the age of the last report; they are not tasks"},
	{Name: OpRunReport, Kind: KindWrite, Needs: domain.CapReport, Surfaces: api, Summary: "Report a scheduler's run: its state, times and outcome; a late or repeated report changes nothing (RU-3)"},
	{
		Name: OpFlowSummary, Kind: KindRead, Needs: domain.CapRead, Surfaces: []domain.Surface{domain.SurfaceAPI, domain.SurfaceMCP, domain.SurfaceUI},
		Summary: "Count the open tasks by status, lane, group and flag; the ones needing attention; with a period, the flow numbers",
	},
}

// Catalogue returns every operation the core offers, in a stable order.
func Catalogue() []Entry {
	out := make([]Entry, len(catalogue))
	for i, e := range catalogue {
		e.Surfaces = append([]domain.Surface(nil), e.Surfaces...)
		out[i] = e
	}
	return out
}

// EntryNamed returns the catalogue's entry for an operation.
func EntryNamed(name string) (Entry, bool) {
	e, ok := entry(name)
	e.Surfaces = append([]domain.Surface(nil), e.Surfaces...)
	return e, ok
}

func entry(name string) (Entry, bool) {
	for _, e := range catalogue {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}
