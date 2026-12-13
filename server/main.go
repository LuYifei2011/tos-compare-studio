package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	appconfig "compare-studio"
	tosapp "github.com/LuYifei2011/tos-app-kit/go"
	"github.com/LuYifei2011/tos-app-kit/go/files"
)

const operationTimeout = 5 * time.Minute

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	config := appconfig.Load()
	dev := flag.Bool("dev", false, "use loopback development mode without TOS login")
	listen := flag.String("listen", "127.0.0.1:18947", "development listener")
	web := flag.String("web", "dist", "development static web directory")
	flag.Parse()
	var listener net.Listener
	var err error
	if *dev {
		listener, err = tosapp.ListenLoopback(*listen)
	} else {
		if err := tosapp.RequireNonRoot(); err != nil {
			return err
		}
		listener, err = tosapp.SystemdListener()
	}
	if err != nil {
		return err
	}
	app := &application{config: config, web: *web, dev: *dev, inspections: make(chan struct{}, 4)}
	if *dev {
		app.demo = newDemoStore()
	} else {
		app.client = tosapp.NewPlatformClient()
		defer app.client.CloseIdleConnections()
		app.verify = verifySession(app.client)
		app.files, err = files.NewHandler(files.Options{AppID: config.ID, MaxEntries: 20_000})
		if err != nil {
			listener.Close()
			return err
		}
		defer app.files.Close()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("%s %s listening on %s (development=%t)", config.ID, config.Version, listener.Addr(), *dev)
	server := tosapp.NewHTTPServer(app)
	server.WriteTimeout = operationTimeout + time.Minute
	return tosapp.Serve(ctx, server, listener, tosapp.ServeOptions{})
}
