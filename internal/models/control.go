package models

import (
	"encoding/json"
	"fmt"
)

// CommandArg maps to Rust/Python's str | List[str] command field in
// SyncProcess. It serializes as a bare JSON string or a JSON array of
// strings, matching the untagged enum / union type on the other
// implementations.
type CommandArg struct {
	Single  string
	Multi   []string
	isMulti bool
}

func NewCommandArgSingle(s string) CommandArg  { return CommandArg{Single: s} }
func NewCommandArgMulti(s []string) CommandArg { return CommandArg{Multi: s, isMulti: true} }

// IsMulti reports whether this CommandArg holds a []string (array form)
// rather than a bare string.
func (c CommandArg) IsMulti() bool { return c.isMulti }

func (c CommandArg) MarshalJSON() ([]byte, error) {
	if c.isMulti {
		return json.Marshal(c.Multi)
	}
	return json.Marshal(c.Single)
}

func (c *CommandArg) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		c.Single = single
		c.isMulti = false
		return nil
	}
	var multi []string
	if err := json.Unmarshal(data, &multi); err == nil {
		c.Multi = multi
		c.isMulti = true
		return nil
	}
	return fmt.Errorf("models: CommandArg must be a string or an array of strings")
}

// Hop records a single agent traversed while tracing a ticket.
type Hop struct {
	Agtuuid string  `json:"agtuuid"`
	HopTime float64 `json:"hop_time"`
	Type    string  `json:"type_str"`
}

// ── Individual control form payloads ─────────────────────────────────────
// None of these carry their own "type" field; it is injected by the
// ControlForm tagged-union marshal/unmarshal helpers below.

type LoadFile struct {
	Path    string  `json:"path"`
	B64zlib *string `json:"b64zlib"`
	Size    *int64  `json:"size"`
	Md5sum  *string `json:"md5sum"`
	Error   *string `json:"error"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func (LoadFile) ControlFormType() string { return "load_file" }

type WriteFile struct {
	B64zlib string  `json:"b64zlib"`
	Path    string  `json:"path"`
	Size    *int64  `json:"size"`
	Md5sum  *string `json:"md5sum"`
	Error   *string `json:"error"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func (WriteFile) ControlFormType() string { return "write_file" }

const defaultSyncTimeout = 15

type SyncProcess struct {
	Command     CommandArg `json:"command"`
	Timeout     int64      `json:"timeout"`
	Stdout      *string    `json:"stdout"`
	Stderr      *string    `json:"stderr"`
	Status      *int64     `json:"status"`
	StartTime   *float64   `json:"start_time"`
	ElapsedTime *float64   `json:"elapsed_time"`
	Error       *string    `json:"error"`
	Objuuid     *string    `json:"objuuid"`
	Coluuid     *string    `json:"coluuid"`
}

func (SyncProcess) ControlFormType() string { return "sync_process" }

func NewSyncProcess() SyncProcess {
	return SyncProcess{Timeout: defaultSyncTimeout}
}

func (s *SyncProcess) UnmarshalJSON(data []byte) error {
	type alias SyncProcess
	aux := (*alias)(s)
	*s = SyncProcess{Timeout: defaultSyncTimeout}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	return nil
}

type CreatePeer struct {
	Agtuuid string   `json:"agtuuid"`
	Polling bool     `json:"polling"`
	URL     *string  `json:"url"`
	Ttl     *float64 `json:"ttl"`
	Error   *string  `json:"error"`
	Objuuid *string  `json:"objuuid"`
	Coluuid *string  `json:"coluuid"`
}

func (CreatePeer) ControlFormType() string { return "create_peer" }

type DiscoverPeer struct {
	URL     string   `json:"url"`
	Polling bool     `json:"polling"`
	Agtuuid *string  `json:"agtuuid"`
	Ttl     *float64 `json:"ttl"`
	Error   *string  `json:"error"`
	Objuuid *string  `json:"objuuid"`
	Coluuid *string  `json:"coluuid"`
}

func (DiscoverPeer) ControlFormType() string { return "discover_peer" }

type DeletePeers struct {
	Agtuuids *[]string `json:"agtuuids"`
	Error    *string   `json:"error"`
	Objuuid  *string   `json:"objuuid"`
	Coluuid  *string   `json:"coluuid"`
}

func (DeletePeers) ControlFormType() string { return "delete_peers" }

type GetPeers struct {
	Peers   []Peer  `json:"peers"`
	Error   *string `json:"error"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func (GetPeers) ControlFormType() string { return "get_peers" }

type GetRoutes struct {
	Routes  []Route `json:"routes"`
	Error   *string `json:"error"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func (GetRoutes) ControlFormType() string { return "get_routes" }

type Benchmark struct {
	OutboundSize *int64  `json:"outbound_size"`
	InboundSize  *int64  `json:"inbound_size"`
	Payload      *string `json:"payload"`
	Error        *string `json:"error"`
	Objuuid      *string `json:"objuuid"`
	Coluuid      *string `json:"coluuid"`
}

func (Benchmark) ControlFormType() string { return "benchmark" }

type GetConfig struct {
	Config  json.RawMessage `json:"config"`
	Error   *string         `json:"error"`
	Objuuid *string         `json:"objuuid"`
	Coluuid *string         `json:"coluuid"`
}

func (GetConfig) ControlFormType() string { return "get_config" }

type CheckTicket struct {
	Tckuuid     string   `json:"tckuuid"`
	CreateTime  *float64 `json:"create_time"`
	ServiceTime *float64 `json:"service_time"`
	Error       *string  `json:"error"`
	Objuuid     *string  `json:"objuuid"`
	Coluuid     *string  `json:"coluuid"`
}

func (CheckTicket) ControlFormType() string { return "check_ticket" }

type CloseTicket struct {
	Tckuuid string  `json:"tckuuid"`
	Error   *string `json:"error"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func (CloseTicket) ControlFormType() string { return "close_ticket" }

type CreateUserKey struct {
	Objuuid    string  `json:"objuuid"`
	Passphrase *string `json:"passphrase"`
	Agtuuid    *string `json:"agtuuid"`
	Error      *string `json:"error"`
	Coluuid    *string `json:"coluuid"`
}

func (CreateUserKey) ControlFormType() string { return "create_user_key" }

type GetKeyMetadata struct {
	Metadata *[]KeyMetadata `json:"metadata"`
	Error    *string        `json:"error"`
	Objuuid  *string        `json:"objuuid"`
	Coluuid  *string        `json:"coluuid"`
}

func (GetKeyMetadata) ControlFormType() string { return "get_key_metadata" }

// ── Tagged union of all control form variants ────────────────────────────

// ControlForm is the internally-tagged union of all control forms,
// serializing as {"type": "<type>", ...fields}, mirroring Rust's
// #[serde(tag = "type")] enum / Python's discriminated Pydantic union.
type ControlForm interface {
	ControlFormType() string
}

// MarshalControlForm serializes a ControlForm with its "type" tag injected.
func MarshalControlForm(f ControlForm) ([]byte, error) {
	if f == nil {
		return json.Marshal(nil)
	}
	return mergeType(f, f.ControlFormType())
}

// UnmarshalControlForm deserializes a tagged ControlForm payload into its
// concrete Go type based on the "type" field.
func UnmarshalControlForm(data []byte) (ControlForm, error) {
	kind, err := peekType(data)
	if err != nil {
		return nil, err
	}
	var target ControlForm
	switch kind {
	case "create_peer":
		target = &CreatePeer{}
	case "discover_peer":
		target = &DiscoverPeer{}
	case "delete_peers":
		target = &DeletePeers{}
	case "get_peers":
		target = &GetPeers{}
	case "get_routes":
		target = &GetRoutes{}
	case "sync_process":
		target = &SyncProcess{Timeout: defaultSyncTimeout}
	case "write_file":
		target = &WriteFile{}
	case "load_file":
		target = &LoadFile{}
	case "benchmark":
		target = &Benchmark{}
	case "get_config":
		target = &GetConfig{}
	case "check_ticket":
		target = &CheckTicket{}
	case "close_ticket":
		target = &CloseTicket{}
	case "create_user_key":
		target = &CreateUserKey{}
	case "get_key_metadata":
		target = &GetKeyMetadata{}
	default:
		return nil, fmt.Errorf("models: unknown control form type %q", kind)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return nil, err
	}
	// Dereference back to a value type to match the non-pointer variants
	// used elsewhere (e.g. equality in tests).
	switch v := target.(type) {
	case *CreatePeer:
		return *v, nil
	case *DiscoverPeer:
		return *v, nil
	case *DeletePeers:
		return *v, nil
	case *GetPeers:
		return *v, nil
	case *GetRoutes:
		return *v, nil
	case *SyncProcess:
		return *v, nil
	case *WriteFile:
		return *v, nil
	case *LoadFile:
		return *v, nil
	case *Benchmark:
		return *v, nil
	case *GetConfig:
		return *v, nil
	case *CheckTicket:
		return *v, nil
	case *CloseTicket:
		return *v, nil
	case *CreateUserKey:
		return *v, nil
	case *GetKeyMetadata:
		return *v, nil
	}
	return target, nil
}

// ── Ticket envelope ───────────────────────────────────────────────────────

const defaultCreateTicketType = "create_ticket"

// ControlFormTicket is a ticket wrapping a ControlForm, used over the
// /control endpoint for asynchronous (store-and-forward) delivery.
type ControlFormTicket struct {
	FormType    string
	Tckuuid     string
	Src         string
	Dst         string
	CreateTime  float64
	Tracing     bool
	Hops        []Hop
	Form        ControlForm
	ServiceTime *float64
	Error       *string
	Objuuid     *string
	Coluuid     *string
}

type controlFormTicketWire struct {
	Type        string          `json:"type"`
	Tckuuid     string          `json:"tckuuid"`
	Src         string          `json:"src"`
	Dst         string          `json:"dst"`
	CreateTime  float64         `json:"create_time"`
	Tracing     bool            `json:"tracing"`
	Hops        []Hop           `json:"hops"`
	Form        json.RawMessage `json:"form"`
	ServiceTime *float64        `json:"service_time"`
	Error       *string         `json:"error"`
	Objuuid     *string         `json:"objuuid"`
	Coluuid     *string         `json:"coluuid"`
}

func (t ControlFormTicket) MarshalJSON() ([]byte, error) {
	formJSON, err := MarshalControlForm(t.Form)
	if err != nil {
		return nil, err
	}
	formType := t.FormType
	if formType == "" {
		formType = defaultCreateTicketType
	}
	hops := t.Hops
	if hops == nil {
		hops = []Hop{}
	}
	return json.Marshal(controlFormTicketWire{
		Type:        formType,
		Tckuuid:     t.Tckuuid,
		Src:         t.Src,
		Dst:         t.Dst,
		CreateTime:  t.CreateTime,
		Tracing:     t.Tracing,
		Hops:        hops,
		Form:        formJSON,
		ServiceTime: t.ServiceTime,
		Error:       t.Error,
		Objuuid:     t.Objuuid,
		Coluuid:     t.Coluuid,
	})
}

func (t *ControlFormTicket) UnmarshalJSON(data []byte) error {
	var wire controlFormTicketWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	form, err := UnmarshalControlForm(wire.Form)
	if err != nil {
		return err
	}
	t.FormType = wire.Type
	if t.FormType == "" {
		t.FormType = defaultCreateTicketType
	}
	t.Tckuuid = wire.Tckuuid
	if !rawHasKey(data, "tckuuid") || t.Tckuuid == "" {
		t.Tckuuid = genUUID()
	}
	t.Src = wire.Src
	t.Dst = wire.Dst
	t.CreateTime = wire.CreateTime
	if !rawHasKey(data, "create_time") {
		t.CreateTime = unixNow()
	}
	t.Tracing = wire.Tracing
	t.Hops = wire.Hops
	t.Form = form
	t.ServiceTime = wire.ServiceTime
	t.Error = wire.Error
	t.Objuuid = wire.Objuuid
	t.Coluuid = wire.Coluuid
	return nil
}

// NewControlFormTicket builds a ticket with defaults matching the Rust/Python
// constructors: a fresh tckuuid, "create_ticket" type, and create_time=now.
func NewControlFormTicket(form ControlForm) ControlFormTicket {
	return ControlFormTicket{
		FormType:   defaultCreateTicketType,
		Tckuuid:    genUUID(),
		CreateTime: unixNow(),
		Hops:       []Hop{},
		Form:       form,
	}
}
