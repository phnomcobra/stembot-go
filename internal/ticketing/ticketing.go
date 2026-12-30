// Package ticketing implements ticket management for routed control forms,
// mirroring Rust's ticketing.rs.
package ticketing

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func unixNow() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// ReadTicket retrieves a ticket by UUID, populating hops if tracing is
// enabled. Returns ok=false if no ticket with the given UUID exists.
func ReadTicket(form models.ControlFormTicket) (models.ControlFormTicket, bool, error) {
	tickets, err := collections.OpenTickets()
	if err != nil {
		return models.ControlFormTicket{}, false, err
	}
	traces, err := collections.OpenTraces()
	if err != nil {
		return models.ControlFormTicket{}, false, err
	}

	matches, err := tickets.Find([]dao.Query{{Attribute: "tckuuid", Expression: form.Tckuuid}})
	if err != nil {
		return models.ControlFormTicket{}, false, err
	}
	if len(matches) == 0 {
		return models.ControlFormTicket{}, false, nil
	}
	ticket := matches[0]
	if ticket.Value.Tracing {
		traceMatches, err := traces.Find([]dao.Query{{Attribute: "tckuuid", Expression: ticket.Value.Tckuuid}})
		if err != nil {
			return models.ControlFormTicket{}, false, err
		}
		hops := make([]models.Hop, 0, len(traceMatches))
		for _, t := range traceMatches {
			hops = append(hops, t.Value.Hop())
		}
		ticket.Value.Hops = hops
	}
	ticket.Value.FormType = "read_ticket"
	return ticket.Value, true, nil
}

// CloseTicket deletes a ticket by UUID.
func CloseTicket(form models.CloseTicket) error {
	tickets, err := collections.OpenTickets()
	if err != nil {
		return err
	}
	_, err = tickets.Pop([]dao.Query{{Attribute: "tckuuid", Expression: form.Tckuuid}})
	return err
}

// CheckTicket populates create_time and service_time from the stored
// ticket, if any.
func CheckTicket(form models.CheckTicket) (models.CheckTicket, error) {
	tickets, err := collections.OpenTickets()
	if err != nil {
		return form, err
	}
	matches, err := tickets.Find([]dao.Query{{Attribute: "tckuuid", Expression: form.Tckuuid}})
	if err != nil {
		return form, err
	}
	if len(matches) > 0 {
		ticket := matches[0].Value
		createTime := ticket.CreateTime
		form.CreateTime = &createTime
		form.ServiceTime = ticket.ServiceTime
	}
	return form, nil
}

// ServiceTicket updates a ticket with the serviced control form and service time.
func ServiceTicket(networkTicket models.NetworkTicket) error {
	tickets, err := collections.OpenTickets()
	if err != nil {
		return err
	}
	matches, err := tickets.Find([]dao.Query{{Attribute: "tckuuid", Expression: networkTicket.Tckuuid}})
	if err != nil {
		return err
	}
	for _, ticket := range matches {
		ticket.Value.Form = networkTicket.Form
		ticket.Value.Error = networkTicket.Error
		serviceTime := unixNow()
		ticket.Value.ServiceTime = &serviceTime
		if err := ticket.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ServiceTrace upserts a hop trace into the traces collection.
func ServiceTrace(trace models.TicketTraceResponse) error {
	traces, err := collections.OpenTraces()
	if err != nil {
		return err
	}
	_, err = traces.UpsertObject(trace)
	return err
}

// DedupTrace deduplicates trace messages for a ticket to prevent infinite
// loops. ticketType is "ticket_request" or "ticket_response". Returns
// ok=false if tracing is disabled or this is a duplicate hop.
func DedupTrace(networkTicket models.NetworkTicket, ticketType string) (models.TicketTraceResponse, bool, error) {
	if !networkTicket.Tracing {
		return models.TicketTraceResponse{}, false, nil
	}
	traces, err := collections.OpenTraces()
	if err != nil {
		return models.TicketTraceResponse{}, false, err
	}
	matches, err := traces.Find([]dao.Query{
		{Attribute: "tckuuid", Expression: networkTicket.Tckuuid},
		{Attribute: "network_ticket_type", Expression: ticketType},
	})
	if err != nil {
		return models.TicketTraceResponse{}, false, err
	}
	if len(matches) > 0 {
		for _, trace := range matches {
			trace.Value.HopTime = unixNow()
			if err := trace.Commit(); err != nil {
				return models.TicketTraceResponse{}, false, err
			}
		}
		return models.TicketTraceResponse{}, false, nil
	}

	var dest *string
	if ticketType == "ticket_request" {
		src := networkTicket.Src
		dest = &src
	} else {
		dest = networkTicket.Dest
	}
	trace := models.TicketTraceResponse{
		Src:               config.Get().Agtuuid,
		Dest:              dest,
		Tckuuid:           networkTicket.Tckuuid,
		NetworkTicketType: ticketType,
		HopTime:           unixNow(),
	}
	if _, err := traces.UpsertObject(trace); err != nil {
		return models.TicketTraceResponse{}, false, err
	}
	return trace, true, nil
}

// ExpireTickets removes tickets and traces that have exceeded the
// configured timeout period.
func ExpireTickets() error {
	cutoff := unixNow() - float64(config.Get().TicketTimeoutSecs)
	cutoffExpr := fmt.Sprintf("$lt:%v", cutoff)

	tickets, err := collections.OpenTickets()
	if err != nil {
		return err
	}
	expiredTickets, err := tickets.Pop([]dao.Query{{Attribute: "create_time", Expression: cutoffExpr}})
	if err != nil {
		return err
	}
	for _, t := range expiredTickets {
		slog.Warn("expiring ticket", "form_type", t.Value.FormType, "tckuuid", t.Value.Tckuuid)
	}

	traces, err := collections.OpenTraces()
	if err != nil {
		return err
	}
	expiredTraces, err := traces.Pop([]dao.Query{{Attribute: "hop_time", Expression: cutoffExpr}})
	if err != nil {
		return err
	}
	for _, t := range expiredTraces {
		slog.Debug("expiring trace", "tckuuid", t.Value.Tckuuid)
	}
	return nil
}
