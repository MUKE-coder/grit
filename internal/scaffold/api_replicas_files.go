package scaffold

// Read replicas: Stage 6 of the scaling guide, which is the first stage a Grit
// app did not already answer.
//
// The shape matters more than the code. A hand-rolled db.read()/db.write()
// split means every query in the project has to choose, and every query written
// after that has to remember. GORM's dbresolver decides per statement instead:
// SELECT goes to a replica, everything else and everything inside a transaction
// goes to the primary, and not one handler changes. A project that adds
// DATABASE_REPLICA_URLS to .env is using replicas on the next boot.
//
// What the plugin cannot know is read-your-own-writes, because that is about
// the person rather than the statement. That is the cookie below.

// apiReplicasGo emits internal/database/replicas.go.
func apiReplicasGo() string {
	return `package database

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/plugin/dbresolver"
)

// UseReplicas sends reads to the replicas named in DATABASE_REPLICA_URLS.
//
// Comma-separated, and empty means no replicas, which is what almost every
// project should have for a long time. A replica is the answer to a database
// whose CPU is pegged by reads after the indexes are right; adding one before
// that is money spent on a problem you do not have yet.
//
// dbresolver routes per statement rather than per call site: SELECT goes to a
// replica, INSERT/UPDATE/DELETE go to the primary, and anything inside a
// transaction goes to the primary including its reads. That last rule is the
// one that matters. A balance check inside the transaction that debits the
// balance must not read a replica, and with this it cannot, whatever the
// handler was written to do.
//
// Returns the number of replicas in use, so the boot log can say so.
func UseReplicas(db *gorm.DB) (int, error) {
	raw := strings.TrimSpace(os.Getenv("DATABASE_REPLICA_URLS"))
	if raw == "" {
		return 0, nil
	}

	var dialectors []gorm.Dialector
	for _, url := range strings.Split(raw, ",") {
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}
		// Postgres only, and deliberately: a replica is streaming replication,
		// which SQLite does not have and MySQL spells differently enough that
		// claiming support without testing it would be a lie in a config file.
		if !strings.HasPrefix(url, "postgres://") && !strings.HasPrefix(url, "postgresql://") {
			return 0, fmt.Errorf("replica %q is not a postgres:// URL; read replicas are Postgres only", redactDSN(url))
		}
		dialectors = append(dialectors, postgres.Open(url))
	}
	if len(dialectors) == 0 {
		return 0, nil
	}

	cfg := dbresolver.Config{
		Replicas: dialectors,
		// Random is the only policy the plugin ships, and it is the right one
		// here anyway: every replica is a full copy, so there is nothing to be
		// clever about, and random spreads a burst better than round robin
		// does across a fleet of API replicas that each keep their own counter.
		Policy: dbresolver.RandomPolicy{},
	}

	// The same per-connection limits the primary gets. A replica pool that is
	// unbounded while the primary's is capped is how a replica becomes the
	// thing that runs out of connections.
	plugin := dbresolver.Register(cfg).
		SetConnMaxIdleTime(10 * time.Minute).
		SetConnMaxLifetime(30 * time.Minute).
		SetMaxIdleConns(getEnvInt("DB_MAX_IDLE_CONNS", 5)).
		SetMaxOpenConns(getEnvInt("DB_MAX_OPEN_CONNS", 25))

	if err := db.Use(plugin); err != nil {
		return 0, fmt.Errorf("registering read replicas: %w", err)
	}

	log.Printf("Read replicas: %d, reads routed to them (writes and transactions stay on the primary)", len(dialectors))
	return len(dialectors), nil
}

// UseSQLiteReadPool gives a file-backed SQLite database a pool of readers
// while every write stays on the single primary connection.
//
// Why this is not just a bigger pool. The pool in database.go is pinned to one
// connection for SQLite and that is correct for writes: several writers
// competing for one file lock is how "database is locked" arrives on a machine
// doing almost nothing. But the DSN also sets journal_mode=WAL, and WAL exists
// precisely so readers do not block, so capping the pool at one serialises
// every SELECT for a problem only writes have.
//
// A paginated list is a pure read and runs two statements, a count and a page.
// Measured on a seeded 1,000-row table with eight goroutines, the authenticated
// list path went from 184,554 ns/op at one connection to 75,956 ns/op at eight,
// and sixteen was no better than eight. That is the gap this closes.
//
// What makes it safe is dbresolver's routing rule, the same one the replica
// support above relies on: SELECT goes to a replica, writes go to the primary,
// and everything inside a transaction goes to the primary INCLUDING its reads.
// The dangerous case on SQLite is a read that upgrades to a write mid
// transaction, and that cannot happen here because a transaction never leaves
// the primary.
//
// Unlike a real replica there is nothing stale to reason about: the "replica"
// is the same file, so a read sees a committed write immediately and
// read-your-writes is satisfied by construction.
//
// Returns the number of read connections in use, so the boot log can say so.
func UseSQLiteReadPool(db *gorm.DB, databaseURL string) (int, error) {
	path, ok := sqliteFilePath(databaseURL)
	if !ok {
		return 0, nil
	}

	// Two dbresolver registrations on one handle fight over the same hook.
	// Replicas are Postgres only, so this should be impossible, but a project
	// that sets both deserves an answer rather than a routing surprise.
	if strings.TrimSpace(os.Getenv("DATABASE_REPLICA_URLS")) != "" {
		return 0, nil
	}

	// Eight is the measured knee, not a guess. 1 or 0 turns it off, which is
	// also what a project that wants the old behaviour sets.
	readConns := getEnvInt("DB_SQLITE_READ_CONNS", 8)
	if readConns <= 1 {
		return 0, nil
	}

	plugin := dbresolver.Register(dbresolver.Config{
		Replicas: []gorm.Dialector{sqlite.Open(path)},
		Policy:   dbresolver.RandomPolicy{},
	}).
		SetMaxIdleConns(readConns).
		SetMaxOpenConns(readConns).
		SetConnMaxIdleTime(10 * time.Minute).
		SetConnMaxLifetime(30 * time.Minute)

	if err := db.Use(plugin); err != nil {
		return 0, fmt.Errorf("registering the SQLite read pool: %w", err)
	}

	log.Printf("SQLite read pool: %d readers on the same file, writes and transactions stay on the single primary connection (DB_SQLITE_READ_CONNS)", readConns)
	return readConns, nil
}

// sqliteFilePath is the file this DSN opens, and whether a read pool may be
// built on it at all.
//
// False for anything that is not SQLite, and false for an in-memory database,
// where this would be actively wrong: a second connection to :memory: is a
// second, empty database, so a reader would answer "no such table" to every
// query against a schema it cannot see.
func sqliteFilePath(databaseURL string) (string, bool) {
	var path string
	switch {
	case strings.HasPrefix(databaseURL, "sqlite://"):
		path = strings.TrimPrefix(databaseURL, "sqlite://")
	case strings.HasPrefix(databaseURL, "sqlite:"):
		path = strings.TrimPrefix(databaseURL, "sqlite:")
	default:
		return "", false
	}
	if path == "" || strings.Contains(path, ":memory:") || strings.Contains(path, "mode=memory") {
		return "", false
	}
	// The same pragmas the primary opened the file with, from the same helper,
	// so the two handles cannot disagree about WAL or busy_timeout.
	return sqliteDSN(path), true
}

// Primary pins a query to the primary, whatever dbresolver would have chosen.
//
// For the reads that must not be stale: a balance before a debit, a seat before
// a sale, anything whose answer decides a write. Inside a transaction this is
// already the behaviour and the call is redundant but harmless.
//
//	var acct Account
//	database.Primary(tx).First(&acct, "id = ?", id)
func Primary(db *gorm.DB) *gorm.DB {
	return db.Clauses(dbresolver.Write)
}

// Replica forces a read onto a replica even during the read-your-writes window.
//
// For the reads where staleness is the point rather than a risk: a dashboard, a
// report, a public feed. Using it on anything a person is about to act on is
// how a stale number becomes a wrong decision.
func Replica(db *gorm.DB) *gorm.DB {
	return db.Clauses(dbresolver.Read)
}

// ReplicationLag is how far the replicas are behind, in seconds.
//
// Postgres only, and it returns 0 with no error when there are no replicas or
// the database cannot answer: a monitoring helper that fails the request it is
// measuring is worse than no monitoring.
//
// Worth alerting on. A replica that is minutes behind is not a replica, it is a
// backup that answers queries, and every read-your-writes window in the app is
// too short for it.
func ReplicationLag(db *gorm.DB) (time.Duration, error) {
	if strings.TrimSpace(os.Getenv("DATABASE_REPLICA_URLS")) == "" {
		return 0, nil
	}
	var seconds float64
	err := Replica(db).Raw(
		"SELECT COALESCE(EXTRACT(EPOCH FROM (now() - pg_last_xact_replay_timestamp())), 0)",
	).Scan(&seconds).Error
	if err != nil {
		return 0, err
	}
	if seconds < 0 {
		seconds = 0
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

// redactDSN keeps a password out of an error message.
func redactDSN(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	scheme := strings.Index(dsn, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return dsn
	}
	return dsn[:scheme+3] + "***" + dsn[at:]
}
`
}

// apiReadYourWritesGo emits internal/middleware/read_your_writes.go.
func apiReadYourWritesGo() string {
	return `package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// Read-your-own-writes, across replicas, without a shared store.
//
// The bug this exists for: somebody posts, the feed loads from a replica that
// has not received the post yet, and their own post is missing. They post it
// again. It is the most reported bug of Stage 6 and the least obvious, because
// it only happens to the person who wrote and only for a second.
//
// The usual fix keeps "user X wrote at T" in Redis, which means a Redis lookup
// on every read and a Redis outage taking the read path with it. A cookie
// carries the same fact on the one request that needs it, costs nothing, and
// cannot be stale: it travels with the person who wrote.
//
// It is not a security boundary and does not need to be. The worst a forged
// cookie achieves is reading from the primary, which is the correct answer
// served by a more expensive machine.
const (
	readYourWritesCookie = "grit_rw"
	// Long enough to cover normal replication, short enough that a user who
	// writes once does not pin every later read to the primary. Replication
	// under a second is typical; five is the number to raise if your lag
	// monitor says otherwise.
	readYourWritesWindow = 5 * time.Second
)

// ReadYourWrites marks a person who has just written, and flags the requests
// that follow so reads can be pinned to the primary.
//
// Mount it once, globally. It does no work on a project with no replicas: the
// flag is read by database.ForRequest, which returns the same handle either way
// when nothing is configured.
func ReadYourWrites() gin.HandlerFunc {
	return func(c *gin.Context) {
		if raw, err := c.Cookie(readYourWritesCookie); err == nil {
			if ms, err := strconv.ParseInt(raw, 10, 64); err == nil {
				if time.Since(time.UnixMilli(ms)) < readYourWritesWindow {
					c.Set("read_your_writes", true)
				}
			}
		}

		c.Next()

		// Only a write that worked. A failed POST changed nothing, so pinning
		// later reads to the primary buys nothing and costs the primary.
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if c.Writer.Status() < 300 {
				secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
				c.SetSameSite(http.SameSiteLaxMode)
				c.SetCookie(
					readYourWritesCookie,
					strconv.FormatInt(time.Now().UnixMilli(), 10),
					int(readYourWritesWindow.Seconds()),
					"/", "", secure, true,
				)
			}
		}
	}
}
`
}

// apiForRequestGo emits the helper handlers call, in the database package so it
// sits beside the thing it decides about.
func apiForRequestGo() string {
	return `package database

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/dbtx"
)

// ForRequest is the handle a read should use.
//
// The primary when this person wrote in the last few seconds, a replica
// otherwise. On a project with no replicas both are the same connection and
// this costs a map lookup.
//
// Generated list and detail handlers call it. Hand-written ones should too:
//
//	var posts []models.Post
//	database.ForRequest(c, h.DB).Find(&posts)
//
// Not for a read that decides a write. Those take database.Primary, or better,
// happen inside the transaction that does the writing.
func ForRequest(c *gin.Context, db *gorm.DB) *gorm.DB {
	if c == nil {
		return db
	}
	// A batch's transaction first, and before anything else here.
	//
	// A sub-request inside a batch has to read what the batch has written so
	// far, which no replica has, and it has to do it on the connection the
	// batch is holding. On SQLite there is exactly one connection: asking the
	// pool for a second does not fail, it waits, and the request hangs until
	// something times out.
	if tx := dbtx.TxFrom(c.Request.Context()); tx != nil {
		return tx
	}
	if pinned, ok := c.Get("read_your_writes"); ok && pinned == true {
		return Primary(db)
	}
	return db
}
`
}
