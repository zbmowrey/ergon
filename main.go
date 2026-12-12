// Command ergon is the Ergon application: web, worker and scheduler in one binary.
package main

import (
	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
