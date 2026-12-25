package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/realtime"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The signal path of docs/06-realtime.md with no socket server (TS-8, 06#10): the adapter, the
// queued Publish job, the envelope, the channels and their authorisation. Task W1-09.

func TestACommittedWriteQueuesOnePublishJobPerSignal(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	client.Freeze()

	id := fileTask(t, client)

	queued.AssertPushedTimes[realtime.Publish](1)
	queued.AssertPushed(func(job queuetest.Job[realtime.Publish]) bool {
		e := job.Job.Envelope
		return e.TaskID != nil && *e.TaskID == id && e.Action == ops.OpTaskCreate &&
			e.Seq != nil && e.TaskVersion != nil && *e.TaskVersion == 1 && job.Job.QueuedAt.Equal(client.Now())
	})
}

// The write is committed when the adapter runs, so a context with no application (a wiring
// mistake) loses the signal and never fails the write (PL-4).
func TestTheAdapterNeverPanicsTheCaller(_ *testing.T) {
	realtime.Adapter{}.Committed(context.Background(), []ops.Signal{{Action: ops.OpTaskCreate}})
}

// secretContext panics on its first use, with a value that must never reach the log.
type secretContext struct{ context.Context }

func (secretContext) Value(any) any { panic("made-up-secret-7f3a") }

// A crash while publishing fails the job with the type of the value, so neither the log nor the
// failed job holds its text (ERG-2425).
func TestACrashWhilePublishingKeepsNoTextOfIt(t *testing.T) {
	sink := capturedLog(t)

	err := realtime.Publish{}.Handle(secretContext{context.Background()})

	lines := sink.All(t)
	if err == nil || len(lines) != 1 {
		t.Fatalf("want a failed job and one log line, got %v and %v", err, lines)
	}
	kept := err.Error() + fmt.Sprint(lines)
	if lines[0]["panic"] != "a string, not shown" || !strings.Contains(err.Error(), "a string, not shown") || strings.Contains(kept, "made-up-secret") {
		t.Errorf("kept %s; want the type of the value and no text of it", kept)
	}
}

// A crash while queueing logs how many signals were lost and the type of the value, not its text,
// which may quote a task or a token (ERG-2425).
func TestACrashWhileQueueingLogsNoTextOfIt(t *testing.T) {
	sink := capturedLog(t)

	realtime.Adapter{}.Committed(secretContext{context.Background()}, []ops.Signal{{Action: ops.OpTaskCreate}})

	lines := sink.All(t)
	if len(lines) != 1 {
		t.Fatalf("want one log line, got %v", lines)
	}
	logged := fmt.Sprint(lines)
	if lines[0]["panic"] != "a string, not shown" || lines[0]["count"] != float64(1) || strings.Contains(logged, "made-up-secret") {
		t.Errorf("logged %s; want the count and the type of the value, and no text of it", logged)
	}
}

func TestARefusedWriteQueuesNothing(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	s := services.From(client.Context())
	_, err := s.Core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: domain.Input{}})
	if err == nil {
		t.Fatal("a task with no title was filed")
	}
	queued.AssertNothingPushed()
}

// The envelope is exactly the four fields of E-8, byte for byte (RT-03, RT-E1): a fifth field
// fails here (the gate canary of 06#10).
func TestPublishSendsExactlyTheEnvelopeOnBothChannels(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	id, seq, version := "0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77", int64(7), int64(1)

	client.Attempt(realtime.Publish{
		Envelope: realtime.Envelope{TaskID: &id, Action: ops.OpTaskCreate, Seq: &seq, TaskVersion: &version},
		QueuedAt: client.Now(),
	}).AssertSucceeded()

	sent := broadcasts.Named(realtime.EventName)
	if len(sent) != 1 {
		t.Fatalf("want one signal broadcast, got %d", len(sent))
	}
	b := sent[0]
	if b.Queued {
		t.Error("the Publish job queued the broadcast again; it must publish at once")
	}
	var channels []string
	for _, c := range b.Channels {
		channels = append(channels, c.String())
	}
	want := []string{"private-ergon.instance", "private-ergon.task." + id}
	if len(channels) != 2 || channels[0] != want[0] || channels[1] != want[1] {
		t.Errorf("channels: got %v, want %v", channels, want)
	}
	golden := `{"task_id":"` + id + `","action":"task.create","seq":7,"task_version":1}`
	if string(b.Data) != golden {
		t.Errorf("payload:\n got %s\nwant %s", b.Data, golden)
	}
}

func TestASignalWithNoTaskGoesToTheInstanceChannelOnly(t *testing.T) {
	channels := realtime.Signal{Envelope: realtime.Envelope{Action: "setting.update"}}.BroadcastOn()
	if len(channels) != 1 || channels[0] != realtime.Instance {
		t.Errorf("got %v, want the instance channel alone", channels)
	}
}

// R4: the worker drops a signal job older than 60 s and does not retry a failed publish.
func TestPublishDropsASignalOlderThanItsMaxAge(t *testing.T) {
	client := tests.New(t)
	broadcasts := broadcasttest.New(client)
	client.Freeze()
	id := "0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77"
	job := func(age time.Duration) realtime.Publish {
		return realtime.Publish{
			Envelope: realtime.Envelope{TaskID: &id, Action: ops.OpTaskCreate},
			QueuedAt: client.Now().Add(-age),
		}
	}

	client.Attempt(job(realtime.MaxAge + time.Second)).AssertDeleted()
	broadcasts.AssertNothingBroadcasted()

	client.Attempt(job(realtime.MaxAge)).AssertSucceeded()
	if n := len(broadcasts.Named(realtime.EventName)); n != 1 {
		t.Errorf("a signal exactly MaxAge old: want it published once, got %d", n)
	}
}

func TestAFailedPublishFailsTheJobWithoutARetry(t *testing.T) {
	if tries := (realtime.Publish{}).JobOptions().Tries; tries != 1 {
		t.Fatalf("Publish allows %d tries; a failed publish must not be retried (RT-12)", tries)
	}
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	id := "0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77"

	client.Attempt(realtime.Publish{
		Envelope: realtime.Envelope{TaskID: &id, Action: ops.OpTaskCreate},
		QueuedAt: client.Now(),
	}).AssertFailed()
}

// reverbNowhere is a reverb broadcast connection to a port nothing listens on. Channel
// authorisation needs one, because only Reverb's secret can sign a subscription.
func reverbNowhere() map[string]string {
	//nolint:gosec // G101: fixed fake credentials for a Reverb that nothing listens on in these tests
	return map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "ergon-test",
		"REVERB_APP_KEY":       "ergon-test-key",
		"REVERB_APP_SECRET":    "ergon-test-secret",
		"REVERB_HOST":          "127.0.0.1",
		"REVERB_PORT":          "1",
		"REVERB_SCHEME":        "http",
	}
}

func authorize(client *laraveltest.Client, channel string) int {
	res := client.Post("/broadcasting/auth", url.Values{"socket_id": {"1234.5678"}, "channel_name": {channel}})
	return res.Status
}

// RT-06 and 06#5.2's deny cases, with no socket server.
func TestChannelAuthorisation(t *testing.T) {
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	user := client.Create(factories.User)
	task := fileTask(t, client)
	missing := "0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77"

	cases := []struct {
		name    string
		client  *laraveltest.Client
		channel string
		want    int
	}{
		{"signed in, instance", client.ActingAs(&user), "private-ergon.instance", 200},
		{"signed in, a task that exists", client.ActingAs(&user), "private-ergon.task." + task, 200},
		{"signed in, an unknown task", client.ActingAs(&user), "private-ergon.task." + missing, 403},
		{"signed in, a malformed task id", client.ActingAs(&user), "private-ergon.task.not-a-uuid", 403},
		{"signed in, another channel", client.ActingAs(&user), "private-example-channel", 403},
		{"no session", client.NewBrowser(), "private-ergon.instance", 403},
		{"no session, a task", client.NewBrowser(), "private-ergon.task." + task, 403},
		{"a bearer token", client.NewBrowser().WithToken("api-token"), "private-ergon.instance", 403},
	}
	for _, c := range cases {
		if got := authorize(c.client, c.channel); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestAnAllowedSubscriptionIsSigned(t *testing.T) {
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	user := client.Create(factories.User)

	res := client.ActingAs(&user).Post("/broadcasting/auth",
		url.Values{"socket_id": {"1234.5678"}, "channel_name": {"private-ergon.instance"}}).AssertOK()
	var body struct {
		Auth string `json:"auth"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil || body.Auth == "" {
		t.Fatalf("want a signed auth string, got %q (%v)", res.Body, err)
	}
}
