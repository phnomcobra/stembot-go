// Command agt-configure seeds the agent's offline kvstore configuration
// (socket host/port, timeouts, log levels, user keys), mirroring
// stembot-rust's src/bin/configure.rs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/phnomcobra/stembot-go/internal/crypto"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func main() {
	var (
		agtuuid            = flag.String("agtuuid", "", "Agent identifier")
		port               = flag.Uint("port", 0, "Server TCP port")
		host               = flag.String("host", "", "Server host address")
		clientURL          = flag.String("client-url", "", "Set the agent client control URL")
		workers            = flag.Uint("workers", 0, "Number of worker processes")
		logLevelApp        = flag.String("log-level-app", "", "Application log level (DEBUG/INFO/WARNING/ERROR/CRITICAL)")
		logLevelAPI        = flag.String("log-level-api", "", "API/framework log level (DEBUG/INFO/WARNING/ERROR/CRITICAL)")
		peerTimeoutSecs    = flag.Uint("peer-timeout-secs", 0, "Seconds before an unresponsive peer is considered dead")
		peerRefreshSecs    = flag.Uint("peer-refresh-secs", 0, "Seconds between peer refresh cycles")
		maxWeight          = flag.Uint("max-weight", 0, "Maximum route weight for routing decisions")
		ticketTimeoutSecs  = flag.Uint("ticket-timeout-secs", 0, "Seconds before a ticket is considered expired")
		messageTimeoutSecs = flag.Uint("message-timeout-secs", 0, "Seconds before a pending message is discarded")
		clientLocal        = flag.Bool("client-local", false, "Set client control URL to local host (http://127.0.0.1:<port>/control)")
		view               = flag.Bool("view", false, "View current configuration settings")
		loadEnv            = flag.Bool("load-env", false, "Load configuration from environment variables")
		userKeyObjuuid     = flag.String("user-key-objuuid", "", "UUID identifying the shared passphrase-derived user key")
		userKeyPassphrase  = flag.String("user-key-passphrase", "", "Passphrase used to derive the user key")
		userKeyAgtuuid     = flag.String("user-key-agtuuid", "", "Agent UUID associated with the user key")
	)
	flag.Parse()

	store, err := dao.NewKVStore(dao.DbPath("kvstore"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to open kvstore:", err)
		os.Exit(1)
	}

	if *loadEnv {
		fmt.Println("Loading configuration from environment variables...")
		if err := loadFromEnvironment(store); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println("Successfully loaded configuration from environment variables")
	}

	setStr := func(key, val string, label string) {
		if val == "" {
			return
		}
		raw, _ := json.Marshal(val)
		if err := store.Commit(key, raw); err != nil {
			fmt.Fprintf(os.Stderr, "failed to set %s: %v\n", key, err)
			return
		}
		fmt.Printf("Set %s: %s\n", label, val)
	}
	setUint := func(key string, val uint, set bool, label string) {
		if !set {
			return
		}
		raw, _ := json.Marshal(val)
		if err := store.Commit(key, raw); err != nil {
			fmt.Fprintf(os.Stderr, "failed to set %s: %v\n", key, err)
			return
		}
		fmt.Printf("Set %s: %d\n", label, val)
	}

	setStr("agtuuid", *agtuuid, "Agent UUID")
	setStr("socket_host", *host, "Host")
	setUint("socket_port", *port, *port != 0, "Port")
	setStr("client_control_url", *clientURL, "Client Control URL")
	setUint("workers", *workers, *workers != 0, "Workers")
	setStr("log_level_app", strings.ToUpper(*logLevelApp), "App Log Level")
	setStr("log_level_api", strings.ToUpper(*logLevelAPI), "API Log Level")
	setUint("peer_timeout_secs", *peerTimeoutSecs, *peerTimeoutSecs != 0, "Peer Timeout Secs")
	setUint("peer_refresh_secs", *peerRefreshSecs, *peerRefreshSecs != 0, "Peer Refresh Secs")
	setUint("max_weight", *maxWeight, *maxWeight != 0, "Max Weight")
	setUint("ticket_timeout_secs", *ticketTimeoutSecs, *ticketTimeoutSecs != 0, "Ticket Timeout Secs")
	setUint("message_timeout_secs", *messageTimeoutSecs, *messageTimeoutSecs != 0, "Message Timeout Secs")

	if *clientLocal {
		p := *port
		if p == 0 {
			p = 8080
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/control", p)
		setStr("client_control_url", url, "Client Control URL")
	}

	if *userKeyObjuuid != "" && *userKeyPassphrase != "" {
		km, err := crypto.NewKeyManager()
		if err != nil {
			fmt.Fprintln(os.Stderr, "failed to initialize key manager:", err)
			os.Exit(1)
		}
		if err := km.CreateUserKey(*userKeyObjuuid, *userKeyPassphrase, *userKeyAgtuuid); err != nil {
			fmt.Fprintln(os.Stderr, "failed to create user key:", err)
			os.Exit(1)
		}
		fmt.Println("Loaded passphrase-derived user key")
	} else if *userKeyObjuuid != "" || *userKeyPassphrase != "" {
		fmt.Fprintln(os.Stderr, "--user-key-objuuid and --user-key-passphrase must be set together")
		os.Exit(1)
	}

	if *view {
		displayConfig(store)
	}
}

func loadFromEnvironment(store *dao.KVStore) error {
	setFromEnv := func(envVar, key string) {
		if v, ok := os.LookupEnv(envVar); ok {
			raw, _ := json.Marshal(v)
			if err := store.Commit(key, raw); err == nil {
				fmt.Printf("Loaded %s: %s\n", envVar, v)
			}
		}
	}
	setFromEnv("AGT_UUID", "agtuuid")
	setFromEnv("AGT_HOST", "socket_host")
	setFromEnv("AGT_CLIENT_CONTROL_URL", "client_control_url")

	setUintFromEnv := func(envVar, key string) {
		if v, ok := os.LookupEnv(envVar); ok {
			if n, err := strconv.ParseUint(v, 10, 32); err == nil {
				raw, _ := json.Marshal(n)
				if err := store.Commit(key, raw); err == nil {
					fmt.Printf("Loaded %s: %s\n", envVar, v)
				}
			}
		}
	}
	setUintFromEnv("AGT_PORT", "socket_port")
	setUintFromEnv("AGT_WORKERS", "workers")
	setUintFromEnv("AGT_PEER_TIMEOUT_SECS", "peer_timeout_secs")
	setUintFromEnv("AGT_PEER_REFRESH_SECS", "peer_refresh_secs")
	setUintFromEnv("AGT_MAX_WEIGHT", "max_weight")
	setUintFromEnv("AGT_TICKET_TIMEOUT_SECS", "ticket_timeout_secs")
	setUintFromEnv("AGT_MESSAGE_TIMEOUT_SECS", "message_timeout_secs")

	setLevelFromEnv := func(envVar, key string) {
		if v, ok := os.LookupEnv(envVar); ok {
			if _, err := models.ParseLogLevel(v); err == nil {
				raw, _ := json.Marshal(strings.ToUpper(v))
				if err := store.Commit(key, raw); err == nil {
					fmt.Printf("Loaded %s: %s\n", envVar, v)
				}
			}
		}
	}
	setLevelFromEnv("AGT_LOG_LEVEL_APP", "log_level_app")
	setLevelFromEnv("AGT_LOG_LEVEL_API", "log_level_api")

	objuuid, hasObjuuid := os.LookupEnv("AGT_USER_KEY_OBJUUID")
	passphrase, hasPassphrase := os.LookupEnv("AGT_USER_KEY_PASSPHRASE")
	agtuuid := os.Getenv("AGT_USER_KEY_AGTUUID")
	switch {
	case hasObjuuid && hasPassphrase:
		km, err := crypto.NewKeyManager()
		if err != nil {
			return err
		}
		if err := km.CreateUserKey(objuuid, passphrase, agtuuid); err != nil {
			return err
		}
		fmt.Println("Loaded passphrase-derived user key")
	case hasObjuuid || hasPassphrase:
		return fmt.Errorf("AGT_USER_KEY_OBJUUID and AGT_USER_KEY_PASSPHRASE must be set together")
	}
	return nil
}

func displayConfig(store *dao.KVStore) {
	all, err := store.GetAll()
	if err != nil {
		all = nil
	}
	get := func(key string) string {
		raw, ok := all[key]
		if !ok || raw == nil || string(raw) == "null" {
			return "(not set)"
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return "(not set)"
		}
		return fmt.Sprintf("%v", v)
	}
	fmt.Println()
	fmt.Println(strings.Repeat("=", 50))
	fmt.Println("Current Configuration")
	fmt.Println(strings.Repeat("=", 50))
	items := [][2]string{
		{"Client Control URL", get("client_control_url")},
		{"Agent ID", get("agtuuid")},
		{"Socket Host", get("socket_host")},
		{"Socket Port", get("socket_port")},
		{"Workers", get("workers")},
		{"Log Level App", get("log_level_app")},
		{"Log Level API", get("log_level_api")},
		{"Peer Timeout Secs", get("peer_timeout_secs")},
		{"Peer Refresh Secs", get("peer_refresh_secs")},
		{"Max Weight", get("max_weight")},
		{"Ticket Timeout Secs", get("ticket_timeout_secs")},
		{"Message Timeout Secs", get("message_timeout_secs")},
	}
	for _, item := range items {
		fmt.Printf("%-25s %s\n", item[0]+":", item[1])
	}
	fmt.Println(strings.Repeat("=", 50))
	fmt.Println()
}
