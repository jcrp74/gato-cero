// Package main ejecuta gato-nm-host, el puente Chrome Native Messaging (u32-LE stdio) de Gato Cero.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"gato-cero-go/internal/ipc"
	"gato-cero-go/internal/nmhost"
	"gato-cero-go/internal/proto"
)

func main() {
	// Configuración por entorno.
	pipeName := os.Getenv("GATO_PIPE_NAME")
	if pipeName == "" {
		pipeName = proto.DefaultPipeName
	}
	extID := os.Getenv("GATO_EXTENSION_ID")
	profile := os.Getenv("GATO_CHROME_PROFILE")
	if profile == "" {
		profile = nmhost.DefaultChromeProfile
	}

	// Flags manuales.
	var showHelp bool
	var pipeFlag, extFlag, profileFlag string
	flags := flag.NewFlagSet("gato-nm-host", flag.ContinueOnError)
	flags.BoolVar(&showHelp, "help", false, "muestra ayuda")
	flags.BoolVar(&showHelp, "h", false, "muestra ayuda")
	flags.StringVar(&pipeFlag, "pipe", "", "nombre del pipe IPC (default: "+pipeName+")")
	flags.StringVar(&extFlag, "extension-id", "", "ID de la extensión (default: "+extID+")")
	flags.StringVar(&profileFlag, "profile", "", "perfil de Chrome (default: "+profile+")")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp()
			return
		}
		fmt.Fprintf(os.Stderr, "[gato-nm-host] error en flags: %v\n", err)
		os.Exit(1)
	}
	if showHelp {
		printHelp()
		return
	}

	// Sobrescribir por flags.
	if pipeFlag != "" {
		pipeName = pipeFlag
	}
	if extFlag != "" {
		extID = extFlag
	}
	if profileFlag != "" {
		profile = profileFlag
	}

	// Parsear argumentos posicionales (chrome-extension://<id>/).
	args := flags.Args()
	for _, arg := range args {
		if id, ok := nmhost.ParseChromeOriginArg(arg); ok && extID == "" {
			extID = id
		}
	}

	// Crear cliente IPC.
	client := ipc.NewClient(pipeName)

	// Forward con timeout de 5s.
	forward := func(req proto.IpcRequestPayload) proto.IpcResponsePayload {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resp, err := client.Send(ctx, req)
		if err != nil {
			return proto.IpcResponsePayload{
				Response: proto.IpcResponseError,
				Payload: proto.ErrorPayload{
					Code:    "CORE_UNREACHABLE",
					Message: fmt.Sprintf("failed to reach gato-core pipe '%s': %v", pipeName, err),
				},
			}
		}
		return resp
	}

	// Ejecutar puente stdio. Con puerto persistente (connectNative) consulta órdenes cada ~1 s;
	// con sendNativeMessage (1 frame y EOF) se comporta igual que antes.
	opts := nmhost.BridgeOptions{
		CommandPollInterval: nmhost.DefaultCommandPollInterval,
		Logf: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[gato-nm-host] "+format+"\n", args...)
		},
	}
	processed, err := nmhost.RunStdioBridgeWithOptions(os.Stdin, os.Stdout, extID, profile, forward, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[gato-nm-host] bridge error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "[gato-nm-host] processed %d frames\n", processed)
}

func printHelp() {
	fmt.Fprintf(os.Stderr, "gato-nm-host — Chrome Native Messaging shim para Gato Cero\n")
	fmt.Fprintf(os.Stderr, "  Reads u32-LE length-prefixed JSON from stdin, forwards to gato-core Named Pipe.\n")
	fmt.Fprintf(os.Stderr, "\n")
	fmt.Fprintf(os.Stderr, "Flags:\n")
	fmt.Fprintf(os.Stderr, "  --pipe <v>           nombre del pipe IPC (default: %s)\n", proto.DefaultPipeName)
	fmt.Fprintf(os.Stderr, "  --extension-id <v>   ID de la extensión (default: %s)\n", os.Getenv("GATO_EXTENSION_ID"))
	fmt.Fprintf(os.Stderr, "  --profile <v>        perfil de Chrome (default: %s)\n", nmhost.DefaultChromeProfile)
	fmt.Fprintf(os.Stderr, "  --help, -h           muestra esta ayuda\n")
	fmt.Fprintf(os.Stderr, "\n")
	fmt.Fprintf(os.Stderr, "Argumentos posicionales:\n")
	fmt.Fprintf(os.Stderr, "  chrome-extension://<id>/  ID de la extensión (si no se especifica --extension-id)\n")
}
