package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/pardeike/githubcodesearch/internal/config"
	"github.com/pardeike/githubcodesearch/internal/mcp"
	"github.com/pardeike/githubcodesearch/internal/util"
	"github.com/pardeike/githubcodesearch/internal/version"
)

type options struct {
	subcmd    string
	transport string
	httpAddr  string
	configDir string
	logLevel  string
}

func main() {
	runtime.GOMAXPROCS(runtime.NumCPU())
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, remaining, err := parseOptions(args, stderr)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}
	if len(remaining) > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", remaining)
		return 2
	}

	switch opts.subcmd {
	case "version":
		fmt.Fprintf(stdout, "githubcodesearch %s (%s)\n", version.Get(), version.GetCommit())
		return 0
	case "server":
		return runServer(opts, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand: %s\n", opts.subcmd)
		usage(stderr)
		return 2
	}
}

func parseOptions(args []string, stderr io.Writer) (options, []string, error) {
	if len(args) == 0 {
		usage(stderr)
		return options{}, nil, fmt.Errorf("missing subcommand")
	}

	subcmd := args[0]
	if subcmd == "-h" || subcmd == "--help" || subcmd == "help" {
		usage(stderr)
		return options{}, nil, flag.ErrHelp
	}

	opts := options{
		subcmd:    subcmd,
		transport: "stdio",
		httpAddr:  "localhost:8080",
		logLevel:  "info",
	}

	remainingArgs := args[1:]
	if subcmd == "server" && len(remainingArgs) > 0 {
		switch remainingArgs[0] {
		case "stdio":
			opts.transport = "stdio"
			remainingArgs = remainingArgs[1:]
		case "http":
			opts.transport = "http"
			remainingArgs = remainingArgs[1:]
		}
	}

	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", opts.httpAddr, "HTTP server address")
	httpAddr := fs.String("http", "", "Run MCP HTTP server on address")
	configDir := fs.String("configDir", "", "Override GitHubCodeSearch config directory")
	logLevel := fs.String("log-level", opts.logLevel, "Log level: debug|info|warn|error")

	if err := fs.Parse(remainingArgs); err != nil {
		return options{}, nil, err
	}

	opts.httpAddr = *addr
	if *httpAddr != "" {
		opts.transport = "http"
		opts.httpAddr = *httpAddr
	}
	opts.configDir = *configDir
	opts.logLevel = *logLevel

	if subcmd != "server" && subcmd != "version" {
		return options{}, nil, fmt.Errorf("unknown subcommand: %s", subcmd)
	}
	if subcmd == "version" && opts.transport == "http" {
		return options{}, nil, fmt.Errorf("version does not accept server transport flags")
	}

	return opts, fs.Args(), nil
}

func runServer(opts options, stdout, stderr io.Writer) int {
	log := util.NewLogger(opts.logLevel)
	paths, err := config.ResolvePaths(opts.configDir)
	if err != nil {
		fmt.Fprintf(stderr, "failed to resolve config paths: %v\n", err)
		return 1
	}

	server := mcp.NewServer(log, paths)
	server.RegisterCoreTools()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	switch opts.transport {
	case "stdio":
		if err := server.ServeStdio(ctx, os.Stdin, stdout); err != nil && err != context.Canceled {
			fmt.Fprintf(stderr, "server failed: %v\n", err)
			return 1
		}
	case "http":
		log.Infow("starting HTTP MCP server", "addr", opts.httpAddr)
		if err := server.ServeHTTP(ctx, opts.httpAddr); err != nil && err != context.Canceled {
			fmt.Fprintf(stderr, "server failed: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintf(stderr, "unknown transport: %s\n", opts.transport)
		return 2
	}

	return 0
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `githubcodesearch %s

Local MCP server scaffold for GitHub-backed code-corpus search.

Usage:
  githubcodesearch server [stdio|http] [flags]
  githubcodesearch version

Server flags:
  --addr <addr>      HTTP address for "server http" (default localhost:8080)
  --http <addr>      Legacy shortcut for HTTP mode
  --configDir <dir>  Override ~/.githubcodesearch
  --log-level <lvl>  debug|info|warn|error

Examples:
  githubcodesearch server
  githubcodesearch server stdio
  githubcodesearch server http --addr localhost:8080
  githubcodesearch server --http localhost:8080
`, version.Get())
}
