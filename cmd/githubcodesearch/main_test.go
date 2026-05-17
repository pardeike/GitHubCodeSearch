package main

import (
	"bytes"
	"testing"
)

func TestParseServerDefault(t *testing.T) {
	opts, rest, err := parseOptions([]string{"server"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if opts.subcmd != "server" || opts.transport != "stdio" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
}

func TestParseServerStdio(t *testing.T) {
	opts, rest, err := parseOptions([]string{"server", "stdio", "--configDir", "/tmp/gcs"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if opts.transport != "stdio" || opts.configDir != "/tmp/gcs" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
}

func TestParseServerHTTP(t *testing.T) {
	opts, rest, err := parseOptions([]string{"server", "http", "--addr", "localhost:9999"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if opts.transport != "http" || opts.httpAddr != "localhost:9999" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
}

func TestParseVersion(t *testing.T) {
	opts, rest, err := parseOptions([]string{"version"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if opts.subcmd != "version" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(rest) != 0 {
		t.Fatalf("rest = %v", rest)
	}
}
