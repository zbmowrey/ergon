package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
)

// Channels authorises the two private channels of 06#5 (RT-05, RT-06). The framework refuses a
// guest before a callback runs. Every check that touches data calls the core.
func Channels(channel *routing.Channels) {
	channel.Private("ergon.instance", instance)
	channel.Private("ergon.task.{task}", task)
}

// instance admits any signed-in user. The capability check (read) arrives with the actors of
// phase 2 (S-02); phase 1 has one kind of user.
func instance(*web.Request, *models.User) (bool, error) {
	return true, nil
}

// task admits a signed-in user who may read the task. In phase 1 the probe stands in for it.
func task(r *web.Request, user *models.User) (bool, error) {
	id, err := services.ParseID(r.PathValue("task"))
	if err != nil {
		return false, nil //nolint:nilerr // an id that does not parse names no task: the channel refuses, it does not fail
	}
	_, err = services.From(r).Core.ProbeRead(r, services.UserCaller(user.ID, ""), id)
	if _, refused := domain.RefusalOf(err); refused {
		return false, nil
	}
	return err == nil, err
}
