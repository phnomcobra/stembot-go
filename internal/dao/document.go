// Package dao implements a generic, document-oriented storage layer over
// SQLite, mirroring stembot-rust's dao/document.rs (and, transitively,
// stembot-python's stembot/dao/document.py). Objects are JSON documents
// grouped into named collections, with optional per-collection attribute
// indexes supporting a small query-expression language.
package dao

import (
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// DefaultConnectionStr is the default SQLite file used when no connection
// string is supplied.
const DefaultConnectionStr = "default.sqlite"

// ReservedAttributes are attribute names that cannot be used as index
// attributes, mirroring Python's RESERVED_ATTRIBUTES_NAMES.
var ReservedAttributes = map[string]bool{"limit": true}

//go:embed sql/*.sql
var sqlFiles embed.FS

// mustLoadSQL reads a SQL statement embedded from internal/dao/sql/name; it
// panics on failure since a missing file indicates a build-time packaging
// error, not a runtime condition callers can recover from.
func mustLoadSQL(name string) string {
	b, err := sqlFiles.ReadFile("sql/" + name)
	if err != nil {
		panic(fmt.Sprintf("dao: missing embedded SQL file %q: %v", name, err))
	}
	return strings.TrimSpace(string(b))
}

var (
	schemaSQL                       = mustLoadSQL("schema.sql")
	vacuumSQL                       = mustLoadSQL("vacuum.sql")
	insertObjectSQL                 = mustLoadSQL("insert_object.sql")
	upsertObjectSQL                 = mustLoadSQL("upsert_object.sql")
	selectAttributesByCollectionSQL = mustLoadSQL("select_attributes_by_collection.sql")
	upsertIndexEntrySQL             = mustLoadSQL("upsert_index_entry.sql")
	selectObjectValueSQL            = mustLoadSQL("select_object_value.sql")
	deleteObjectSQL                 = mustLoadSQL("delete_object.sql")
	popObjectSQL                    = mustLoadSQL("pop_object.sql")
	findEqSQL                       = mustLoadSQL("find_eq.sql")
	findNotEqSQL                    = mustLoadSQL("find_not_eq.sql")
	selectIndexByAttributeSQL       = mustLoadSQL("select_index_by_attribute.sql")
	findLikeSQL                     = mustLoadSQL("find_like.sql")
	findNotLikeSQL                  = mustLoadSQL("find_not_like.sql")
	selectObjectsByCollectionSQL    = mustLoadSQL("select_objects_by_collection.sql")
	insertAttributeSQL              = mustLoadSQL("insert_attribute.sql")
	deleteAttributeSQL              = mustLoadSQL("delete_attribute.sql")
	deleteIndexByAttributeSQL       = mustLoadSQL("delete_index_by_attribute.sql")
	insertCollectionSQL             = mustLoadSQL("insert_collection.sql")
	deleteCollectionSQL             = mustLoadSQL("delete_collection.sql")
	selectCollectionsSQL            = mustLoadSQL("select_collections.sql")
	selectCollectionObjuuidsSQL     = mustLoadSQL("select_collection_objuuids.sql")
	selectIndexEntriesSQL           = mustLoadSQL("select_index_entries.sql")
)

// Document is the core SQLite-backed storage layer. All Collections and
// Objects derived from the same ConnectionStr share one *sql.DB restricted
// to a single connection, mirroring Rust's Arc<Mutex<Connection>>.
type Document struct {
	ConnectionStr string
	db            *sql.DB
}

// DbPath returns the path for a file-backed SQLite database. Set
// STEMBOT_DEBIAN=1 in the environment to place databases under /var/agt/,
// mirroring the Rust `--features debian` build.
func DbPath(name string) string {
	if debianPaths || os.Getenv("STEMBOT_DEBIAN") == "1" {
		return fmt.Sprintf("/var/agt/%s.sqlite", name)
	}
	return fmt.Sprintf("%s.sqlite", name)
}

var debianPaths bool

// SetDebianPaths toggles whether DbPath places databases under /var/agt/.
func SetDebianPaths(enabled bool) { debianPaths = enabled }

// sqliteBusyTimeoutMS bounds how long a connection waits for a SQLITE_BUSY
// lock held by another connection to clear before giving up. File-backed
// databases (kvstore.sqlite, keys.sqlite, peers.sqlite, ...) are commonly
// opened concurrently by several short-lived CLI processes (agt-configure,
// agt-control) alongside the long-running agt-server; without this, a lock
// held by one process makes every other process fail instantly instead of
// waiting briefly for it to clear.
const sqliteBusyTimeoutMS = 60000

// withBusyTimeout appends a _pragma=busy_timeout(...) parameter to a SQLite
// DSN, merging with any query string connectionStr already has (e.g. the
// in-memory "file:name?mode=memory&cache=shared" DSNs in internal/collections).
func withBusyTimeout(connectionStr string) string {
	sep := "?"
	if strings.Contains(connectionStr, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%s_pragma=busy_timeout(%d)", connectionStr, sep, sqliteBusyTimeoutMS)
}

// NewDocument opens (creating if necessary) the SQLite database identified
// by connectionStr and ensures the schema exists.
func NewDocument(connectionStr string) (*Document, error) {
	db, err := sql.Open("sqlite", withBusyTimeout(connectionStr))
	if err != nil {
		return nil, fmt.Errorf("dao: open %q: %w", connectionStr, err)
	}
	// A single shared connection mirrors Rust's Arc<Mutex<Connection>> and
	// guarantees in-memory ("mode=memory") databases are not silently
	// recreated per-connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("dao: apply schema: %w", err)
	}
	return &Document{ConnectionStr: connectionStr, db: db}, nil
}

func (d *Document) Close() error { return d.db.Close() }

// ── UUID helpers ───────────────────────────────────────────────────────────

// GetUUID returns a new random UUIDv4 string.
func GetUUID() string { return uuid.NewString() }

// GetUUIDFromStr derives a deterministic UUID-shaped string from seed using
// SHA-256, mirroring get_uuid_str_from_str in the Rust/Python DAOs.
func GetUUIDFromStr(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	digest := hex.EncodeToString(sum[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", digest[0:8], digest[8:12], digest[12:16], digest[16:20], digest[20:32])
}

// ── Maintenance ──────────────────────────────────────────────────────────────

func (d *Document) Vacuum() error {
	_, err := d.db.Exec(vacuumSQL)
	return err
}

// ── Object CRUD ──────────────────────────────────────────────────────────────

func injectIDs(raw json.RawMessage, objuuid, coluuid string) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		// Non-object JSON values pass through unchanged (rare/never in
		// practice, since every model type here is a JSON object).
		return raw, nil
	}
	objJSON, _ := json.Marshal(objuuid)
	colJSON, _ := json.Marshal(coluuid)
	m["objuuid"] = objJSON
	m["coluuid"] = colJSON
	return json.Marshal(m)
}

// CreateObjectWithValue persists a new object with objuuid/coluuid injected
// into value.
func (d *Document) CreateObjectWithValue(coluuid, objuuid string, value json.RawMessage) error {
	body, err := injectIDs(value, objuuid, coluuid)
	if err != nil {
		return err
	}
	_, err = d.db.Exec(insertObjectSQL, coluuid, objuuid, string(body))
	return err
}

// CommitObject upserts an object and rebuilds its index entries.
func (d *Document) CommitObject(coluuid, objuuid string, value json.RawMessage) error {
	body, err := injectIDs(value, objuuid, coluuid)
	if err != nil {
		return err
	}
	if _, err := d.db.Exec(upsertObjectSQL, coluuid, objuuid, string(body)); err != nil {
		return err
	}

	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil // nothing to index if the body isn't valid JSON (shouldn't happen)
	}

	rows, err := d.db.Query(selectAttributesByCollectionSQL, coluuid)
	if err != nil {
		return err
	}
	type attrPath struct{ attribute, path string }
	var attrs []attrPath
	for rows.Next() {
		var a attrPath
		if err := rows.Scan(&a.attribute, &a.path); err != nil {
			rows.Close()
			return err
		}
		attrs = append(attrs, a)
	}
	rows.Close()

	for _, a := range attrs {
		v, ok := readKeyAtPath(a.path, parsed)
		if !ok {
			continue
		}
		valStr, err := valueToIndexString(v)
		if err != nil {
			continue
		}
		_, _ = d.db.Exec(upsertIndexEntrySQL, objuuid, coluuid, a.attribute, valStr)
	}
	return nil
}

// GetObjectValue returns the raw JSON body of objuuid.
func (d *Document) GetObjectValue(objuuid string) (json.RawMessage, error) {
	var text string
	err := d.db.QueryRow(selectObjectValueSQL, objuuid).Scan(&text)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("object not found: %s", objuuid)
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(text), nil
}

// PopObjectValue atomically deletes objuuid and returns the raw JSON body it
// held, in a single statement (DELETE ... RETURNING). This closes the race
// that a separate GetObjectValue-then-DeleteObject pair leaves open: when
// several callers fetch the same objuuid from a query result (e.g.
// Collection.loadAll draining overlapping Find/Pop calls), a plain
// read-then-delete lets more than one caller observe the row as present
// before any of them removes it. With an atomic delete, only the one
// caller whose DELETE actually matched a row gets the value back; every
// other concurrent caller for the same objuuid gets "object not found"
// without needing a prior, separately-racy read.
func (d *Document) PopObjectValue(objuuid string) (json.RawMessage, error) {
	var text string
	err := d.db.QueryRow(popObjectSQL, objuuid).Scan(&text)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("object not found: %s", objuuid)
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(text), nil
}

func (d *Document) DeleteObject(objuuid string) error {
	_, err := d.db.Exec(deleteObjectSQL, objuuid)
	return err
}

// ── Query ────────────────────────────────────────────────────────────────────

// Query is a single (attribute, expression) filter, e.g. ("dest", "$eq:a1").
type Query struct {
	Attribute  string
	Expression string
}

// FindObjuuids finds object UUIDs matching ALL supplied queries
// (intersection). An empty queries slice returns every UUID in the collection.
func (d *Document) FindObjuuids(coluuid string, queries []Query) ([]string, error) {
	return d.FindObjuuidsLimited(coluuid, queries, nil)
}

// FindObjuuidsLimited is like FindObjuuids but truncates the result to at
// most *limit entries. limit must be >= 1 if non-nil.
func (d *Document) FindObjuuidsLimited(coluuid string, queries []Query, limit *int) ([]string, error) {
	if limit != nil && *limit < 1 {
		return nil, fmt.Errorf("limit must be >= 1, got %d", *limit)
	}

	effective := make([]Query, 0, len(queries))
	for _, q := range queries {
		if !ReservedAttributes[q.Attribute] {
			effective = append(effective, q)
		}
	}

	if len(effective) == 0 {
		all, err := d.ListCollectionObjects(coluuid)
		if err != nil {
			return nil, err
		}
		return truncate(all, limit), nil
	}

	var objuuidLists [][]string
	for _, q := range effective {
		op, negate, subject := parseExpression(q.Expression)
		ids, err := d.runQuery(coluuid, q.Attribute, op, negate, subject)
		if err != nil {
			return nil, err
		}
		objuuidLists = append(objuuidLists, ids)
	}

	result := intersect(objuuidLists)
	return truncate(result, limit), nil
}

func truncate(ids []string, limit *int) []string {
	if limit == nil || *limit >= len(ids) {
		return ids
	}
	return ids[:*limit]
}

func intersect(lists [][]string) []string {
	if len(lists) == 0 {
		return []string{}
	}
	set := make(map[string]bool, len(lists[0]))
	for _, id := range lists[0] {
		set[id] = true
	}
	for _, list := range lists[1:] {
		next := make(map[string]bool)
		for _, id := range list {
			if set[id] {
				next[id] = true
			}
		}
		set = next
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}

func (d *Document) runQuery(coluuid, attribute string, op Operator, negate bool, subject string) ([]string, error) {
	switch op {
	case OpEq:
		sqlStr := findEqSQL
		if negate {
			sqlStr = findNotEqSQL
		}
		return d.queryStrings(sqlStr, attribute, subject, coluuid)
	case OpContains:
		return d.likeQuery(coluuid, attribute, "%"+subject+"%", negate)
	case OpStartswith:
		return d.likeQuery(coluuid, attribute, subject+"%", negate)
	case OpEndswith:
		return d.likeQuery(coluuid, attribute, "%"+subject, negate)
	default:
		rows, err := d.db.Query(selectIndexByAttributeSQL, attribute, coluuid)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id, value string
			if err := rows.Scan(&id, &value); err != nil {
				return nil, err
			}
			if matchOperator(op, value, subject) != negate {
				out = append(out, id)
			}
		}
		return out, nil
	}
}

func (d *Document) likeQuery(coluuid, attribute, pattern string, negate bool) ([]string, error) {
	sqlStr := findLikeSQL
	if negate {
		sqlStr = findNotLikeSQL
	}
	return d.queryStrings(sqlStr, attribute, pattern, coluuid)
}

func (d *Document) queryStrings(sqlStr string, args ...any) ([]string, error) {
	rows, err := d.db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func matchOperator(op Operator, value, subject string) bool {
	switch op {
	case OpGt:
		return compareCoerced(value, subject) == 1
	case OpGte:
		c := compareCoerced(value, subject)
		return c == 1 || c == 0
	case OpLt:
		return compareCoerced(value, subject) == -1
	case OpLte:
		c := compareCoerced(value, subject)
		return c == -1 || c == 0
	case OpInside:
		return strings.Contains(subject, value)
	case OpRegex:
		re, err := regexp.Compile(subject)
		if err != nil {
			return false
		}
		return re.MatchString(value)
	default:
		return false
	}
}

// ── Attributes ───────────────────────────────────────────────────────────────

func (d *Document) ListAttributes(coluuid string) ([]Query, error) {
	rows, err := d.db.Query(selectAttributesByCollectionSQL, coluuid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Query
	for rows.Next() {
		var attribute, path string
		if err := rows.Scan(&attribute, &path); err != nil {
			return nil, err
		}
		out = append(out, Query{Attribute: attribute, Expression: path})
	}
	return out, rows.Err()
}

func (d *Document) CreateAttribute(coluuid, attribute, path string) error {
	if ReservedAttributes[attribute] {
		return fmt.Errorf("%q is a reserved attribute name and cannot be used as a collection attribute", attribute)
	}
	if _, err := d.db.Exec(insertAttributeSQL, coluuid, attribute, path); err != nil {
		return err
	}

	rows, err := d.db.Query(selectObjectsByCollectionSQL, coluuid)
	if err != nil {
		return err
	}
	type objVal struct{ objuuid, value string }
	var all []objVal
	for rows.Next() {
		var ov objVal
		if err := rows.Scan(&ov.objuuid, &ov.value); err != nil {
			rows.Close()
			return err
		}
		all = append(all, ov)
	}
	rows.Close()

	for _, ov := range all {
		var parsed any
		if err := json.Unmarshal([]byte(ov.value), &parsed); err != nil {
			continue
		}
		v, ok := readKeyAtPath(path, parsed)
		if !ok {
			continue
		}
		valStr, err := valueToIndexString(v)
		if err != nil {
			continue
		}
		_, _ = d.db.Exec(upsertIndexEntrySQL, ov.objuuid, coluuid, attribute, valStr)
	}
	return nil
}

func (d *Document) DeleteAttribute(coluuid, attribute string) error {
	if ReservedAttributes[attribute] {
		return fmt.Errorf("%q is a reserved attribute name and cannot be deleted", attribute)
	}
	if _, err := d.db.Exec(deleteAttributeSQL, coluuid, attribute); err != nil {
		return err
	}
	_, err := d.db.Exec(deleteIndexByAttributeSQL, attribute, coluuid)
	return err
}

// ── Collections ──────────────────────────────────────────────────────────────

func (d *Document) CreateCollection(name string) (string, error) {
	coluuid := GetUUID()
	_, err := d.db.Exec(insertCollectionSQL, coluuid, name)
	if err != nil {
		return "", err
	}
	return coluuid, nil
}

func (d *Document) DeleteCollection(coluuid string) error {
	_, err := d.db.Exec(deleteCollectionSQL, coluuid)
	return err
}

func (d *Document) ListCollections() (map[string]string, error) {
	rows, err := d.db.Query(selectCollectionsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, coluuid string
		if err := rows.Scan(&name, &coluuid); err != nil {
			return nil, err
		}
		out[name] = coluuid
	}
	return out, rows.Err()
}

func (d *Document) ListCollectionObjects(coluuid string) ([]string, error) {
	return d.queryStrings(selectCollectionObjuuidsSQL, coluuid)
}

// ── Indexes ──────────────────────────────────────────────────────────────────

func (d *Document) ListIndexEntries(coluuid, attribute string) ([]Query, error) {
	rows, err := d.db.Query(selectIndexEntriesSQL, coluuid, attribute)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Query
	for rows.Next() {
		var objuuid, value string
		if err := rows.Scan(&objuuid, &value); err != nil {
			return nil, err
		}
		out = append(out, Query{Attribute: objuuid, Expression: value})
	}
	return out, rows.Err()
}

// ── Path traversal ───────────────────────────────────────────────────────────

// ReadKeyAtPath navigates a parsed JSON value along a path string such as
// "/key1/0/key2" (the first character is the delimiter).
func ReadKeyAtPath(path string, value any) (any, bool) {
	return readKeyAtPath(path, value)
}

func readKeyAtPath(path string, value any) (any, bool) {
	if path == "" {
		return nil, false
	}
	delim := path[:1]
	tokens := strings.Split(path[1:], delim)
	current := value
	for _, token := range tokens {
		if idx, err := strconv.Atoi(token); err == nil {
			arr, ok := current.([]any)
			if !ok || idx < 0 || idx >= len(arr) {
				return nil, false
			}
			current = arr[idx]
		} else {
			obj, ok := current.(map[string]any)
			if !ok {
				return nil, false
			}
			v, ok := obj[token]
			if !ok {
				return nil, false
			}
			current = v
		}
	}
	return current, true
}

func valueToIndexString(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
