package models

import (
	"encoding/json"
	"fmt"
)

// ── Individual network message payloads ──────────────────────────────────
// None of these carry their own "type" field; it is injected by the
// NetworkMessage tagged-union marshal/unmarshal helpers below.

type Ping struct {
	Src       string   `json:"src"`
	Dest      *string  `json:"dest"`
	Isrc      *string  `json:"isrc"`
	Timestamp *float64 `json:"timestamp"`
	Objuuid   *string  `json:"objuuid"`
	Coluuid   *string  `json:"coluuid"`
}

func (Ping) NetworkMessageType() string { return "ping" }

func (p *Ping) UnmarshalJSON(data []byte) error {
	type alias Ping
	if err := json.Unmarshal(data, (*alias)(p)); err != nil {
		return err
	}
	if !rawHasKey(data, "timestamp") {
		p.Timestamp = unixNowPtr()
	}
	return nil
}

type NetworkMessagesRequest struct {
	Src              string    `json:"src"`
	Dest             *string   `json:"dest"`
	Isrc             *string   `json:"isrc"`
	Timestamp        *float64  `json:"timestamp"`
	Limit            *uint64   `json:"limit"`
	MaxMessageSize   *uint64   `json:"max_message_size"`
	NetworkWhitelist *[]string `json:"network_whitelist"`
	ControlWhitelist *[]string `json:"control_whitelist"`
	Objuuid          *string   `json:"objuuid"`
	Coluuid          *string   `json:"coluuid"`
}

func (NetworkMessagesRequest) NetworkMessageType() string { return "messages_request" }

func (r *NetworkMessagesRequest) UnmarshalJSON(data []byte) error {
	type alias NetworkMessagesRequest
	if err := json.Unmarshal(data, (*alias)(r)); err != nil {
		return err
	}
	if !rawHasKey(data, "timestamp") {
		r.Timestamp = unixNowPtr()
	}
	return nil
}

type ExchangeKeys struct {
	Distributions []KeyDistribution `json:"distributions"`
	Src           string            `json:"src"`
	Dest          *string           `json:"dest"`
	Isrc          *string           `json:"isrc"`
	Timestamp     *float64          `json:"timestamp"`
	Objuuid       *string           `json:"objuuid"`
	Coluuid       *string           `json:"coluuid"`
}

func (ExchangeKeys) NetworkMessageType() string { return "exchange_keys" }

func (e *ExchangeKeys) UnmarshalJSON(data []byte) error {
	type alias ExchangeKeys
	aux := (*alias)(e)
	*e = ExchangeKeys{Distributions: []KeyDistribution{}}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if e.Distributions == nil {
		e.Distributions = []KeyDistribution{}
	}
	if !rawHasKey(data, "timestamp") {
		e.Timestamp = unixNowPtr()
	}
	return nil
}

type Acknowledgement struct {
	AckType   string   `json:"ack_type"`
	Src       string   `json:"src"`
	Dest      *string  `json:"dest"`
	Isrc      *string  `json:"isrc"`
	Timestamp *float64 `json:"timestamp"`
	Forwarded *string  `json:"forwarded"`
	Error     *string  `json:"error"`
	Objuuid   *string  `json:"objuuid"`
	Coluuid   *string  `json:"coluuid"`
}

func (Acknowledgement) NetworkMessageType() string { return "acknowledgement" }

func NewAcknowledgement(ackType string) Acknowledgement {
	if ackType == "" {
		ackType = "ping"
	}
	return Acknowledgement{AckType: ackType}
}

func (a *Acknowledgement) UnmarshalJSON(data []byte) error {
	type alias Acknowledgement
	aux := (*alias)(a)
	*a = Acknowledgement{AckType: "ping"}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if !rawHasKey(data, "timestamp") {
		a.Timestamp = unixNowPtr()
	}
	return nil
}

type Advertisement struct {
	Agtuuid   string   `json:"agtuuid"`
	Routes    []Route  `json:"routes"`
	Src       string   `json:"src"`
	Dest      *string  `json:"dest"`
	Isrc      *string  `json:"isrc"`
	Timestamp *float64 `json:"timestamp"`
	Objuuid   *string  `json:"objuuid"`
	Coluuid   *string  `json:"coluuid"`
}

func (Advertisement) NetworkMessageType() string { return "advertisement" }

func (a *Advertisement) UnmarshalJSON(data []byte) error {
	type alias Advertisement
	aux := (*alias)(a)
	*a = Advertisement{Routes: []Route{}}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if a.Routes == nil {
		a.Routes = []Route{}
	}
	if !rawHasKey(data, "timestamp") {
		a.Timestamp = unixNowPtr()
	}
	return nil
}

type NetworkMessagesResponse struct {
	Messages  []NetworkMessage `json:"-"`
	Src       string           `json:"src"`
	Dest      *string          `json:"dest"`
	Isrc      *string          `json:"isrc"`
	Timestamp *float64         `json:"timestamp"`
	Objuuid   *string          `json:"objuuid"`
	Coluuid   *string          `json:"coluuid"`
}

func (NetworkMessagesResponse) NetworkMessageType() string { return "messages_response" }

type networkMessagesResponseWire struct {
	Messages  []json.RawMessage `json:"messages"`
	Src       string            `json:"src"`
	Dest      *string           `json:"dest"`
	Isrc      *string           `json:"isrc"`
	Timestamp *float64          `json:"timestamp"`
	Objuuid   *string           `json:"objuuid"`
	Coluuid   *string           `json:"coluuid"`
}

func (r NetworkMessagesResponse) MarshalJSON() ([]byte, error) {
	msgs := make([]json.RawMessage, 0, len(r.Messages))
	for _, m := range r.Messages {
		raw, err := MarshalNetworkMessage(m)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, raw)
	}
	return json.Marshal(networkMessagesResponseWire{
		Messages: msgs, Src: r.Src, Dest: r.Dest, Isrc: r.Isrc,
		Timestamp: r.Timestamp, Objuuid: r.Objuuid, Coluuid: r.Coluuid,
	})
}

func (r *NetworkMessagesResponse) UnmarshalJSON(data []byte) error {
	var wire networkMessagesResponseWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	msgs := make([]NetworkMessage, 0, len(wire.Messages))
	for _, raw := range wire.Messages {
		m, err := UnmarshalNetworkMessage(raw)
		if err != nil {
			return err
		}
		msgs = append(msgs, m)
	}
	r.Messages = msgs
	r.Src = wire.Src
	r.Dest = wire.Dest
	r.Isrc = wire.Isrc
	r.Timestamp = wire.Timestamp
	if !rawHasKey(data, "timestamp") {
		r.Timestamp = unixNowPtr()
	}
	r.Objuuid = wire.Objuuid
	r.Coluuid = wire.Coluuid
	return nil
}

type TicketTraceResponse struct {
	Tckuuid           string   `json:"tckuuid"`
	NetworkTicketType string   `json:"network_ticket_type"`
	HopTime           float64  `json:"hop_time"`
	Src               string   `json:"src"`
	Dest              *string  `json:"dest"`
	Isrc              *string  `json:"isrc"`
	Timestamp         *float64 `json:"timestamp"`
	Objuuid           *string  `json:"objuuid"`
	Coluuid           *string  `json:"coluuid"`
}

func (TicketTraceResponse) NetworkMessageType() string { return "ticket_trace_response" }

// Hop returns a Hop describing this trace response.
func (t TicketTraceResponse) Hop() Hop {
	return Hop{Agtuuid: t.Src, HopTime: t.HopTime, Type: t.NetworkTicketType}
}

func (t *TicketTraceResponse) UnmarshalJSON(data []byte) error {
	type alias TicketTraceResponse
	if err := json.Unmarshal(data, (*alias)(t)); err != nil {
		return err
	}
	if !rawHasKey(data, "hop_time") {
		t.HopTime = unixNow()
	}
	if !rawHasKey(data, "timestamp") {
		t.Timestamp = unixNowPtr()
	}
	return nil
}

// NetworkTicket carries a ControlForm across the network for asynchronous
// (store-and-forward) delivery. The same struct is used for both the
// ticket_request and ticket_response NetworkMessage variants.
type NetworkTicket struct {
	Tckuuid     string
	Form        ControlForm
	Tracing     bool
	Src         string
	Dest        *string
	Isrc        *string
	Timestamp   *float64
	CreateTime  *float64
	ServiceTime *float64
	Error       *string
	Objuuid     *string
	Coluuid     *string
}

func (NetworkTicket) NetworkMessageType() string {
	panic("NetworkTicket requires a ticket_request/ticket_response tag; use MarshalNetworkMessage")
}

type networkTicketWire struct {
	Tckuuid     string          `json:"tckuuid"`
	Form        json.RawMessage `json:"form"`
	Tracing     bool            `json:"tracing"`
	Src         string          `json:"src"`
	Dest        *string         `json:"dest"`
	Isrc        *string         `json:"isrc"`
	Timestamp   *float64        `json:"timestamp"`
	CreateTime  *float64        `json:"create_time"`
	ServiceTime *float64        `json:"service_time"`
	Error       *string         `json:"error"`
	Objuuid     *string         `json:"objuuid"`
	Coluuid     *string         `json:"coluuid"`
}

func (t NetworkTicket) marshalFields() (networkTicketWire, error) {
	formJSON, err := MarshalControlForm(t.Form)
	if err != nil {
		return networkTicketWire{}, err
	}
	return networkTicketWire{
		Tckuuid: t.Tckuuid, Form: formJSON, Tracing: t.Tracing, Src: t.Src,
		Dest: t.Dest, Isrc: t.Isrc, Timestamp: t.Timestamp, CreateTime: t.CreateTime,
		ServiceTime: t.ServiceTime, Error: t.Error, Objuuid: t.Objuuid, Coluuid: t.Coluuid,
	}, nil
}

func (t *NetworkTicket) unmarshalFields(data []byte) error {
	var wire networkTicketWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	form, err := UnmarshalControlForm(wire.Form)
	if err != nil {
		return err
	}
	t.Tckuuid = wire.Tckuuid
	if !rawHasKey(data, "tckuuid") || t.Tckuuid == "" {
		t.Tckuuid = genUUID()
	}
	t.Form = form
	t.Tracing = wire.Tracing
	t.Src = wire.Src
	t.Dest = wire.Dest
	t.Isrc = wire.Isrc
	t.Timestamp = wire.Timestamp
	if !rawHasKey(data, "timestamp") {
		t.Timestamp = unixNowPtr()
	}
	t.CreateTime = wire.CreateTime
	t.ServiceTime = wire.ServiceTime
	t.Error = wire.Error
	t.Objuuid = wire.Objuuid
	t.Coluuid = wire.Coluuid
	return nil
}

// NewNetworkTicket builds a ticket with a fresh tckuuid and timestamp=now,
// matching the Rust/Python constructors.
func NewNetworkTicket(form ControlForm) NetworkTicket {
	return NetworkTicket{Tckuuid: genUUID(), Form: form, Timestamp: unixNowPtr()}
}

// ── Tagged union of all network message variants ─────────────────────────

// NetworkMessage is the internally-tagged union of all network messages,
// serializing as {"type": "<type>", ...fields}.
type NetworkMessage interface {
	NetworkMessageType() string
}

// MarshalNetworkMessage serializes a NetworkMessage with its "type" tag injected.
func MarshalNetworkMessage(m NetworkMessage) ([]byte, error) {
	if ticket, ok := m.(networkTicketTagged); ok {
		wire, err := ticket.ticket.marshalFields()
		if err != nil {
			return nil, err
		}
		inner, err := json.Marshal(wire)
		if err != nil {
			return nil, err
		}
		var mm map[string]json.RawMessage
		if err := json.Unmarshal(inner, &mm); err != nil {
			return nil, err
		}
		kindJSON, _ := json.Marshal(ticket.kind)
		mm["type"] = kindJSON
		return json.Marshal(mm)
	}
	return mergeType(m, m.NetworkMessageType())
}

// networkTicketTagged distinguishes TicketRequest from TicketResponse, since
// both wrap the same NetworkTicket struct but use different wire tags.
type networkTicketTagged struct {
	ticket NetworkTicket
	kind   string
}

func (n networkTicketTagged) NetworkMessageType() string { return n.kind }

// TicketRequest wraps ticket as a "ticket_request" NetworkMessage.
func TicketRequest(ticket NetworkTicket) NetworkMessage {
	return networkTicketTagged{ticket: ticket, kind: "ticket_request"}
}

// TicketResponse wraps ticket as a "ticket_response" NetworkMessage.
func TicketResponse(ticket NetworkTicket) NetworkMessage {
	return networkTicketTagged{ticket: ticket, kind: "ticket_response"}
}

// AsNetworkTicket extracts the underlying NetworkTicket and its wire kind
// ("ticket_request" or "ticket_response") from a NetworkMessage, if it is one.
func AsNetworkTicket(m NetworkMessage) (NetworkTicket, string, bool) {
	if t, ok := m.(networkTicketTagged); ok {
		return t.ticket, t.kind, true
	}
	return NetworkTicket{}, "", false
}

// UnmarshalNetworkMessage deserializes a tagged NetworkMessage payload into
// its concrete Go type based on the "type" field.
func UnmarshalNetworkMessage(data []byte) (NetworkMessage, error) {
	kind, err := peekType(data)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "ping":
		var v Ping
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "messages_request":
		var v NetworkMessagesRequest
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "exchange_keys":
		var v ExchangeKeys
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "messages_response":
		var v NetworkMessagesResponse
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "acknowledgement":
		var v Acknowledgement
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "advertisement":
		var v Advertisement
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "ticket_trace_response":
		var v TicketTraceResponse
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return v, nil
	case "ticket_request":
		var v NetworkTicket
		if err := v.unmarshalFields(data); err != nil {
			return nil, err
		}
		return TicketRequest(v), nil
	case "ticket_response":
		var v NetworkTicket
		if err := v.unmarshalFields(data); err != nil {
			return nil, err
		}
		return TicketResponse(v), nil
	default:
		return nil, fmt.Errorf("models: unknown network message type %q", kind)
	}
}

// NetworkMessageBox is a concrete, JSON-(un)marshalable wrapper around the
// NetworkMessage interface, needed because encoding/json cannot decode
// directly into an interface-typed generic parameter (see
// dao.Collection[T]/dao.Object[T]). Use this as the element type for any
// SQLite-backed collection of NetworkMessage values.
type NetworkMessageBox struct {
	Msg NetworkMessage
}

func (b NetworkMessageBox) MarshalJSON() ([]byte, error) {
	return MarshalNetworkMessage(b.Msg)
}

func (b *NetworkMessageBox) UnmarshalJSON(data []byte) error {
	msg, err := UnmarshalNetworkMessage(data)
	if err != nil {
		return err
	}
	b.Msg = msg
	return nil
}

// Dest returns the message's dest field, if any.
func NetworkMessageDest(m NetworkMessage) *string {
	switch v := m.(type) {
	case Ping:
		return v.Dest
	case NetworkMessagesRequest:
		return v.Dest
	case ExchangeKeys:
		return v.Dest
	case NetworkMessagesResponse:
		return v.Dest
	case Acknowledgement:
		return v.Dest
	case Advertisement:
		return v.Dest
	case TicketTraceResponse:
		return v.Dest
	case networkTicketTagged:
		return v.ticket.Dest
	}
	return nil
}

// Src returns the message's src field.
func NetworkMessageSrc(m NetworkMessage) string {
	switch v := m.(type) {
	case Ping:
		return v.Src
	case NetworkMessagesRequest:
		return v.Src
	case ExchangeKeys:
		return v.Src
	case NetworkMessagesResponse:
		return v.Src
	case Acknowledgement:
		return v.Src
	case Advertisement:
		return v.Src
	case TicketTraceResponse:
		return v.Src
	case networkTicketTagged:
		return v.ticket.Src
	}
	return ""
}

// Isrc returns the message's isrc field, if any.
func NetworkMessageIsrc(m NetworkMessage) *string {
	switch v := m.(type) {
	case Ping:
		return v.Isrc
	case NetworkMessagesRequest:
		return v.Isrc
	case ExchangeKeys:
		return v.Isrc
	case NetworkMessagesResponse:
		return v.Isrc
	case Acknowledgement:
		return v.Isrc
	case Advertisement:
		return v.Isrc
	case TicketTraceResponse:
		return v.Isrc
	case networkTicketTagged:
		return v.ticket.Isrc
	}
	return nil
}

// WithIsrc returns a copy of m with isrc set to isrc.
func NetworkMessageWithIsrc(m NetworkMessage, isrc string) NetworkMessage {
	switch v := m.(type) {
	case Ping:
		v.Isrc = &isrc
		return v
	case NetworkMessagesRequest:
		v.Isrc = &isrc
		return v
	case ExchangeKeys:
		v.Isrc = &isrc
		return v
	case NetworkMessagesResponse:
		v.Isrc = &isrc
		return v
	case Acknowledgement:
		v.Isrc = &isrc
		return v
	case Advertisement:
		v.Isrc = &isrc
		return v
	case TicketTraceResponse:
		v.Isrc = &isrc
		return v
	case networkTicketTagged:
		v.ticket.Isrc = &isrc
		return v
	}
	return m
}

// WithDest returns a copy of m with dest set to dest.
func NetworkMessageWithDest(m NetworkMessage, dest string) NetworkMessage {
	switch v := m.(type) {
	case Ping:
		v.Dest = &dest
		return v
	case NetworkMessagesRequest:
		v.Dest = &dest
		return v
	case ExchangeKeys:
		v.Dest = &dest
		return v
	case NetworkMessagesResponse:
		v.Dest = &dest
		return v
	case Acknowledgement:
		v.Dest = &dest
		return v
	case Advertisement:
		v.Dest = &dest
		return v
	case TicketTraceResponse:
		v.Dest = &dest
		return v
	case networkTicketTagged:
		v.ticket.Dest = &dest
		return v
	}
	return m
}
