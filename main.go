package main

import (
	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
