// Command agt-control is the agent control and network management CLI,
// mirroring stembot-rust's src/bin/control.rs.
package main

import (
	"fmt"
	"os"

	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/executor"
)

func usage() {
	fmt.Fprintln(os.Stderr, `agt-control: Agent control and network management

Usage:
  agt-control discover <peer_url> [-polling] [-delay seconds] [-ttl seconds]
  agt-control delete [-all] [-agtuuid UUID]
  agt-control stat <agtuuid> [-timeout seconds]
  agt-control bench <agtuuid> [-timeout seconds]
  agt-control put <src_path> <dst_path> [-timeout seconds] [-src-agtuuid UUID] [-dst-agtuuid UUID]
  agt-control run <agtuuid> <command> [-timeout seconds]
  agt-control set-user-key <dst_agtuuid> <objuuid> <passphrase> [-agtuuid UUID] [-delay seconds] [-timeout seconds]
  agt-control test <destinations> [-timeout seconds] [-verbose] [-print-on-failure]`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	cfg := config.Get()
	client := executor.NewAgentClient(cfg.ClientControlURL)

	var err error
	switch os.Args[1] {
	case "discover":
		err = runDiscover(client, os.Args[2:])
	case "delete":
		err = runDelete(client, os.Args[2:])
	case "stat":
		err = runStat(client, os.Args[2:])
	case "bench":
		err = runBench(client, os.Args[2:])
	case "put":
		err = runPut(client, os.Args[2:])
	case "run":
		err = runRun(client, os.Args[2:])
	case "set-user-key":
		err = runSetUserKey(client, os.Args[2:])
	case "test":
		err = runTest(client, os.Args[2:])
	case "-h", "-?", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
