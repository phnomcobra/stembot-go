package messaging

import (
	"testing"

	"github.com/phnomcobra/stembot-go/internal/models"
)

func makePing(src, dest string) models.NetworkMessage {
	ts := 1000.0
	return models.Ping{Src: src, Dest: &dest, Isrc: &src, Timestamp: &ts}
}

func makeTicketRequest(src, dest, formType string) models.NetworkMessage {
	var form models.ControlForm
	switch formType {
	case "sync_process":
		form = models.NewSyncProcess()
	default:
		form = models.GetConfig{}
	}
	ticket := models.NewNetworkTicket(form)
	ticket.Src = src
	ticket.Dest = &dest
	return models.TicketRequest(ticket)
}

func TestApplyNetworkWhitelistDropsDisallowedAndGeneratesError(t *testing.T) {
	ping := makePing("a1", "a2")
	ticket := makeTicketRequest("a1", "a2", "get_config")
	allowed, errors := applyNetworkWhitelist([]models.NetworkMessage{ping, ticket}, []string{"ping"})
	if len(allowed) != 1 || allowed[0].NetworkMessageType() != "ping" {
		t.Fatalf("expected only ping allowed, got %#v", allowed)
	}
	if len(errors) != 1 {
		t.Fatalf("expected 1 error ticket, got %d", len(errors))
	}
	errTicket, kind, ok := models.AsNetworkTicket(errors[0])
	if !ok || kind != "ticket_response" {
		t.Fatalf("expected ticket_response error, got %v", errors[0])
	}
	if errTicket.Src != "a2" || errTicket.Dest == nil || *errTicket.Dest != "a1" {
		t.Fatalf("expected src/dest swapped, got src=%s dest=%v", errTicket.Src, errTicket.Dest)
	}
	if errTicket.Error == nil {
		t.Fatalf("expected error message to be set")
	}
}

func TestApplyControlWhitelistFiltersTicketRequestsByFormType(t *testing.T) {
	allowedTicket := makeTicketRequest("a1", "a2", "sync_process")
	disallowedTicket := makeTicketRequest("a1", "a2", "get_config")
	ping := makePing("a1", "a2")

	allowed, errors := applyControlWhitelist([]models.NetworkMessage{allowedTicket, disallowedTicket, ping}, []string{"sync_process"})
	if len(allowed) != 2 { // allowedTicket + ping (non-ticket passes through)
		t.Fatalf("expected 2 allowed, got %d", len(allowed))
	}
	if len(errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(errors))
	}
}

func TestApplyMaxMessageSizeDropsOversizedTicketAndGeneratesError(t *testing.T) {
	ticket := makeTicketRequest("a1", "a2", "get_config")
	raw, err := models.MarshalNetworkMessage(ticket)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	allowed, errors := applyMaxMessageSize([]models.NetworkMessage{ticket}, uint64(len(raw)-1))
	if len(allowed) != 0 {
		t.Fatalf("expected ticket to be dropped, got %d allowed", len(allowed))
	}
	if len(errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(errors))
	}
}

func TestApplyMaxMessageSizeAllowsSmallMessages(t *testing.T) {
	ping := makePing("a1", "a2")
	allowed, errors := applyMaxMessageSize([]models.NetworkMessage{ping}, 1_000_000)
	if len(allowed) != 1 {
		t.Fatalf("expected ping allowed, got %d", len(allowed))
	}
	if len(errors) != 0 {
		t.Fatalf("expected no errors, got %d", len(errors))
	}
}
