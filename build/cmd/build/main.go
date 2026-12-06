package main

import (
	"go.uber.org/fx"
	"vyshbuild/build/internal/bootstrap"
)

func main() { fx.New(bootstrap.Options()).Run() }
