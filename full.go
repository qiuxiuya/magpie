//go:build !gatewayonly

package main

import (
	"github.com/yetone/magpie/internal/cli"
	_ "github.com/yetone/magpie/plugins/all"
)

func run(version string) { cli.Main(version) }
