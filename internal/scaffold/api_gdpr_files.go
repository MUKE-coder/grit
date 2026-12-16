package scaffold

import "strings"

// GDPR data toolkit — right-to-access (export) and right-to-erasure (delete).
//
// GDPR Art. 15 (access) and Art. 17 (erasure) give a person the right to get a
// copy of everything you hold on them, and to have it deleted. This scaffolds
// both, plus the piece auditors actually ask for: proof the deletion happened
// without keeping the personal data it removed.
//
// Export gathers a user's records from every table that references them into a
// single JSON bundle. Erasure hard-deletes the child records that exist only to
// serve that user (sessions, uploads, 2FA secrets, …) and anonymizes the user
// row itself — scrubbing name, email and every other PII column while keeping
// the id, so foreign-key references elsewhere resolve to a tombstone rather than
// dangling. It never touches the tamper-evident activity log: those rows carry a
// bare UUID, not inline PII, so once the user row is scrubbed they're already
// anonymized, and mutating them would break the hash chain.
//
// Every erasure appends one row to a deletion_journal that is itself a
// hash chain (the same construction as the activity log): who erased whom, when,
// and how many records fell — but never the erased person's data. That's the
// evidence an auditor verifies, and VerifyJournalChain proves no row was altered
// or dropped after the fact.

func apiGDPRModelGo() string {
	src := `package models

import (
	"time"

	"{{MODULE}}/internal/ids"
	"gorm.io/gorm"
)

// DeletionJournal is one tamper-evident record of a GDPR erasure. It proves a
// deletion happened without retaining the personal data that was deleted: it
// holds the erased user's opaque id (anonymized once their row is scrubbed), the
// admin who performed it, per-table counts, and a hash-chain link. Read-only —
// never updated or deleted, or the chain breaks.
type DeletionJournal struct {
	ID              string ~gorm:"primarykey;size:36" json:"id"~
	DeletedUserID   string ~gorm:"size:36;index" json:"deleted_user_id"~ // UUID only — no PII
	ActorID         string ~gorm:"size:36" json:"actor_id"~              // who ran the erasure
	ActorEmail      string ~gorm:"size:255" json:"actor_email"~          // the admin, not the erased user
	Reason          string ~gorm:"size:500" json:"reason"~
	RecordsAffected int    ~json:"records_affected"~
	Counts          string ~gorm:"type:text" json:"counts"~ // JSON: {"uploads":3,"sessions":2}

	PrevHash string ~gorm:"size:64" json:"prev_hash"~            // hex sha256, "" for the genesis row
	Hash     string ~gorm:"size:64;uniqueIndex" json:"hash"~     // hex sha256(prev_hash || canonical)

	CreatedAt time.Time ~gorm:"index" json:"created_at"~
}

func (d *DeletionJournal) BeforeCreate(tx *gorm.DB) error {
	if d.ID == "" {
		d.ID = ids.New()
	}
	return nil
}
`
	return strings.ReplaceAll(src, "~", "`")
}

func apiGDPRServiceGo() string {
	src := `package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/erasure"
	"{{MODULE}}/internal/models"
)

// ErrUserNotFound is returned when the target of an export or erasure doesn't
// exist (or was already erased and hard-deleted).
var ErrUserNotFound = errors.New("user not found")

// UserExport is the right-to-access bundle: everything the system holds about
// one person, gathered from every table that references them.
type UserExport struct {
	GeneratedAt time.Time              ~json:"generated_at"~
	Profile     models.User            ~json:"profile"~
	Uploads     []models.Upload        ~json:"uploads"~
	Sessions    []models.Session       ~json:"sessions"~
	Layout      *models.DashboardLayout ~json:"dashboard_layout,omitempty"~
	TwoFactor   struct {
		Enabled bool ~json:"enabled"~
	} ~json:"two_factor"~

	// The activity log is not held here. A long-lived account has tens of
	// thousands of rows, and the export used to read every one of them into
	// memory before writing the first byte. WriteJSON reads them a page at a
	// time as it writes, with the database handle the export was made with.
	db     *gorm.DB
	userID string
}

// ExportUserData collects a full copy of a user's data. The User's Password and
// OAuth ids are hidden by their json:"-" tags, so the bundle carries the
// person's data without leaking secrets. Bind db to the request's context, so
// an export the client abandoned stops reading.
//
// Every read's error is returned: an export that quietly left out a table would
// be handed to the person as complete, and a right-of-access answer that is
// missing data is the failure GDPR Art. 15 exists to prevent.
func ExportUserData(db *gorm.DB, userID string) (*UserExport, error) {
	var user models.User
	if err := db.First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	// Scrub secrets from the in-memory copy too. The json:"-" tags keep these out
	// of the HTTP response, but clearing them here means no code path can leak the
	// password hash or OAuth ids out of the bundle.
	user.Password = ""
	user.GoogleID = ""
	user.GithubID = ""

	out := &UserExport{GeneratedAt: time.Now().UTC(), Profile: user, db: db, userID: userID}
	if err := db.Where("user_id = ?", userID).Find(&out.Uploads).Error; err != nil {
		return nil, fmt.Errorf("export uploads: %w", err)
	}
	if err := db.Where("user_id = ?", userID).Find(&out.Sessions).Error; err != nil {
		return nil, fmt.Errorf("export sessions: %w", err)
	}

	var layouts []models.DashboardLayout
	if err := db.Where("user_id = ?", userID).Limit(1).Find(&layouts).Error; err != nil {
		return nil, fmt.Errorf("export dashboard layout: %w", err)
	}
	if len(layouts) == 1 {
		out.Layout = &layouts[0]
	}
	// Only whether two-factor is on: the secret and the backup codes never leave
	// the table, not even into this process's memory.
	var enabled []bool
	if err := db.Model(&models.TwoFactorConfig{}).Where("user_id = ?", userID).Limit(1).Pluck("enabled", &enabled).Error; err != nil {
		return nil, fmt.Errorf("export two-factor: %w", err)
	}
	out.TwoFactor.Enabled = len(enabled) == 1 && enabled[0]
	return out, nil
}

// exportActivityPage is how many activity rows an export holds at once.
const exportActivityPage = 500

// exportHead is UserExport without its methods, for the part of the bundle
// that is marshalled in one piece.
type exportHead UserExport

// WriteJSON writes the bundle to w, the activity log last and a page at a time,
// newest first. Its output is the bundle as one JSON object.
//
// Once the first byte is written a failure cannot change the response status,
// so a failed page leaves the JSON unterminated: the file does not parse, rather
// than parsing as a complete export with rows missing.
func (e *UserExport) WriteJSON(w io.Writer) error {
	head, err := json.Marshal((*exportHead)(e))
	if err != nil {
		return err
	}
	// head is an object; the activity array goes in before its closing brace.
	if _, err := w.Write(head[:len(head)-1]); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ~,"activity":[~); err != nil {
		return err
	}

	// Pages by id, newest first. Ids are time-ordered, so this is creation
	// order. A keyset cursor rather than OFFSET, which would have the database
	// count past every row already written before returning the next page.
	first, after := true, ""
	for {
		var page []models.UserActivity
		q := e.db.Where("user_id = ?", e.userID)
		if after != "" {
			q = q.Where("id < ?", after)
		}
		if err := q.Order("id desc").Limit(exportActivityPage).Find(&page).Error; err != nil {
			return fmt.Errorf("export activity: %w", err)
		}
		for i := range page {
			row, err := json.Marshal(&page[i])
			if err != nil {
				return err
			}
			if !first {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			first = false
			if _, err := w.Write(row); err != nil {
				return err
			}
		}
		if len(page) < exportActivityPage {
			break
		}
		after = page[len(page)-1].ID
	}
	_, err = io.WriteString(w, "]}")
	return err
}

// MarshalJSON is WriteJSON into memory, for a caller that hands the bundle to
// json.Marshal or gin's c.JSON. The rows are still read a page at a time.
func (e *UserExport) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	if err := e.WriteJSON(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// The tables erasure deletes from are registered with internal/erasure:
// the framework's own in models/erasable.go, and every resource generated
// with --owned-by from its model file.

// EraseUser fulfils a right-to-erasure request in one transaction: hard-delete
// the user's child PII, anonymize the user row, and append a tamper-evident
// journal entry. The activity log is deliberately left untouched — its rows hold
// only a UUID, so scrubbing the user row anonymizes them too, and editing them
// would break the audit hash chain.
func EraseUser(db *gorm.DB, targetID, actorID, actorEmail, reason string) (*models.DeletionJournal, error) {
	var journal *models.DeletionJournal

	err := db.Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.First(&user, "id = ?", targetID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrUserNotFound
			}
			return err
		}

		// What goes is whatever registered with the erasure package: the
		// framework's own tables and every resource generated with --owned-by.
		// This was a list of nine framework tables, and erasing a user left every
		// app record they owned in place while the journal called it done.
		counts, total, err := erasure.Scrub(tx, targetID)
		if err != nil {
			return err
		}

		countsJSON, _ := json.Marshal(counts)

		var prev models.DeletionJournal
		prevHash := ""
		if err := tx.Order("created_at desc, id desc").First(&prev).Error; err == nil {
			prevHash = prev.Hash
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		j := &models.DeletionJournal{
			DeletedUserID:   targetID,
			ActorID:         actorID,
			ActorEmail:      actorEmail,
			Reason:          reason,
			RecordsAffected: total,
			Counts:          string(countsJSON),
			PrevHash:        prevHash,
			CreatedAt:       time.Now().UTC(),
		}
		j.Hash = JournalHash(prevHash, j)
		if err := tx.Create(j).Error; err != nil {
			return err
		}
		journal = j
		return nil
	})
	if err != nil {
		return nil, err
	}
	return journal, nil
}

// canonicalJournal is the stable serialization hashed into the chain. It
// excludes ID (random, uncorrelated) and PrevHash/Hash (derived) so the digest
// depends only on the entry's content.
func canonicalJournal(j *models.DeletionJournal) string {
	return fmt.Sprintf("%s|%s|%s|%s|%d|%s|%d",
		j.DeletedUserID, j.ActorID, j.ActorEmail, j.Reason,
		j.RecordsAffected, j.Counts, j.CreatedAt.UTC().Unix())
}

// JournalHash returns hex(sha256(prevHash || canonical(entry))) — the same
// construction the activity log uses, so the two chains verify identically.
func JournalHash(prevHash string, j *models.DeletionJournal) string {
	sum := sha256.Sum256([]byte(prevHash + canonicalJournal(j)))
	return hex.EncodeToString(sum[:])
}

// JournalVerification is the result of replaying the deletion journal.
type JournalVerification struct {
	Verified bool   ~json:"verified"~
	Count    int    ~json:"count"~
	BrokenAt string ~json:"broken_at,omitempty"~ // id of the first row that fails
}

// VerifyJournalChain replays the whole journal in order and confirms each row's
// stored hash equals a fresh recomputation, and that each PrevHash links to the
// row before it. Any post-hoc edit, reorder, or deletion surfaces here.
func VerifyJournalChain(db *gorm.DB) (*JournalVerification, error) {
	var rows []models.DeletionJournal
	if err := db.Order("created_at asc, id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	// Guard against a tie on created_at producing a nondeterministic order by
	// sorting on the same keys the writer used.
	sort.SliceStable(rows, func(a, b int) bool {
		if rows[a].CreatedAt.Equal(rows[b].CreatedAt) {
			return rows[a].ID < rows[b].ID
		}
		return rows[a].CreatedAt.Before(rows[b].CreatedAt)
	})

	prevHash := ""
	for i := range rows {
		r := rows[i]
		if r.PrevHash != prevHash {
			return &JournalVerification{Verified: false, Count: len(rows), BrokenAt: r.ID}, nil
		}
		if JournalHash(prevHash, &r) != r.Hash {
			return &JournalVerification{Verified: false, Count: len(rows), BrokenAt: r.ID}, nil
		}
		prevHash = r.Hash
	}
	return &JournalVerification{Verified: true, Count: len(rows)}, nil
}
`
	return strings.ReplaceAll(src, "~", "`")
}

func apiGDPRHandlerGo() string { return tmpl("api/handlers/gdpr.go") }

func apiGDPRTestGo() string {
	src := `package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
)

func gdprDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Upload{}, &models.Session{}, &models.UserActivity{},
		&models.DashboardLayout{}, &models.DeletionJournal{},
		&models.PasswordResetToken{}, &models.UserRole{}, &models.TwoFactorConfig{},
		&models.TrustedDevice{}, &models.TOTPPendingToken{}, &models.Notification{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func seedUserWithData(t *testing.T, db *gorm.DB, email string) models.User {
	t.Helper()
	u := models.User{FirstName: "Real", LastName: "Person", Email: email, Password: "hash", Active: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	db.Create(&models.Upload{UserID: u.ID, Filename: "a.png"})
	db.Create(&models.Upload{UserID: u.ID, Filename: "b.png"})
	db.Create(&models.Session{UserID: u.ID})
	db.Create(&models.UserActivity{UserID: u.ID, Action: "login", Summary: "signed in"})
	return u
}

func TestExportGathersEverything(t *testing.T) {
	db := gdprDB(t)
	u := seedUserWithData(t, db, "export@test.dev")

	bundle, err := ExportUserData(db, u.ID)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if bundle.Profile.Email != "export@test.dev" {
		t.Errorf("profile email = %q", bundle.Profile.Email)
	}
	if len(bundle.Uploads) != 2 {
		t.Errorf("uploads = %d, want 2", len(bundle.Uploads))
	}
	if len(bundle.Sessions) != 1 {
		t.Errorf("sessions = %d, want 1", len(bundle.Sessions))
	}
	var written struct {
		Activity []models.UserActivity ~json:"activity"~
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := json.Unmarshal(raw, &written); err != nil {
		t.Fatalf("export is not JSON: %v", err)
	}
	if len(written.Activity) != 1 {
		t.Errorf("activity = %d, want 1", len(written.Activity))
	}
	if bundle.Profile.Password != "" {
		t.Errorf("export leaked the password hash")
	}
}

// A long activity log is written whole, newest first, while no read holds more
// than one page of it.
func TestExportStreamsActivityInPages(t *testing.T) {
	db := gdprDB(t)
	u := seedUserWithData(t, db, "pages@test.dev")
	rows := make([]models.UserActivity, 2*exportActivityPage+2)
	for i := range rows {
		rows[i] = models.UserActivity{UserID: u.ID, Action: "view", Summary: "row"}
	}
	if err := db.CreateInBatches(&rows, 200).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	largest := int64(0)
	if err := db.Callback().Query().After("gorm:query").Register("test:rows", func(tx *gorm.DB) {
		if tx.RowsAffected > largest {
			largest = tx.RowsAffected
		}
	}); err != nil {
		t.Fatal(err)
	}

	bundle, err := ExportUserData(db, u.ID)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var buf bytes.Buffer
	if err := bundle.WriteJSON(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	var written struct {
		Activity []models.UserActivity ~json:"activity"~
	}
	if err := json.Unmarshal(buf.Bytes(), &written); err != nil {
		t.Fatalf("export is not JSON: %v", err)
	}
	want := len(rows) + 1 // and the one seedUserWithData wrote
	if len(written.Activity) != want {
		t.Fatalf("activity = %d, want %d", len(written.Activity), want)
	}
	for i := 1; i < len(written.Activity); i++ {
		if written.Activity[i-1].ID <= written.Activity[i].ID {
			t.Fatalf("activity not newest first, or repeated, at %d", i)
		}
	}
	if largest > exportActivityPage {
		t.Errorf("one read held %d rows, want at most %d", largest, exportActivityPage)
	}
}

func TestExportUnknownUser(t *testing.T) {
	db := gdprDB(t)
	if _, err := ExportUserData(db, "nope"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("err = %v, want ErrUserNotFound", err)
	}
}

func TestEraseDeletesChildrenAndAnonymizes(t *testing.T) {
	db := gdprDB(t)
	u := seedUserWithData(t, db, "erase@test.dev")

	j, err := EraseUser(db, u.ID, "admin-1", "admin@test.dev", "user request")
	if err != nil {
		t.Fatalf("erase: %v", err)
	}

	// Unscoped counts PHYSICAL rows. A soft delete would leave the row (and its
	// PII) in place while a plain Count hid it — so this must be Unscoped to prove
	// the data is actually gone, not just flagged deleted.
	var uploads, sessions int64
	db.Unscoped().Model(&models.Upload{}).Where("user_id = ?", u.ID).Count(&uploads)
	db.Unscoped().Model(&models.Session{}).Where("user_id = ?", u.ID).Count(&sessions)
	if uploads != 0 || sessions != 0 {
		t.Errorf("child rows survived erasure (soft-deleted?): uploads=%d sessions=%d", uploads, sessions)
	}

	var after models.User
	db.First(&after, "id = ?", u.ID)
	if after.Email == "erase@test.dev" || after.FirstName == "Real" {
		t.Errorf("user was not anonymized: %+v", after)
	}
	if after.Email != "erased-"+u.ID+"@deleted.invalid" {
		t.Errorf("tombstone email = %q", after.Email)
	}

	if j.RecordsAffected != 3 { // 2 uploads + 1 session
		t.Errorf("records affected = %d, want 3", j.RecordsAffected)
	}
}

func TestEraseKeepsActivityLog(t *testing.T) {
	db := gdprDB(t)
	u := seedUserWithData(t, db, "keep@test.dev")

	if _, err := EraseUser(db, u.ID, "admin-1", "admin@test.dev", ""); err != nil {
		t.Fatalf("erase: %v", err)
	}
	// The activity row must remain — it carries only the UUID, now anonymized.
	var acts int64
	db.Model(&models.UserActivity{}).Where("user_id = ?", u.ID).Count(&acts)
	if acts != 1 {
		t.Errorf("activity rows = %d, want 1 (audit trail must survive)", acts)
	}
}

func TestJournalChainVerifies(t *testing.T) {
	db := gdprDB(t)
	for _, e := range []string{"a@t.dev", "b@t.dev", "c@t.dev"} {
		u := seedUserWithData(t, db, e)
		if _, err := EraseUser(db, u.ID, "admin-1", "admin@test.dev", ""); err != nil {
			t.Fatalf("erase: %v", err)
		}
	}
	v, err := VerifyJournalChain(db)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !v.Verified || v.Count != 3 {
		t.Errorf("verification = %+v, want verified with 3 rows", v)
	}
}

func TestJournalTamperDetected(t *testing.T) {
	db := gdprDB(t)
	u := seedUserWithData(t, db, "tamper@t.dev")
	if _, err := EraseUser(db, u.ID, "admin-1", "admin@test.dev", "before"); err != nil {
		t.Fatalf("erase: %v", err)
	}
	// Forge the record: change the reason after the fact without rehashing.
	if err := db.Model(&models.DeletionJournal{}).Where("deleted_user_id = ?", u.ID).
		Update("reason", "after").Error; err != nil {
		t.Fatalf("tamper: %v", err)
	}
	v, _ := VerifyJournalChain(db)
	if v.Verified {
		t.Errorf("tampering was not detected")
	}
}
`
	return strings.ReplaceAll(src, "~", "`")
}

func adminGDPRPage() string {
	src := `"use client";

import { Suspense, useEffect, useRef, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { PageHeader } from "@/components/chrome/PageHeader";
import { apiClient } from "@/lib/api-client";
import { Shield, ShieldCheck, Download, Trash2, AlertTriangle, Loader2, Check, X, Search } from "@/lib/icons";
import { Button } from "@/components/ui/button";
import { inputClasses } from "@/components/ui/input";
import { Pill } from "@/components/ui/pill";
import { Note } from "@/components/ui/note";
import { EmptyState } from "@/components/ui/empty-state";

interface PickedUser {
  id: string;
  email: string;
  first_name?: string;
  last_name?: string;
}

// UserPicker — type to search the user directory instead of pasting a UUID.
// GDPR requests arrive as "delete john@acme.com", never as an id, so the raw
// id box was the wrong shape for the job. Selecting a user surfaces their id
// for the record.
function UserPicker({
  value,
  onChange,
}: {
  value: PickedUser | null;
  onChange: (u: PickedUser | null) => void;
}) {
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, [open]);

  const searchQ = useQuery({
    queryKey: ["gdpr-user-search", query],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/users", {
        params: { search: query, page_size: 8 },
      });
      return (data.data ?? []) as PickedUser[];
    },
    enabled: open,
  });

  const name = (u: PickedUser) =>
    [u.first_name, u.last_name].filter(Boolean).join(" ") || u.email;

  if (value) {
    return (
      <div className="flex min-w-[320px] flex-1 items-center justify-between gap-3 rounded-lg border border-accent-line bg-accent-soft px-3 py-2">
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium text-foreground">{name(value)}</span>
          <span className="block truncate font-mono text-xs text-text-muted">
            {value.email} &middot; {value.id}
          </span>
        </span>
        <button
          type="button"
          onClick={() => onChange(null)}
          className="shrink-0 rounded p-1 text-text-muted hover:text-foreground"
          title="Clear"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
    );
  }

  return (
    <div ref={boxRef} className="relative min-w-[320px] flex-1">
      <Search
        className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
        aria-hidden="true"
      />
      <input
        value={query}
        onChange={(e) => {
          setQuery(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        spellCheck={false}
        aria-label="Search a user by name or email"
        placeholder="Search a user by name or email…"
        className={inputClasses({ className: "pl-9" })}
      />
      {open && (
        <div className="absolute z-20 mt-1 max-h-72 w-full overflow-y-auto rounded-lg border border-border bg-bg-elevated shadow-xl">
          {searchQ.isLoading ? (
            <p className="flex items-center gap-2 px-3 py-3 text-sm text-text-muted">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Searching…
            </p>
          ) : (searchQ.data ?? []).length === 0 ? (
            <p className="px-3 py-3 text-sm text-text-muted">No users match.</p>
          ) : (
            (searchQ.data ?? []).map((u) => (
              <button
                key={u.id}
                type="button"
                onClick={() => {
                  onChange(u);
                  setOpen(false);
                  setQuery("");
                }}
                className="flex w-full flex-col items-start px-3 py-2 text-left hover:bg-bg-tertiary"
              >
                <span className="text-sm text-foreground">{name(u)}</span>
                <span className="font-mono text-xs text-text-muted">{u.email}</span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}

interface JournalRow {
  id: string;
  deleted_user_id: string;
  actor_email: string;
  reason: string;
  records_affected: number;
  created_at: string;
}

interface JournalMeta {
  verified: boolean;
  count: number;
  broken_at?: string;
}

// The boundary is what lets the build prerender this route: the screen reads
// ?user= with useSearchParams, and a client page that reads the URL with
// nothing suspending above it fails "next build" on the prerender.
export default function GDPRPage() {
  return (
    <Suspense fallback={null}>
      <GDPRScreen />
    </Suspense>
  );
}

function GDPRScreen() {
  const qc = useQueryClient();
  const [picked, setPicked] = useState<PickedUser | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [reason, setReason] = useState("");
  const [typed, setTyped] = useState("");
  const [msg, setMsg] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const userId = picked?.id ?? "";

  // The Users table's "Erase (GDPR)" action deep-links here with ?user=<id>,
  // so the request arrives with the subject already chosen.
  const searchParams = useSearchParams();
  const deepLinked = searchParams?.get("user");
  // biome-ignore lint/correctness/useExhaustiveDependencies: loads the deep-linked user once; picking another must not re-fetch it.
  useEffect(() => {
    if (!deepLinked || picked) return;
    apiClient
      .get("/api/users/" + deepLinked)
      .then(({ data }) => setPicked(data.data as PickedUser))
      .catch(() => {});
  }, [deepLinked]);

  const journalQ = useQuery({
    queryKey: ["gdpr-journal"],
    queryFn: async () => {
      const { data } = await apiClient.get("/api/gdpr/journal");
      return { rows: (data.data ?? []) as JournalRow[], meta: data.meta as JournalMeta };
    },
  });

  // Export streams the bundle to the browser as a downloaded JSON file — the
  // artifact you hand a data-subject-access request.
  const exportM = useMutation({
    mutationFn: async (id: string) => {
      const res = await apiClient.get("/api/users/" + id + "/gdpr-export");
      const blob = new Blob([JSON.stringify(res.data, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "user-" + id + "-export.json";
      a.click();
      URL.revokeObjectURL(url);
    },
    onSuccess: () => setMsg({ kind: "ok", text: "Export downloaded." }),
    onError: (e: unknown) => setMsg({ kind: "err", text: errMsg(e) }),
  });

  const eraseM = useMutation({
    mutationFn: async () => {
      const { data } = await apiClient.post("/api/users/" + userId + "/gdpr-erase", { reason });
      return data.data as { records_affected: number };
    },
    onSuccess: (d) => {
      setMsg({ kind: "ok", text: "Erased " + d.records_affected + " record(s) and anonymized the user." });
      setConfirming(false);
      setReason("");
      setTyped("");
      setPicked(null);
      qc.invalidateQueries({ queryKey: ["gdpr-journal"] });
    },
    onError: (e: unknown) => setMsg({ kind: "err", text: errMsg(e) }),
  });

  const meta = journalQ.data?.meta;
  // Case-insensitive, because an address is, and trimmed, because a paste
  // from an email client brings a space with it. Nothing else is forgiven.
  const emailMatches =
    !!picked && typed.trim().toLowerCase() === picked.email.trim().toLowerCase();

  return (
    <div>
      <PageHeader
        title="GDPR"
        subtitle="Right-to-access exports and right-to-erasure, with every erasure written to a tamper-evident journal."
      />

      {msg && (
        <div
          role="status"
          className={
            "mb-6 flex items-start gap-3 rounded-xl border px-4 py-3 " +
            (msg.kind === "ok"
              ? "border-success-line bg-success-soft"
              : "border-danger-line bg-danger-soft")
          }
        >
          {msg.kind === "ok" ? (
            <Check className="mt-0.5 h-4 w-4 shrink-0 text-success" aria-hidden="true" />
          ) : (
            <X className="mt-0.5 h-4 w-4 shrink-0 text-danger" aria-hidden="true" />
          )}
          <p className="text-sm text-text-secondary">{msg.text}</p>
        </div>
      )}

      {/* Find the person first.
          A request arrives as "delete john@acme.com", never as a UUID, and the
          two things you can do to them are a download and an erasure that
          cannot be undone. So the subject is chosen before either button
          exists, rather than sitting beside them waiting to be mis-clicked. */}
      <section className="mb-6 overflow-hidden rounded-2xl border border-border bg-bg-elevated">
        <header className="flex items-center gap-3 border-b border-border px-5 py-4">
          <span
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text"
            aria-hidden="true"
          >
            <Shield className="h-4 w-4" />
          </span>
          <div>
            <h2 className="text-[15px] font-semibold text-foreground">Find the person</h2>
            <p className="text-[13px] text-text-secondary">
              Requests arrive with a name or an email, so start from one.
            </p>
          </div>
        </header>

        <div className="px-5 py-5">
          <div className="flex flex-wrap items-center gap-3">
            <UserPicker
              value={picked}
              onChange={(u) => {
                setPicked(u);
                setConfirming(false);
              }}
            />
            <Button
              variant="outline"
              disabled={!userId}
              loading={exportM.isPending}
              onClick={() => exportM.mutate(userId)}
            >
              {!exportM.isPending && <Download className="h-3.5 w-3.5" />}
              Export data
            </Button>
            <Button variant="danger" disabled={!userId} onClick={() => setConfirming(true)}>
              <Trash2 className="h-3.5 w-3.5" />
              Erase&hellip;
            </Button>
          </div>

          <Note className="mt-3">
            <strong className="font-medium text-foreground">Export</strong> downloads a full JSON
            copy of their data, which is the artifact you hand back under Art. 15.{" "}
            <strong className="font-medium text-foreground">Erase</strong> hard-deletes their
            personal records and anonymises the account under Art. 17, and nothing undoes it.
          </Note>
        </div>

        {confirming && (
          <div className="border-t border-danger-line bg-danger-soft px-5 py-5">
            <div className="flex items-start gap-3">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-danger" aria-hidden="true" />
              <div className="min-w-0">
                <p className="text-sm font-medium text-foreground">
                  Erase {picked?.email ?? userId}?
                </p>
                <p className="mt-1 text-[13px] text-text-secondary">
                  This permanently deletes their uploads, sessions, two-factor enrolment and the
                  rest of their personal records, and anonymises the account. The audit trail is
                  kept, because the law that requires the erasure also requires the record of it.
                </p>
              </div>
            </div>

            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="erase-email"
                  className="mb-1.5 block text-xs font-medium uppercase tracking-wider text-text-muted"
                >
                  Type their email to confirm
                </label>
                {/* Typing the address is the confirmation; the reason below is
                    the record. A reason box on its own confirms nothing: you
                    can fill it in without ever reading whose account is about
                    to go, and the one mistake this page can make is erasing
                    the wrong person. */}
                <input
                  id="erase-email"
                  value={typed}
                  onChange={(e) => setTyped(e.target.value)}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder={picked?.email ?? ""}
                  className={inputClasses({ invalid: typed.length > 0 && !emailMatches }) + " font-mono text-xs"}
                />
              </div>
              <div>
                <label
                  htmlFor="erase-reason"
                  className="mb-1.5 block text-xs font-medium uppercase tracking-wider text-text-muted"
                >
                  Reason, for the journal
                </label>
                <input
                  id="erase-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  placeholder="Art. 17 request by email, 14 Nov"
                  className={inputClasses()}
                />
              </div>
            </div>

            <div className="mt-4 flex flex-wrap items-center gap-3">
              {/* The API refuses an erasure with no reason (422). Disabling
                  the button says so before the request rather than after it. */}
              <Button
                variant="danger"
                disabled={!emailMatches || reason.trim().length < 3}
                loading={eraseM.isPending}
                onClick={() => eraseM.mutate()}
              >
                {!eraseM.isPending && <Trash2 className="h-3.5 w-3.5" />}
                Erase permanently
              </Button>
              <Button variant="ghost" onClick={() => setConfirming(false)}>
                Cancel
              </Button>
              {!emailMatches && (
                <p className="text-[13px] text-text-muted">
                  The email has to match exactly.
                </p>
              )}
            </div>
          </div>
        )}
      </section>

      <section className="overflow-hidden rounded-2xl border border-border bg-bg-elevated">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4">
          <div>
            <h2 className="text-[15px] font-semibold text-foreground">Deletion journal</h2>
            <p className="text-[13px] text-text-secondary">
              Every Art. 17 erasure, hash-chained so a removed line shows up.
            </p>
          </div>
          {meta && (
            <Pill tone={meta.verified ? "good" : "bad"} dot>
              {meta.verified ? "Chain verified" : "Chain broken"}
            </Pill>
          )}
        </header>

        {journalQ.isLoading ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-4 w-4 animate-spin text-text-muted" aria-hidden="true" />
          </div>
        ) : !journalQ.data?.rows.length ? (
          <EmptyState
            icon={<ShieldCheck className="h-5 w-5" />}
            title="No erasures recorded"
            description="Nobody has been erased under Art. 17 yet. When somebody is, the entry appears here with who did it and why."
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left text-xs font-medium uppercase tracking-wider text-text-muted">
                  <th className="px-5 py-3 font-medium">Erased</th>
                  <th className="px-4 py-3 font-medium">By</th>
                  <th className="px-4 py-3 font-medium">Records</th>
                  <th className="px-4 py-3 font-medium">Reason</th>
                  <th className="px-5 py-3 font-medium">When</th>
                </tr>
              </thead>
              <tbody>
                {journalQ.data.rows.map((r) => (
                  <tr key={r.id} className="border-b border-border/60 last:border-0">
                    <td className="px-5 py-3 font-mono text-xs text-text-secondary" title={r.deleted_user_id}>
                      {r.deleted_user_id.slice(0, 8)}&hellip;
                    </td>
                    <td className="px-4 py-3 text-foreground">{r.actor_email || "—"}</td>
                    <td className="px-4 py-3 text-text-secondary tabular-nums">{r.records_affected}</td>
                    <td className="px-4 py-3 text-text-secondary">{r.reason || "—"}</td>
                    <td className="px-5 py-3 text-[13px] text-text-muted">
                      {new Date(r.created_at).toLocaleString()}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Note className="mt-4">
        An erasure here is not the same thing as deleting a user from the Users page. That is a
        reversible soft delete that keeps their data and is not recorded in this journal. This is
        the one that is permanent and the one a regulator asks to see.
      </Note>
    </div>
  );
}

function errMsg(e: unknown): string {
  const ax = e as { response?: { data?: { error?: { message?: string } } } };
  return ax?.response?.data?.error?.message || (e as Error)?.message || "Something went wrong";
}
`
	return strings.ReplaceAll(src, "~", "`")
}
