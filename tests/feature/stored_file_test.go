package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/vite"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// A stored file opens from the task page (01#9.3 item 6, ERG-2046). Files come from workers: the
// browser shows a few safe types in place, saves every other, and never runs one.

const (
	filePolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"
	script     = "<script>document.title='ran'</script>"
	pngHead    = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
)

// storeFile uploads a file to the task as the owner.
func storeFile(t *testing.T, client *laraveltest.Client, task, name, body string) domain.Attachment {
	t.Helper()
	ctx := client.Context()
	up, err := services.From(ctx).Core.UploadAttachment(ctx, ownerCaller, ops.AttachmentUpload{
		Task: task, File: domain.FileInput{FileName: name, Size: int64(len(body))}, Body: strings.NewReader(body),
	})
	if err != nil {
		t.Fatalf("attachment.upload %s: %v", name, err)
	}
	return up.Attachment
}

func contentPath(a domain.Attachment) string { return "/attachments/" + a.ID.String() + "/content" }

func TestTheOwnerOpensAStoredFileFromTheTaskPage(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	_, task, _ := fileRelatedTasks(t, client) // its first attachment is a web link

	for i, c := range []struct {
		name, body, media, disposition string
		opens                          bool
	}{
		{"notes.txt", "plain words", "text/plain; charset=utf-8", "inline; filename=notes.txt", true},
		{"look.png", pngHead, "image/png", "inline; filename=look.png", true},
		{"page.html", "<!doctype html>" + script, "text/html; charset=utf-8", "attachment; filename=page.html", false},
		{"drawing.svg", "<?xml version=\"1.0\"?><svg xmlns=\"http://www.w3.org/2000/svg\">" + script + "</svg>", "text/xml; charset=utf-8", "attachment; filename=drawing.svg", false},
		{"report.pdf", "%PDF-1.4 a page", "application/pdf", "inline; filename=report.pdf", true},
		// With no XML line the bytes read as text: shown as words, never drawn as a picture.
		{"bare.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\">" + script + "</svg>", "text/plain; charset=utf-8", "inline; filename=bare.svg", true},
	} {
		stored := storeFile(t, client, task.Key, c.name, c.body)
		row := at(t, pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props, "attachments", i+1)
		if at(t, row, "href") != contentPath(stored) || at(t, row, "opens") != c.opens {
			t.Errorf("%s on the page: %v", c.name, row)
		}
		res := client.Get(contentPath(stored)).AssertOK()
		if string(res.Body) != c.body {
			t.Errorf("%s: body %q", c.name, res.Body)
		}
		for header, want := range map[string]string{
			"Content-Type": c.media, "Content-Disposition": c.disposition, "X-Content-Type-Options": "nosniff",
			"Content-Security-Policy": filePolicy, "Cache-Control": "private, no-store",
		} {
			if got := res.Header.Get(header); got != want {
				t.Errorf("%s: %s is %q, want %q", c.name, header, got, want)
			}
		}
	}
}

func TestAnAttachmentWithNoBytesHasNoLinkAndNoContent(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	_, task, _ := fileRelatedTasks(t, client)
	ctx := client.Context()
	core := services.From(ctx).Core
	pointer, err := core.AddAttachment(ctx, ownerCaller, ops.AttachmentAdd{Task: task.Key, Attachment: domain.AttachmentInput{Kind: domain.AttachmentPath, Repo: new("know"), Path: new("docs/report.pdf")}})
	if err != nil {
		t.Fatalf("attachment.add: %v", err)
	}
	gone := storeFile(t, client, task.Key, "secret.txt", "stored by mistake")
	if _, err := core.Redact(ctx, ownerCaller, ops.RedactInput{Entity: domain.EntityAttachment, ID: gone.ID.String(), Field: "content", Reason: new("a mistake")}); err != nil {
		t.Fatalf("admin.redact: %v", err)
	}

	props := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props
	for i := range 3 { // the web link, the path, the redacted file
		if row := at(t, props, "attachments", i); at(t, row, "href") != nil || at(t, row, "opens") != false {
			t.Errorf("attachment %d has a file address: %v", i, row)
		}
	}
	client.Get(contentPath(pointer.Attachment)).AssertStatus(http.StatusNotFound)
	client.Get(contentPath(gone)).AssertStatus(http.StatusGone)
	client.Get("/attachments/not-an-id/content").AssertStatus(http.StatusNotFound)
}

// Inertia's client writes an answer it does not know into Ergon's own page, where the file's headers
// do not hold. Signing in sends it to the address the guest asked for, so it must never get the bytes.
func TestAnInertiaVisitNeverGetsAFilesBytes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	_, task, _ := fileRelatedTasks(t, client)
	path := contentPath(storeFile(t, client, task.Key, "notes.txt", "words "+script))
	version, _ := vite.From(client.Context()).ManifestHash()

	guest := client.NewBrowser().WithoutRedirects()
	guest.Get(path).AssertRedirect("/login")
	guest.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).
		Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect(path)
	res := guest.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", version).Get(path).AssertStatus(http.StatusConflict)
	if res.Header.Get("X-Inertia-Location") != path || strings.Contains(string(res.Body), script) {
		t.Errorf("location %q, body %q", res.Header.Get("X-Inertia-Location"), res.Body)
	}
	if body := string(guest.Get(path).AssertOK().Body); body != "words "+script {
		t.Errorf("loaded as a page: %q", body)
	}
}

func TestAStoredFileIsOnlyForAUserWhoMayReadIt(t *testing.T) {
	client := tests.New(t)
	_, task, _ := fileRelatedTasks(t, client)
	path := contentPath(storeFile(t, client, task.Key, "notes.txt", "plain words"))

	res := client.NewBrowser().WithoutRedirects().Get(path).AssertRedirect("/login")
	if strings.Contains(string(res.Body), "plain words") {
		t.Error("a guest was sent the file")
	}
	actor := blindActor(t, client).ID.String()
	ctx := client.Context()
	removed := storeFile(t, client, task.Key, "old.txt", "an old note")
	if _, err := services.From(ctx).Core.RemoveAttachment(ctx, ownerCaller, ops.AttachmentRemove{Attachment: removed.ID.String()}); err != nil {
		t.Fatalf("attachment.remove: %v", err)
	}
	owner := client.Create(factories.User)
	client.ActingAs(&owner).Get(contentPath(removed)).AssertOK() // the owner is admin (04#9)
	blind := client.Create(factories.User, func(u *models.User) { u.ActorID = actor })
	res = client.ActingAs(&blind).Get(path).AssertStatus(http.StatusForbidden)
	if strings.Contains(string(res.Body), "plain words") {
		t.Error("a user who may not read was sent the file")
	}
}
