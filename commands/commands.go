// Package commands holds the console commands and the scheduled ticks of the application.
package commands

import laravel "go.laravel.com"

// All lists the console commands the application registers.
var All = []laravel.Command{ //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
	&Inspire{},
	&OwnerToken{},
	&OwnerLogin{},
	&PasskeyEnrol{},
	&PasskeyList{},
	&PasskeyRemove{},
}
