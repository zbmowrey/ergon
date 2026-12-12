// Package routes declares the shell's pages, API, channels and bare routes.
package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// API registers the framework API routes.
func API(route *routing.Router, _ *config.Config) {
	route.Get("/version", version)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
