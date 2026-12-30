// Package cli implements the agt-control subcommands, mirroring Rust's
// src/cli/*.rs modules.
package cli

import (
	"fmt"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

const (
	KB = 1024
	MB = 1024 * 1024
	GB = 1024 * 1024 * 1024
)

func FormatBytes(n float64) string {
	switch {
	case n < KB:
		return fmt.Sprintf("%.0f B", n)
	case n < MB:
		return fmt.Sprintf("%.1f KB", n/KB)
	case n < GB:
		return fmt.Sprintf("%.1f MB", n/MB)
	default:
		return fmt.Sprintf("%.1f GB", n/GB)
	}
}

func FormatDuration(seconds float64) string {
	sign := ""
	if seconds < 0 {
		sign = "-"
	}
	s := seconds
	if s < 0 {
		s = -s
	}
	switch {
	case s < 60:
		return fmt.Sprintf("%s%.0fs", sign, s)
	case s < 3600:
		return fmt.Sprintf("%s%.1fm", sign, s/60)
	case s < 86400:
		return fmt.Sprintf("%s%.1fh", sign, s/3600)
	default:
		return fmt.Sprintf("%s%.1fd", sign, s/86400)
	}
}

func FormatBandwidth(bps float64) string {
	switch {
	case bps < KB:
		return fmt.Sprintf("%.0f B/s", bps)
	case bps < MB:
		return fmt.Sprintf("%.1f KB/s", bps/KB)
	case bps < GB:
		return fmt.Sprintf("%.1f MB/s", bps/MB)
	default:
		return fmt.Sprintf("%.1f GB/s", bps/GB)
	}
}

// PollTicket polls a ticket via CheckTicket until serviced or timeoutSecs
// elapses, then reads and closes it.
func PollTicket(client *executor.AgentClient, ticket models.ControlFormTicket, timeoutSecs uint64) models.ControlFormTicket {
	start := time.Now()

	createTime := ticket.CreateTime
	check := models.CheckTicket{Tckuuid: ticket.Tckuuid, CreateTime: &createTime}
	for time.Since(start) < time.Duration(timeoutSecs)*time.Second && check.ServiceTime == nil {
		resp, err := client.SendControlForm(check)
		if err != nil {
			fmt.Printf("poll error: %v\n", err)
			break
		}
		updated, ok := resp.(models.CheckTicket)
		if !ok {
			break
		}
		check = updated
		if check.ServiceTime == nil {
			time.Sleep(time.Second)
		}
	}

	read := ticket
	read.FormType = "read_ticket"
	result, err := client.SendTicket(read)
	if err != nil {
		fmt.Printf("read ticket error: %v\n", err)
		result = read
	}

	if _, err := client.SendControlForm(models.CloseTicket{Tckuuid: ticket.Tckuuid}); err != nil {
		fmt.Printf("close ticket error: %v\n", err)
	}

	return result
}

func border(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '='
	}
	return string(b)
}

// Border70 returns a 70-character "=" divider used across CLI output.
func Border70() string { return border(70) }
