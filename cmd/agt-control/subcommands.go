package main

import (
	"flag"
	"fmt"

	"github.com/phnomcobra/stembot-go/internal/cli"
	"github.com/phnomcobra/stembot-go/internal/executor"
)

func runDiscover(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	polling := fs.Bool("polling", false, "Enable polling mode for continuous discovery updates")
	delay := fs.Uint64("delay", 0, "Delay making discovery request for n seconds")
	ttl := fs.Float64("ttl", 0, "Time-to-live for the discovery in seconds")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("discover requires a peer_url argument")
	}
	peerURL := fs.Arg(0)
	var delayPtr *uint64
	if *delay != 0 {
		delayPtr = delay
	}
	var ttlPtr *float64
	if *ttl != 0 {
		ttlPtr = ttl
	}
	return cli.CmdDiscover(client, peerURL, *polling, delayPtr, ttlPtr)
}

func runDelete(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("delete", flag.ExitOnError)
	all := fs.Bool("all", false, "Delete all agents")
	agtuuid := fs.String("agtuuid", "", "Delete a specific agent by UUID")
	fs.Parse(args)
	return cli.CmdDelete(client, *all, *agtuuid)
}

func runStat(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("stat", flag.ExitOnError)
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("stat requires an agtuuid argument")
	}
	return cli.CmdStat(client, fs.Arg(0), *timeout)
}

func runBench(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds per operation")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("bench requires an agtuuid argument")
	}
	return cli.CmdBench(client, fs.Arg(0), *timeout)
}

func runPut(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("put", flag.ExitOnError)
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds")
	srcAgtuuid := fs.String("src-agtuuid", "", "Source agent UUID (reads from local filesystem if omitted)")
	dstAgtuuid := fs.String("dst-agtuuid", "", "Destination agent UUID (writes to local filesystem if omitted)")
	fs.Parse(args)
	if fs.NArg() < 2 {
		return fmt.Errorf("put requires src_path and dst_path arguments")
	}
	return cli.CmdPut(client, fs.Arg(0), fs.Arg(1), *timeout, *srcAgtuuid, *dstAgtuuid)
}

func runRun(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds")
	fs.Parse(args)
	if fs.NArg() < 2 {
		return fmt.Errorf("run requires agtuuid and command arguments")
	}
	return cli.CmdRun(client, fs.Arg(0), fs.Arg(1), *timeout)
}

func runSetUserKey(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("set-user-key", flag.ExitOnError)
	agtuuid := fs.String("agtuuid", "", "Agent UUID associated with the user key")
	delay := fs.Uint64("delay", 0, "Delay in seconds before creating the user key")
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds")
	fs.Parse(args)
	if fs.NArg() < 3 {
		return fmt.Errorf("set-user-key requires dst_agtuuid, objuuid, and passphrase arguments")
	}
	var delayPtr *uint64
	if *delay != 0 {
		delayPtr = delay
	}
	return cli.CmdSetUserKey(client, fs.Arg(0), fs.Arg(1), fs.Arg(2), *agtuuid, delayPtr, *timeout)
}

func runTest(client *executor.AgentClient, args []string) error {
	fs := flag.NewFlagSet("test", flag.ExitOnError)
	timeout := fs.Uint64("timeout", 15, "Timeout in seconds")
	verbose := fs.Bool("verbose", false, "Pretty print every ticket before asserting")
	printOnFailure := fs.Bool("print-on-failure", false, "Pretty print tickets that fail an assertion")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("test requires a comma-separated destinations argument")
	}
	return cli.CmdTest(client, fs.Arg(0), *timeout, *verbose, *printOnFailure)
}
