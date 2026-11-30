package main

import (
	"context"
	"flag"
	"fmt"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/composition"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	runtime := flag.String("runtime", composition.RuntimePath(), "private existing absolute runtime directory (0700)")
	state := flag.String("state", composition.StatePath(), "private existing durable state directory (0700)")
	version := flag.Bool("version", false, "print product version")
	mode := flag.String("mode", string(composition.ModeLocal), "daemon mode: local or coletor")
	machine := flag.String("machine", "", "serve the IPC relay for this registered computer")
	invite := flag.String("invite-machine", "", "serve a one-use collector invitation")
	bootstrap := flag.String("bootstrap-machine", "", "serve the initial collector migration")
	flag.Parse()
	if *version {
		fmt.Println("InfraNet " + ipc.ProductVersion)
		return
	}
	if os.Getuid() == 0 {
		fmt.Fprintln(os.Stderr, "daemon requires a non-root technician UID")
		os.Exit(1)
	}
	if *machine != "" || *invite != "" || *bootstrap != "" {
		id := *machine
		if *invite != "" {
			id = *invite
		}
		if *bootstrap != "" {
			id = *bootstrap
		}
		if ipc.RunCollectorRelay(*runtime, id, *invite != "", *bootstrap != "", os.Stdin, os.Stdout) != nil {
			fmt.Fprintln(os.Stderr, "collector relay unavailable")
			os.Exit(1)
		}
		return
	}
	selected := composition.Mode(*mode)
	if selected != composition.ModeLocal && selected != composition.ModeCollector {
		fmt.Fprintln(os.Stderr, "invalid daemon mode")
		os.Exit(1)
	}
	os.Setenv("INFRADESKTOP_STATE", *state)
	serve(*runtime, selected)
}

func serve(runtime string, mode composition.Mode) {
	server, e := composition.DaemonWithMode(runtime, mode)
	if e != nil {
		fmt.Fprintln(os.Stderr, "cannot open private runtime endpoint")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if mode == composition.ModeLocal {
		fmt.Println("InfraNet local service ready")
	} else {
		fmt.Println("InfraNet collector service ready")
	}
	if e = server.Serve(ctx); e != nil {
		fmt.Fprintln(os.Stderr, "daemon transport stopped")
		os.Exit(1)
	}
}
