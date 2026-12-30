// Package messaging implements the message queue and forwarding system for
// network message delivery, mirroring Rust's messaging.rs.
package messaging

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func unixNow() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// PushNetworkMessage adds a message to the in-memory message queue.
func PushNetworkMessage(message models.NetworkMessage) error {
	messages, err := collections.OpenMessages()
	if err != nil {
		return err
	}
	_, err = messages.UpsertObject(models.NetworkMessageBox{Msg: message})
	return err
}

// PullNetworkMessages retrieves all messages destined for request.Isrc, plus
// messages destined for agents that route through it as a gateway.
func PullNetworkMessages(request models.NetworkMessagesRequest) ([]models.NetworkMessage, error) {
	isrc := ""
	if request.Isrc != nil {
		isrc = *request.Isrc
	}

	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return nil, err
	}
	routeObjs, err := routesCol.Find(nil)
	if err != nil {
		return nil, err
	}
	type gw struct {
		weight  int64
		gtwuuid string
	}
	gatewayMap := map[string]gw{}
	for _, r := range routeObjs {
		existing, ok := gatewayMap[r.Value.Agtuuid]
		if !ok || existing.weight > r.Value.Weight {
			gatewayMap[r.Value.Agtuuid] = gw{weight: r.Value.Weight, gtwuuid: r.Value.Gtwuuid}
		}
	}

	agtuuids := []string{isrc}
	for agtuuid, g := range gatewayMap {
		if g.gtwuuid == isrc {
			agtuuids = append(agtuuids, agtuuid)
		}
	}

	messagesCol, err := collections.OpenMessages()
	if err != nil {
		return nil, err
	}
	var result []models.NetworkMessage
	for _, agtuuid := range agtuuids {
		var popped []*dao.Object[models.NetworkMessageBox]
		if request.Limit != nil {
			remaining := int(*request.Limit) - len(result)
			if remaining <= 0 {
				break
			}
			popped, err = messagesCol.PopLimited([]dao.Query{{Attribute: "dest", Expression: agtuuid}}, remaining)
		} else {
			popped, err = messagesCol.Pop([]dao.Query{{Attribute: "dest", Expression: agtuuid}})
		}
		if err != nil {
			return nil, err
		}
		for _, obj := range popped {
			result = append(result, obj.Value.Msg)
		}
	}
	return result, nil
}

// errorTicketResponse builds the TicketResponse error re-queued for a
// dropped TicketRequest, with src/dest swapped (matching the rust/python
// error-response convention used throughout filter_network_messages).
func errorTicketResponse(ticket models.NetworkTicket, errMsg string) models.NetworkMessage {
	oldSrc := ticket.Src
	oldDest := ""
	if ticket.Dest != nil {
		oldDest = *ticket.Dest
	}
	ticket.Src = oldDest
	ticket.Dest = &oldSrc
	ticket.Error = &errMsg
	return models.TicketResponse(ticket)
}

func applyNetworkWhitelist(messages []models.NetworkMessage, whitelist []string) ([]models.NetworkMessage, []models.NetworkMessage) {
	allowed := make([]models.NetworkMessage, 0, len(messages))
	var errors []models.NetworkMessage
	allowedSet := make(map[string]bool, len(whitelist))
	for _, w := range whitelist {
		allowedSet[w] = true
	}
	for _, msg := range messages {
		if allowedSet[msg.NetworkMessageType()] {
			allowed = append(allowed, msg)
			continue
		}
		if ticket, kind, ok := models.AsNetworkTicket(msg); ok && kind == "ticket_request" {
			errors = append(errors, errorTicketResponse(ticket, fmt.Sprintf("Network message type '%s' is not allowed by whitelist.", msg.NetworkMessageType())))
		}
	}
	return allowed, errors
}

func applyControlWhitelist(messages []models.NetworkMessage, whitelist []string) ([]models.NetworkMessage, []models.NetworkMessage) {
	allowed := make([]models.NetworkMessage, 0, len(messages))
	var errors []models.NetworkMessage
	allowedSet := make(map[string]bool, len(whitelist))
	for _, w := range whitelist {
		allowedSet[w] = true
	}
	for _, msg := range messages {
		ticket, kind, ok := models.AsNetworkTicket(msg)
		if !ok || kind != "ticket_request" {
			allowed = append(allowed, msg)
			continue
		}
		formType := ""
		if ticket.Form != nil {
			formType = ticket.Form.ControlFormType()
		}
		if allowedSet[formType] {
			allowed = append(allowed, msg)
		} else {
			errors = append(errors, errorTicketResponse(ticket, fmt.Sprintf("Control form type '%s' is not allowed by whitelist.", formType)))
		}
	}
	return allowed, errors
}

func applyMaxMessageSize(messages []models.NetworkMessage, maxSize uint64) ([]models.NetworkMessage, []models.NetworkMessage) {
	allowed := make([]models.NetworkMessage, 0, len(messages))
	var errors []models.NetworkMessage
	for _, msg := range messages {
		raw, err := models.MarshalNetworkMessage(msg)
		var msgSize uint64
		if err == nil {
			msgSize = uint64(len(raw))
		}
		if msgSize > maxSize {
			if ticket, kind, ok := models.AsNetworkTicket(msg); ok && kind == "ticket_request" {
				errors = append(errors, errorTicketResponse(ticket, fmt.Sprintf("Message of size %d bytes exceeds max size of %d bytes.", msgSize, maxSize)))
			}
			continue
		}
		allowed = append(allowed, msg)
	}
	return allowed, errors
}

// FilterNetworkMessages applies request's network/control whitelists and
// max_message_size filter. Dropped TicketRequests generate a TicketResponse
// error that is re-queued for the requester.
func FilterNetworkMessages(request models.NetworkMessagesRequest, messages []models.NetworkMessage) ([]models.NetworkMessage, error) {
	if request.NetworkWhitelist != nil {
		allowed, errTickets := applyNetworkWhitelist(messages, *request.NetworkWhitelist)
		messages = allowed
		for _, t := range errTickets {
			if err := PushNetworkMessage(t); err != nil {
				return nil, err
			}
		}
	}
	if request.ControlWhitelist != nil {
		allowed, errTickets := applyControlWhitelist(messages, *request.ControlWhitelist)
		messages = allowed
		for _, t := range errTickets {
			if err := PushNetworkMessage(t); err != nil {
				return nil, err
			}
		}
	}
	if request.MaxMessageSize != nil {
		allowed, errTickets := applyMaxMessageSize(messages, *request.MaxMessageSize)
		messages = allowed
		for _, t := range errTickets {
			if err := PushNetworkMessage(t); err != nil {
				return nil, err
			}
		}
	}
	return messages, nil
}

// PullFilteredNetworkMessages repeatedly pulls and filters batches until
// request.Limit is met or the queue is drained.
func PullFilteredNetworkMessages(request models.NetworkMessagesRequest) ([]models.NetworkMessage, error) {
	var filtered []models.NetworkMessage
	for {
		messages, err := PullNetworkMessages(request)
		if err != nil {
			return nil, err
		}
		if len(messages) == 0 {
			break
		}
		batch, err := FilterNetworkMessages(request, messages)
		if err != nil {
			return nil, err
		}
		filtered = append(filtered, batch...)
		if request.Limit != nil && uint64(len(filtered)) >= *request.Limit {
			break
		}
	}
	return filtered, nil
}

// PopNetworkMessages removes and returns messages matching queries.
func PopNetworkMessages(queries []dao.Query) ([]models.NetworkMessage, error) {
	messagesCol, err := collections.OpenMessages()
	if err != nil {
		return nil, err
	}
	popped, err := messagesCol.Pop(queries)
	if err != nil {
		return nil, err
	}
	out := make([]models.NetworkMessage, 0, len(popped))
	for _, obj := range popped {
		out = append(out, obj.Value.Msg)
	}
	return out, nil
}

func logAckError(resp models.NetworkMessage) {
	if ack, ok := resp.(models.Acknowledgement); ok && ack.Error != nil {
		slog.Error("acknowledgement error", "error", *ack.Error)
	}
}

// ForwardNetworkMessage forwards message to its destination via direct
// delivery or best-gateway routing, re-queuing it if delivery fails or no
// route is available.
func ForwardNetworkMessage(message models.NetworkMessage) error {
	dest := ""
	if d := models.NetworkMessageDest(message); d != nil {
		dest = *d
	}

	peersCol, err := collections.OpenPeers()
	if err != nil {
		return err
	}
	routesCol, err := collections.OpenRoutes()
	if err != nil {
		return err
	}

	direct, err := peersCol.Find([]dao.Query{
		{Attribute: "agtuuid", Expression: dest},
		{Attribute: "url", Expression: "$!eq:null"},
	})
	if err != nil {
		return err
	}
	if len(direct) > 0 && direct[0].Value.URL != nil {
		url := *direct[0].Value.URL
		client := executor.NewAgentClient(url)
		resp, err := client.SendNetworkMessage(message)
		if err != nil {
			slog.Error("failed to send", "url", url, "error", err)
			return PushNetworkMessage(message)
		}
		logAckError(resp)
		return nil
	}

	routeMatches, err := routesCol.Find([]dao.Query{{Attribute: "agtuuid", Expression: dest}})
	if err != nil {
		return err
	}
	var bestWeight *int64
	var bestGtwuuid string
	for _, r := range routeMatches {
		w := r.Value.Weight
		if bestWeight == nil || w < *bestWeight {
			bestWeight = &w
			bestGtwuuid = r.Value.Gtwuuid
		}
	}

	if bestWeight != nil {
		gtwPeers, err := peersCol.Find([]dao.Query{
			{Attribute: "agtuuid", Expression: bestGtwuuid},
			{Attribute: "url", Expression: "$!eq:null"},
		})
		if err != nil {
			return err
		}
		if len(gtwPeers) > 0 && gtwPeers[0].Value.URL != nil {
			url := *gtwPeers[0].Value.URL
			client := executor.NewAgentClient(url)
			resp, err := client.SendNetworkMessage(message)
			if err != nil {
				slog.Error("failed to send to gateway", "url", url, "error", err)
				return PushNetworkMessage(message)
			}
			logAckError(resp)
			return nil
		}
	}

	// No route found — re-queue for later delivery.
	return PushNetworkMessage(message)
}

// ExpireNetworkMessages removes messages that have exceeded the configured
// timeout period.
func ExpireNetworkMessages() error {
	cutoff := unixNow() - float64(config.Get().MessageTimeoutSecs)
	messagesCol, err := collections.OpenMessages()
	if err != nil {
		return err
	}
	expired, err := messagesCol.Pop([]dao.Query{{Attribute: "timestamp", Expression: fmt.Sprintf("$lt:%v", cutoff)}})
	if err != nil {
		return err
	}
	for _, obj := range expired {
		slog.Warn("expiring message", "type", obj.Value.Msg.NetworkMessageType())
		if raw, err := json.Marshal(obj.Value); err == nil {
			slog.Debug("expired message", "message", string(raw))
		}
	}
	return nil
}
