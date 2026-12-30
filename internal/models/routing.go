package models

// Route is a route to another agent through a gateway.
// Maps to Rust's models::routing::Route / Python's Route(BaseModel).
type Route struct {
	Agtuuid string  `json:"agtuuid"`
	Gtwuuid string  `json:"gtwuuid"`
	Weight  int64   `json:"weight"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

// Peer is a peering relationship with another agent.
// Maps to Rust's models::routing::Peer / Python's Peer(BaseModel).
type Peer struct {
	Agtuuid     *string  `json:"agtuuid"`
	Polling     bool     `json:"polling"`
	DestroyTime *float64 `json:"destroy_time"`
	RefreshTime *float64 `json:"refresh_time"`
	URL         *string  `json:"url"`
	Objuuid     *string  `json:"objuuid"`
	Coluuid     *string  `json:"coluuid"`
}
