// Package processor implements the core HTTP handlers, control-form
// dispatch, and network-message routing engine for the Stembot agent,
// mirroring Rust's processor.rs.
package processor

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/cryptoutil"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/messaging"
	"github.com/phnomcobra/stembot-go/internal/models"
	"github.com/phnomcobra/stembot-go/internal/nonce"
	"github.com/phnomcobra/stembot-go/internal/peering"
	"github.com/phnomcobra/stembot-go/internal/ticketing"
)

// ── HTTP handlers ────────────────────────────────────────────────────────────

func extractHeaderHex(r *http.Request, name string) ([]byte, int, error) {
	value := r.Header.Get(name)
	if value == "" {
		return nil, http.StatusBadRequest, fmt.Errorf("missing header: %s", name)
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	return decoded, 0, nil
}

// ControlHandler implements the /control endpoint: decrypts an AES-256-EAX
// request, dispatches it as a ControlForm or ControlFormTicket, and returns
// an encrypted response in the same format.
func ControlHandler(w http.ResponseWriter, r *http.Request) {
	keyuuid := r.Header.Get("Key-UUID")
	if keyuuid == "" {
		http.Error(w, "missing header: Key-UUID", http.StatusBadRequest)
		return
	}
	km, err := cryptoutil.GlobalKeyManager()
	if err != nil {
		slog.Error("key manager unavailable", "error", err)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	key, err := km.DecryptKey(keyuuid)
	if err != nil {
		slog.Warn("request rejected", "keyuuid", keyuuid, "error", err)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	nonceBytes, status, err := extractHeaderHex(r, "Nonce")
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	tagBytes, status, err := extractHeaderHex(r, "Tag")
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	ct, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	plaintext, err := cryptoutil.Decrypt(key, nonceBytes, tagBytes, ct)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !nonce.Check(nonceBytes) {
		slog.Warn("rejected replayed nonce", "keyuuid", keyuuid)
		w.WriteHeader(http.StatusConflict)
		return
	}

	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(plaintext, &head); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var rawResponse []byte
	if head.Type == "create_ticket" || head.Type == "read_ticket" {
		var ticket models.ControlFormTicket
		if err := json.Unmarshal(plaintext, &ticket); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		result := processTicketForm(ticket)
		rawResponse, err = json.Marshal(result)
	} else {
		if err := validateControlFormFields(head.Type, plaintext); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		form, formErr := models.UnmarshalControlForm(plaintext)
		if formErr != nil {
			http.Error(w, formErr.Error(), http.StatusBadRequest)
			return
		}
		result := ProcessControlForm(form)
		rawResponse, err = models.MarshalControlForm(result)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	nonceOut, tagOut, ctOut, err := cryptoutil.Encrypt(key, rawResponse)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Nonce", hex.EncodeToString(nonceOut[:]))
	w.Header().Set("Tag", hex.EncodeToString(tagOut))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ctOut)
}

// MpiHandler implements the /mpi endpoint: decrypts an AES-256-EAX network
// message, routes it, and returns an encrypted response in the same format.
func MpiHandler(w http.ResponseWriter, r *http.Request) {
	keyuuid := r.Header.Get("Key-UUID")
	if keyuuid == "" {
		http.Error(w, "missing header: Key-UUID", http.StatusBadRequest)
		return
	}
	km, err := cryptoutil.GlobalKeyManager()
	if err != nil {
		slog.Error("key manager unavailable", "error", err)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	key, err := km.DecryptKey(keyuuid)
	if err != nil {
		slog.Warn("request rejected", "keyuuid", keyuuid, "error", err)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	nonceBytes, status, err := extractHeaderHex(r, "Nonce")
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	tagBytes, status, err := extractHeaderHex(r, "Tag")
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	ct, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	plaintext, err := cryptoutil.Decrypt(key, nonceBytes, tagBytes, ct)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !nonce.Check(nonceBytes) {
		slog.Warn("rejected replayed nonce", "keyuuid", keyuuid)
		w.WriteHeader(http.StatusConflict)
		return
	}

	message, err := models.UnmarshalNetworkMessage(plaintext)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if isrc := models.NetworkMessageIsrc(message); isrc != nil {
		if err := peering.TouchPeer(*isrc); err != nil {
			slog.Error("touch_peer error", "error", err)
		}
	}
	dest := ""
	if d := models.NetworkMessageDest(message); d != nil {
		dest = *d
	}
	if dest == "" {
		message = models.NetworkMessageWithDest(message, config.Get().Agtuuid)
	}

	response := RouteNetworkMessage(message)

	rawResponse, err := models.MarshalNetworkMessage(response)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	nonceOut, tagOut, ctOut, err := cryptoutil.Encrypt(key, rawResponse)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Nonce", hex.EncodeToString(nonceOut[:]))
	w.Header().Set("Tag", hex.EncodeToString(tagOut))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ctOut)
}

// ── Control form processing ──────────────────────────────────────────────────

// ProcessControlForm dispatches form to the appropriate handler, returning
// the (possibly updated) form.
func ProcessControlForm(form models.ControlForm) models.ControlForm {
	switch f := form.(type) {
	case models.DiscoverPeer:
		client := executor.NewAgentClient(f.URL)
		resp, err := client.SendNetworkMessage(models.Ping{})
		if err != nil {
			f.Error = ptrString(err.Error())
			return f
		}
		ack, ok := resp.(models.Acknowledgement)
		if !ok {
			slog.Warn("unexpected response to ping during peer discovery")
			return f
		}
		if ack.Dest != nil {
			dest := *ack.Dest
			f.Agtuuid = &dest
			var ttl *uint32
			if f.Ttl != nil {
				t := uint32(*f.Ttl)
				ttl = &t
			}
			if err := peering.CreatePeer(dest, &f.URL, ttl, f.Polling); err != nil {
				f.Error = ptrString(err.Error())
			}
		}
		return f

	case models.CreatePeer:
		var ttl *uint32
		if f.Ttl != nil {
			t := uint32(*f.Ttl)
			ttl = &t
		}
		if err := peering.CreatePeer(f.Agtuuid, f.URL, ttl, f.Polling); err != nil {
			f.Error = ptrString(err.Error())
		}
		return f

	case models.DeletePeers:
		var err error
		if f.Agtuuids != nil {
			for _, id := range *f.Agtuuids {
				if err = peering.DeletePeer(id); err != nil {
					break
				}
			}
		} else {
			err = peering.DeletePeers()
		}
		if err != nil {
			f.Error = ptrString(err.Error())
		}
		return f

	case models.GetPeers:
		peers, err := peering.GetPeers()
		if err != nil {
			f.Error = ptrString(err.Error())
		} else {
			f.Peers = peers
		}
		return f

	case models.GetRoutes:
		routes, err := peering.GetRoutes()
		if err != nil {
			f.Error = ptrString(err.Error())
		} else {
			f.Routes = routes
		}
		return f

	case models.SyncProcess:
		return executor.SyncProcess(f)

	case models.LoadFile:
		return executor.LoadFileToForm(f)

	case models.WriteFile:
		return executor.WriteFileFromForm(f)

	case models.Benchmark:
		if f.InboundSize != nil {
			payload := strings.Repeat("0", int(*f.InboundSize))
			f.Payload = &payload
		}
		return f

	case models.GetConfig:
		raw, err := json.Marshal(configToJSON())
		if err == nil {
			f.Config = raw
		}
		return f

	case models.CheckTicket:
		updated, err := ticketing.CheckTicket(f)
		if err != nil {
			return models.CheckTicket{Error: ptrString(err.Error())}
		}
		return updated

	case models.CloseTicket:
		if err := ticketing.CloseTicket(f); err != nil {
			slog.Error("close_ticket error", "error", err)
		}
		return f

	case models.CreateUserKey:
		km, err := cryptoutil.GlobalKeyManager()
		if err == nil {
			if f.Passphrase != nil {
				agt := ""
				if f.Agtuuid != nil {
					agt = *f.Agtuuid
				}
				err = km.CreateUserKey(f.Objuuid, *f.Passphrase, agt)
			} else {
				err = fmt.Errorf("passphrase is required")
			}
		}
		if err != nil {
			f.Error = ptrString(err.Error())
		}
		return f

	case models.GetKeyMetadata:
		km, err := cryptoutil.GlobalKeyManager()
		if err == nil {
			var metadata []models.KeyMetadata
			metadata, err = km.Describe()
			if err == nil {
				f.Metadata = &metadata
			}
		}
		if err != nil {
			f.Error = ptrString(err.Error())
		}
		return f

	default:
		return form
	}
}

func processTicketForm(ticket models.ControlFormTicket) models.ControlFormTicket {
	switch ticket.FormType {
	case "create_ticket":
		return CreateFormTicket(ticket)
	case "read_ticket":
		updated, ok, err := ticketing.ReadTicket(ticket)
		if err != nil {
			ticket.Error = ptrString(err.Error())
			return ticket
		}
		if !ok {
			return ticket
		}
		return updated
	default:
		return ticket
	}
}

// CreateFormTicket creates a network ticket from a control form ticket and
// routes it to the destination.
func CreateFormTicket(ticket models.ControlFormTicket) models.ControlFormTicket {
	if bench, ok := ticket.Form.(models.Benchmark); ok && bench.OutboundSize != nil {
		payload := strings.Repeat("0", int(*bench.OutboundSize))
		bench.Payload = &payload
		ticket.Form = bench
	}

	createTime := ticket.CreateTime
	networkTicket := models.NetworkTicket{
		Tckuuid:    ticket.Tckuuid,
		Form:       ticket.Form,
		Tracing:    ticket.Tracing,
		Src:        config.Get().Agtuuid,
		Dest:       &ticket.Dst,
		CreateTime: &createTime,
	}

	ticketsCol, err := collections.OpenTickets()
	var stored *dao.Object[models.ControlFormTicket]
	if err == nil {
		stored, err = ticketsCol.UpsertObject(ticket)
	}

	RouteNetworkMessage(models.TicketRequest(networkTicket))

	if err != nil {
		slog.Error("create_form_ticket: failed to store ticket", "error", err)
		return ticket
	}
	result := stored.Value
	if wf, ok := result.Form.(models.WriteFile); ok {
		wf.B64zlib = ""
		result.Form = wf
	}
	if bench, ok := result.Form.(models.Benchmark); ok {
		bench.Payload = nil
		result.Form = bench
	}
	return result
}

// ── Network message routing ──────────────────────────────────────────────────

// RouteNetworkMessage routes message to its destination or forwards it to an
// intermediate peer, returning an immediate response (or Acknowledgement).
func RouteNetworkMessage(message models.NetworkMessage) models.NetworkMessage {
	if ticket, kind, ok := models.AsNetworkTicket(message); ok {
		trace, dedupOK, err := ticketing.DedupTrace(ticket, kind)
		if err != nil {
			slog.Error("dedup_trace error", "error", err)
		} else if dedupOK {
			dest := ""
			if trace.Dest != nil {
				dest = *trace.Dest
			}
			traceMsg := models.NetworkMessage(trace)
			if dest == config.Get().Agtuuid {
				processNetworkMessage(traceMsg)
			} else {
				go func() {
					if err := messaging.ForwardNetworkMessage(traceMsg); err != nil {
						slog.Error("forward trace error", "error", err)
					}
				}()
			}
		}
	}

	dest := ""
	if d := models.NetworkMessageDest(message); d != nil {
		dest = *d
	}

	if dest == config.Get().Agtuuid {
		if resp, ok := processNetworkMessage(message); ok {
			return resp
		}
		return models.Acknowledgement{
			AckType: message.NetworkMessageType(),
			Src:     models.NetworkMessageSrc(message),
			Dest:    &dest,
		}
	}

	go func(msg models.NetworkMessage) {
		if err := messaging.ForwardNetworkMessage(msg); err != nil {
			slog.Error("forward_network_message error", "error", err)
		}
	}(message)

	return models.Acknowledgement{
		AckType: message.NetworkMessageType(),
		Src:     models.NetworkMessageSrc(message),
		Dest:    &dest,
	}
}

func processNetworkMessage(message models.NetworkMessage) (models.NetworkMessage, bool) {
	switch m := message.(type) {
	case models.Ping:
		return nil, false

	case models.Advertisement:
		if err := peering.ProcessRouteAdvertisement(m); err != nil {
			slog.Error("process_route_advertisement error", "error", err)
		}
		return nil, false

	default:
		if ticket, kind, ok := models.AsNetworkTicket(message); ok {
			switch kind {
			case "ticket_request":
				ticket.Form = ProcessControlForm(ticket.Form)
				src := ticket.Src
				dest := ""
				if ticket.Dest != nil {
					dest = *ticket.Dest
				}
				ticket.Src = dest
				ticket.Dest = &src
				RouteNetworkMessage(models.TicketResponse(ticket))
				return nil, false
			case "ticket_response":
				if err := ticketing.ServiceTicket(ticket); err != nil {
					slog.Error("service_ticket error", "error", err)
				}
				return nil, false
			}
		}

		switch mm := message.(type) {
		case models.TicketTraceResponse:
			if err := ticketing.ServiceTrace(mm); err != nil {
				slog.Error("service_trace error", "error", err)
			}
			return nil, false

		case models.NetworkMessagesRequest:
			msgs, err := messaging.PullFilteredNetworkMessages(mm)
			if err != nil {
				slog.Error("pull_filtered_network_messages error", "error", err)
				msgs = nil
			}
			return models.NetworkMessagesResponse{Messages: msgs, Dest: mm.Isrc}, true

		case models.ExchangeKeys:
			km, err := cryptoutil.GlobalKeyManager()
			if err == nil {
				err = km.ProcessKeyDistributions(mm.Distributions, mm.Src)
			}
			if err == nil {
				mm.Distributions, err = km.CreateKeyDistributions()
			}
			if err != nil {
				slog.Error("key exchange failed", "error", err)
				return nil, false
			}
			return mm, true
		}

		slog.Warn("unknown network message type encountered")
		return nil, false
	}
}

func ptrString(s string) *string { return &s }

func configToJSON() map[string]any {
	c := config.Get()
	return map[string]any{
		"agtuuid":              c.Agtuuid,
		"workers":              c.Workers,
		"socket_host":          c.SocketHost,
		"socket_port":          c.SocketPort,
		"client_control_url":   c.ClientControlURL,
		"log_level_api":        c.LogLevelAPI.String(),
		"log_level_app":        c.LogLevelApp.String(),
		"peer_timeout_secs":    c.PeerTimeoutSecs,
		"peer_refresh_secs":    c.PeerRefreshSecs,
		"max_weight":           c.MaxWeight,
		"ticket_timeout_secs":  c.TicketTimeoutSecs,
		"message_timeout_secs": c.MessageTimeoutSecs,
	}
}
