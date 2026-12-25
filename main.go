package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usageError()
	}
	switch args[0] {
	case "init-config":
		flags := flag.NewFlagSet("init-config", flag.ContinueOnError)
		path := flags.String("config", "", "private config file path")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *path == "" {
			var err error
			*path, err = defaultConfigPath()
			if err != nil {
				return err
			}
		}
		if err := writeDefaultConfig(*path); err != nil {
			return err
		}
		fmt.Printf("Created private starter config at %s (mode 0600). Edit it before syncing.\n", *path)
		return nil
	case "install-systemd":
		flags := flag.NewFlagSet("install-systemd", flag.ContinueOnError)
		path := flags.String("config", "", "private config file path")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *path == "" {
			var err error
			*path, err = defaultConfigPath()
			if err != nil {
				return err
			}
		}
		return installSystemd(*path)
	case "sync":
		flags := flag.NewFlagSet("sync", flag.ContinueOnError)
		path := flags.String("config", "", "private config file path")
		apply := flags.Bool("apply", false, "apply DNS changes (default is dry-run)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *path == "" {
			var err error
			*path, err = defaultConfigPath()
			if err != nil {
				return err
			}
		}
		cfg, err := loadConfig(*path)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		return runSync(ctx, cfg, *apply)
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return usageError()
	}
}

func usageError() error {
	printUsage()
	return fmt.Errorf("expected a command")
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage:
  headscale-cloudflare-dns-sync init-config [--config PATH]
  headscale-cloudflare-dns-sync sync [--config PATH] [--apply]
  headscale-cloudflare-dns-sync install-systemd [--config PATH]

sync is a dry-run unless --apply is given.`)
}
