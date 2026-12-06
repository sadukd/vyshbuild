package main

import (
	"go.uber.org/fx"
	"vyshbuild/gateway/internal/bootstrap"
)

func main() { fx.New(bootstrap.Options()).Run() }
