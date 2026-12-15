//go:build gatewayonly

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/yetone/magpie/internal/androiddns"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/gui"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/pluginrt"
	"github.com/yetone/magpie/internal/provider"
	_ "github.com/yetone/magpie/plugins/budget"
	_ "github.com/yetone/magpie/plugins/gateway"
	_ "github.com/yetone/magpie/plugins/groups"
	_ "github.com/yetone/magpie/plugins/middleware"
	_ "github.com/yetone/magpie/plugins/otel"
	_ "github.com/yetone/magpie/plugins/redact"
	_ "github.com/yetone/magpie/plugins/rotation"
	_ "github.com/yetone/magpie/plugins/routing"
	_ "github.com/yetone/magpie/plugins/usage"
)

const gatewayUsage = "usage: magpie-gateway [serve|web] [--addr host:port] | version | licenses | help"

func run(version string) {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "serve" || args[0] == "web") {
		args = args[1:]
	}
	addr := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "version", a == "--version", a == "-v":
			fmt.Println("magpie-gateway", version)
			return
		case a == "licenses":
			fmt.Print(notices.Text)
			return
		case a == "help", a == "--help", a == "-h":
			fmt.Println(gatewayUsage)
			return
		case a == "--addr" && i+1 < len(args):
			i++
			addr = args[i]
		case strings.HasPrefix(a, "--addr="):
			addr = strings.TrimPrefix(a, "--addr=")
		default:
			log.Fatal(gatewayUsage)
		}
	}
	if err := serveGateway(version, addr); err != nil {
		log.Fatal(err)
	}
}

// serveGateway runs the gateway and its web UI in one process. The web UI is
// the full page without local agent management: settings.GatewayOnly turns
// agent discovery, account maintenance and the agents' routes off, and the
// GUI hides their pages.
func serveGateway(version, addr string) error {
	androiddns.Install()
	if _, err := appdir.CheckEnv(); err != nil {
		return err
	}
	gateway.Version = version
	plugin.MagpieVersion = version
	netproxy.Install()
	defer plugin.EndHosts()
	if _, err := pluginrt.Refresh(); err != nil {
		return err
	}
	if addr == "" {
		addr = gui.DefaultWebAddr(false)
	}
	w, err := gui.StartWeb(addr, version)
	if err != nil {
		return err
	}
	log.Printf("magpie gateway on %s (web: %s, providers: %s)", gateway.URL(), w.Link, provider.Path())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- w.Wait() }()
	select {
	case <-ctx.Done():
		w.Close()
		return nil
	case err := <-done:
		return err
	}
}
