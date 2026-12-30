// Package collections provides shared collection singletons for messaging,
// ticketing, key management, and peering, mirroring Rust's collections.rs /
// Python's equivalent module-level singletons.
//
// Each opener returns the same *dao.Collection[T] on every call (so all
// callers share the same SQLite connection and data), matching the Rust
// behavior where Collection wraps a shared Arc<Mutex<Connection>>.
package collections

import (
	"sync"

	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

const (
	connMessages = "file:stembot_messages?mode=memory&cache=shared"
	connTickets  = "file:stembot_tickets?mode=memory&cache=shared"
	connTraces   = "file:stembot_traces?mode=memory&cache=shared"
	connRoutes   = "file:stembot_routes?mode=memory&cache=shared"
)

var (
	messagesOnce sync.Once
	messages     *dao.Collection[models.NetworkMessageBox]
	messagesErr  error

	ticketsOnce sync.Once
	tickets     *dao.Collection[models.ControlFormTicket]
	ticketsErr  error

	tracesOnce sync.Once
	traces     *dao.Collection[models.TicketTraceResponse]
	tracesErr  error

	peersOnce sync.Once
	peers     *dao.Collection[models.Peer]
	peersErr  error

	routesOnce sync.Once
	routes     *dao.Collection[models.Route]
	routesErr  error

	kvstoreOnce sync.Once
	kvstore     *dao.KVStore
	kvstoreErr  error

	keysOnce sync.Once
	keys     *dao.Collection[models.Key]
	keysErr  error
)

// OpenMessages opens (or returns the cached singleton for) the in-memory
// "messages" collection.
func OpenMessages() (*dao.Collection[models.NetworkMessageBox], error) {
	messagesOnce.Do(func() {
		messages, messagesErr = dao.NewCollection[models.NetworkMessageBox]("messages", connMessages)
		if messagesErr == nil {
			_ = messages.CreateAttribute("dest", "/dest")
			_ = messages.CreateAttribute("timestamp", "/timestamp")
		}
	})
	return messages, messagesErr
}

// OpenTickets opens (or returns the cached singleton for) the in-memory
// "tickets" collection.
func OpenTickets() (*dao.Collection[models.ControlFormTicket], error) {
	ticketsOnce.Do(func() {
		tickets, ticketsErr = dao.NewCollection[models.ControlFormTicket]("tickets", connTickets)
		if ticketsErr == nil {
			_ = tickets.CreateAttribute("tckuuid", "/tckuuid")
			_ = tickets.CreateAttribute("create_time", "/create_time")
		}
	})
	return tickets, ticketsErr
}

// OpenTraces opens (or returns the cached singleton for) the in-memory
// "traces" collection.
func OpenTraces() (*dao.Collection[models.TicketTraceResponse], error) {
	tracesOnce.Do(func() {
		traces, tracesErr = dao.NewCollection[models.TicketTraceResponse]("traces", connTraces)
		if tracesErr == nil {
			_ = traces.CreateAttribute("tckuuid", "/tckuuid")
			_ = traces.CreateAttribute("hop_time", "/hop_time")
			_ = traces.CreateAttribute("network_ticket_type", "/network_ticket_type")
		}
	})
	return traces, tracesErr
}

// OpenPeers opens (or returns the cached singleton for) the file-backed
// "peers" collection.
func OpenPeers() (*dao.Collection[models.Peer], error) {
	peersOnce.Do(func() {
		peers, peersErr = dao.NewCollection[models.Peer]("peers", dao.DbPath("peers"))
		if peersErr == nil {
			_ = peers.CreateAttribute("agtuuid", "/agtuuid")
			_ = peers.CreateAttribute("polling", "/polling")
			_ = peers.CreateAttribute("url", "/url")
		}
	})
	return peers, peersErr
}

// OpenRoutes opens (or returns the cached singleton for) the in-memory
// "routes" collection.
func OpenRoutes() (*dao.Collection[models.Route], error) {
	routesOnce.Do(func() {
		routes, routesErr = dao.NewCollection[models.Route]("routes", connRoutes)
		if routesErr == nil {
			_ = routes.CreateAttribute("agtuuid", "/agtuuid")
			_ = routes.CreateAttribute("gtwuuid", "/gtwuuid")
			_ = routes.CreateAttribute("weight", "/weight")
		}
	})
	return routes, routesErr
}

// OpenKVStore opens (or returns the cached singleton for) the file-backed
// "kvstore" collection.
func OpenKVStore() (*dao.KVStore, error) {
	kvstoreOnce.Do(func() {
		kvstore, kvstoreErr = dao.NewKVStore(dao.DbPath("kvstore"))
	})
	return kvstore, kvstoreErr
}

// OpenKeys opens (or returns the cached singleton for) the file-backed
// "keys" collection.
func OpenKeys() (*dao.Collection[models.Key], error) {
	keysOnce.Do(func() {
		keys, keysErr = dao.NewCollection[models.Key]("keys", dao.DbPath("keys"))
		if keysErr == nil {
			_ = keys.CreateAttribute("create_time", "/create_time")
			_ = keys.CreateAttribute("expire_time", "/expire_time")
			_ = keys.CreateAttribute("agtuuid", "/agtuuid")
			_ = keys.CreateAttribute("type", "/type")
		}
	})
	return keys, keysErr
}

// VacuumAll vacuums every collection to reclaim space from deleted records.
func VacuumAll() error {
	if c, err := OpenMessages(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenTickets(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenTraces(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenPeers(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenRoutes(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenKVStore(); err == nil {
		_ = c.Vacuum()
	}
	if c, err := OpenKeys(); err == nil {
		_ = c.Vacuum()
	}
	return nil
}
