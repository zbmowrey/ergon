package listeners

import laravel "go.laravel.com"

// All lists the listeners the application registers.
var All = []laravel.Listener{ //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
	laravel.Listen(HandleExample),
	laravel.Listen(CountJobProcessed),
}
