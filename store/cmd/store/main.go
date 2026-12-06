package main

import (
	"go.uber.org/fx"
	"vyshbuild/store/internal/bootstrap"
)

func main() { fx.New(bootstrap.Options()).Run() }
