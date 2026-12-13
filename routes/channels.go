package routes

import (
	"slices"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
)

// Channels authorises the two private channels of 06#5 (RT-05, RT-06; S-14). The framework
// refuses a guest, an expired session and a bearer token before a callback runs: channels take
// the dashboard's session only. Every check calls the core as the session's actor (SP-10).
func Channels(channel *routing.Channels) {
	channel.Private("ergon.instance", instance)
	channel.Private("ergon.task.{task}", task)
}

// instance admits a signed-in user whose actor holds read (06#5.2): the core answers actor.me as
// that actor, so an unknown or disabled actor is refused there, and one without read here.
func instance(r *web.Request, user *models.User) (bool, error) {
	me, err := services.From(r).Core.Me(r, services.UserCaller(user.ActorID, ""))
	if _, refused := domain.RefusalOf(err); refused {
		return false, nil
	}
	return err == nil && slices.Contains(me.Capabilities, domain.CapRead), err
}

// task admits a signed-in user whose actor may read the task (SP-10, decision W2-18a).
func task(r *web.Request, user *models.User) (bool, error) {
	id, err := services.ParseID(r.PathValue("task"))
	if err != nil {
		return false, nil //nolint:nilerr // an id that does not parse names no task: the channel refuses, it does not fail
	}
	_, err = services.From(r).Core.GetTask(r, services.UserCaller(user.ActorID, ""), id.String())
	if _, refused := domain.RefusalOf(err); refused {
		return false, nil
	}
	return err == nil, err
}
