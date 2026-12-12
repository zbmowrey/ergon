package domain

import laravel "go.laravel.com"

// Canary D1-core-imports-framework (docs/09-repo-guard-rails.md section 10): the core imports
// the framework, and depguard, go-arch-lint and the closure check must each refuse it.
var frameworkVersion = laravel.Version
