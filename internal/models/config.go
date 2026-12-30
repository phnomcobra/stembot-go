package models

import (
	"fmt"
	"strings"
)

// LogLevel mirrors Rust/Python's LogLevel enum.
type LogLevel int

const (
	LogLevelDebug LogLevel = iota
	LogLevelInfo
	LogLevelWarning
	LogLevelError
	LogLevelCritical
)

func (l LogLevel) String() string {
	switch l {
	case LogLevelDebug:
		return "DEBUG"
	case LogLevelInfo:
		return "INFO"
	case LogLevelWarning:
		return "WARNING"
	case LogLevelError:
		return "ERROR"
	case LogLevelCritical:
		return "CRITICAL"
	default:
		return "INFO"
	}
}

// ParseLogLevel parses a log level string (case-insensitive; "WARN" is
// accepted as an alias for "WARNING").
func ParseLogLevel(s string) (LogLevel, error) {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return LogLevelDebug, nil
	case "INFO":
		return LogLevelInfo, nil
	case "WARNING", "WARN":
		return LogLevelWarning, nil
	case "ERROR":
		return LogLevelError, nil
	case "CRITICAL":
		return LogLevelCritical, nil
	default:
		return LogLevelInfo, fmt.Errorf("unknown log level %q; expected DEBUG, INFO, WARNING, ERROR, or CRITICAL", s)
	}
}

// Config holds the agent's runtime configuration, loaded from the kvstore
// collection with defaults seeded on first run (see internal/config).
type Config struct {
	Agtuuid            string
	Workers            uint32
	SocketHost         string
	SocketPort         uint16
	ClientControlURL   string
	LogLevelApp        LogLevel
	LogLevelAPI        LogLevel
	PeerTimeoutSecs    uint32
	PeerRefreshSecs    uint32
	MaxWeight          uint32
	TicketTimeoutSecs  uint32
	MessageTimeoutSecs uint32
}
