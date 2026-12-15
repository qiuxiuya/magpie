//go:build gatewayonly

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/yetone/magpie/internal/androiddns"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/pluginrt"
	"github.com/yetone/magpie/internal/provider"
	_ "github.com/yetone/magpie/plugins/budget"
	_ "github.com/yetone/magpie/plugins/groups"
	_ "github.com/yetone/magpie/plugins/middleware"
	_ "github.com/yetone/magpie/plugins/otel"
	_ "github.com/yetone/magpie/plugins/redact"
	_ "github.com/yetone/magpie/plugins/routing"
)

func run(version string) {
	const usage = "usage: magpie-gateway [serve|version|licenses|help]"
	if len(os.Args) > 2 {
		log.Fatal(usage)
	}
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "serve":
		case "version", "--version", "-v":
			fmt.Println("magpie-gateway", version)
			return
		case "licenses":
			fmt.Print(notices.Text)
			return
		case "help", "--help", "-h":
			fmt.Println(usage)
			return
		default:
			log.Fatal(usage)
		}
	}
	if err := serveGateway(version); err != nil {
		log.Fatal(err)
	}
}

func serveGateway(version string) error {
	androiddns.Install()
	if _, err := appdir.CheckEnv(); err != nil {
		return err
	}
	gateway.Version, gateway.Serves = version, "serve"
	plugin.MagpieVersion = version
	netproxy.Install()
	defer plugin.EndHosts()
	if _, err := pluginrt.Refresh(); err != nil {
		return err
	}
	catalog.Seed()
	go catalog.KeepFresh()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("magpie gateway on %s (providers: %s)", gateway.URL(), provider.Path())
	return gateway.New().ListenAndServe(ctx)
}
