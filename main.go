package main

import (
	"flag"
	"fmt"
	"os"

	"bifrost/pkg/netengine"
	"bifrost/pkg/web"
)

func main() {
	mode := flag.String("mode", "client", "Run mode: client or server")
	port := flag.String("port", "8080", "HTTP port for client Web UI")
	flag.Parse()

	switch *mode {
	case "server":
		netengine.StartServer()
	case "client":
		web.StartServer(*port)
	default:
		fmt.Fprintf(os.Stderr, "invalid --mode %q: must be \"client\" or \"server\"\n", *mode)
		os.Exit(1)
	}
}
