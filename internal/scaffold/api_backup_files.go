package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// writeBackupFiles scaffolds the full-database backup subsystem:
//
//	models/backup.go       — the index row for each archive
//	internal/backup/*.go   — archive builder + restore replayer
//	handlers/backup.go     — list / generate / signed-URL download
//	cmd/backup/main.go     — `grit backup`  (upload, or --output a local file)
//	cmd/restore/main.go    — `grit restore` (migrate + replay a dump)
//
// Templates are written with "~" where a backtick belongs (Go raw strings can't
// contain backticks) and swapped back below.
func writeBackupFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		filepath.Join(apiRoot, "internal", "models", "backup.go"):   backupModelGo(),
		filepath.Join(apiRoot, "internal", "backup", "backup.go"):   backupServiceGo(),
		filepath.Join(apiRoot, "internal", "backup", "restore.go"):  backupRestoreGo(),
		filepath.Join(apiRoot, "internal", "handlers", "backup.go"): backupHandlerGo(),
		filepath.Join(apiRoot, "cmd", "backup", "main.go"):          backupCmdMainGo(),
		filepath.Join(apiRoot, "cmd", "restore", "main.go"):         restoreCmdMainGo(),
	}
	// cmd/backup opens the stores config.go describes. An older config.go does
	// not describe them, so the command it has stays until the storage repair
	// has brought config.go up to date, and that repair writes it then.
	if configPath := filepath.Join(apiRoot, "internal", "config", "config.go"); fileExists(configPath) && !fileContains(configPath, backupCLIConfigMarker) {
		delete(files, filepath.Join(apiRoot, "cmd", "backup", "main.go"))
	}

	for path, content := range files {
		content = strings.ReplaceAll(content, "~", "`")
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

// backupModelGo is the index row for one archive. The archive itself lives in
// object storage; this table is what the API, admin panel and CLI list.
func backupModelGo() string {
	return `package models

import (
	"time"

	"{{MODULE}}/internal/ids"
	"gorm.io/gorm"
)

// Backup indexes one full-database snapshot. The archive lives in object storage
// (R2 / S3 / MinIO) under the "backups/" prefix; this row is what the admin UI,
// the REST API and the CLI read. Lifecycle:
//
//	RUNNING -> READY | FAILED -> PURGED
//
// PURGED means rolling retention deleted the object but we kept the row, so the
// audit trail still shows a backup existed on that date.
type Backup struct {
	ID          string     ~gorm:"primarykey;size:36" json:"id"~
	Kind        string     ~gorm:"size:20;index" json:"kind"~   // WEEKLY | MANUAL | CLI
	Status      string     ~gorm:"size:20;index" json:"status"~ // RUNNING | READY | FAILED | PURGED
	StorageKey  string     ~gorm:"size:512" json:"-"~
	SizeBytes   int64      ~json:"size_bytes"~
	TableCount  int        ~json:"table_count"~
	RowCount    int        ~json:"row_count"~
	RowCounts   string     ~gorm:"type:text" json:"-"~ // JSON map of table -> rows
	Error       string     ~gorm:"size:1000" json:"error,omitempty"~
	CreatedAt   time.Time  ~json:"created_at"~
	CompletedAt *time.Time ~json:"completed_at,omitempty"~
}

// BeforeCreate assigns a UUID so backup ids are opaque in download URLs.
func (m *Backup) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = ids.New()
	}
	if m.Status == "" {
		m.Status = "RUNNING"
	}
	return nil
}

// BackupSchedule is the single-row configuration for automatic backups. The
// scheduler ticks frequently and consults this row to decide whether a backup
// is due — so the period can be changed at runtime without re-registering cron.
//
//	Frequency: daily | weekly | monthly | yearly (default weekly)
//	Time:      "HH:MM" server-local time-of-day the run should land at
//	Enabled:   master switch for automatic backups (manual backups still work)
type BackupSchedule struct {
	ID        uint      ~gorm:"primarykey" json:"-"~ // singleton, id = 1
	Frequency string    ~gorm:"size:20;default:weekly" json:"frequency"~
	Time      string    ~gorm:"size:5;default:02:00" json:"time"~
	// No default: it would make Enabled:false unstorable on create, so a
	// schedule created as disabled would still run backups.
	Enabled   bool      ~json:"enabled"~
	UpdatedAt time.Time ~json:"updated_at"~
}

func (BackupSchedule) TableName() string { return "backup_schedules" }
`
}

// backupServiceGo builds the archive. Table names come from the model registry —
// never from user input — which is the single most important security property
// here: a dynamic table name would leak the whole database.
func backupServiceGo() string {
	return `package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/storage"
)

// KeepBackups is how many READY archives rolling retention keeps.
const KeepBackups = 4

// ErrStorageUnconfigured is returned when object storage isn't set up. The weekly
// cron treats it as a silent skip so local dev doesn't spam failures.
var ErrStorageUnconfigured = errors.New("object storage is not configured")

// Service produces full-database backups and uploads them to object storage.
type Service struct {
	DB      *gorm.DB
	Storage *storage.Storage
}

// DiskName is the storage disk archives go to when STORAGE_DISKS defines it.
// An archive holds every row of the database, so it belongs in a private
// bucket of its own rather than beside the files the app serves.
const DiskName = "backups"

// Store is where new archives go: the disk named DiskName when one is
// configured, and Storage otherwise.
func (s *Service) Store() *storage.Storage {
	if named := storage.Disks.Get(DiskName); named != nil {
		return named
	}
	return s.Storage
}

// stores are the places an archive may be: the backups disk, and the default
// store for archives taken before that disk was configured.
func (s *Service) stores() []*storage.Storage {
	var out []*storage.Storage
	store := s.Store()
	if store != nil {
		out = append(out, store)
	}
	if s.Storage != nil && s.Storage != store {
		out = append(out, s.Storage)
	}
	return out
}

// Locate is the store holding key, looking on the backups disk first.
func (s *Service) Locate(ctx context.Context, key string) *storage.Storage {
	for _, store := range s.stores() {
		if ok, err := store.Disk().Exists(ctx, key); err == nil && ok {
			return store
		}
	}
	return s.Store()
}

// Manifest is metadata.json — enough to verify a restore landed everything.
type Manifest struct {
	GeneratedAt time.Time      ~json:"generated_at"~
	Tables      []string       ~json:"tables"~
	RowCounts   map[string]int ~json:"row_counts"~
	TotalRows   int            ~json:"total_rows"~
}

// Tables returns every registered model's table name in registration order —
// parents before children, which is the order dump.sql must INSERT in for the
// foreign keys to hold.
//
// The list is derived from models.Models(), NEVER from user input, so a table
// name can't be injected into the raw SQL below. It also means every
// ~grit generate resource~ is automatically included in the next backup.
func Tables(db *gorm.DB) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	// joinTables are collected in a second bucket so they sort AFTER their
	// owning models — the m2m rows reference both sides, so both parent tables
	// must be inserted first on restore.
	var joinTables []string
	for _, m := range models.Models() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			return nil, fmt.Errorf("parsing model %T: %w", m, err)
		}
		if t := stmt.Schema.Table; t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
		// many_to_many fields create an implicit join table that is NOT in
		// models.Models(); without this its rows are silently dropped from
		// every backup (the relationship data vanishes on restore).
		for _, rel := range stmt.Schema.Relationships.Relations {
			if rel.JoinTable != nil {
				if t := rel.JoinTable.Table; t != "" && !seen[t] {
					seen[t] = true
					joinTables = append(joinTables, t)
				}
			}
		}
	}
	return append(out, joinTables...), nil
}

// streamTable reads one table row-at-a-time with raw database/sql, writing each
// row to the CSV entry AND an INSERT line to the dump buffer as it goes. Columns
// are scanned dynamically, so it works for any registered model (and join
// table). Crucially it holds ONE row in memory at a time — the whole table (let
// alone the whole database) is never materialised, which is what keeps the
// weekly backup from OOMing on a large database. Returns the row count.
//
// table comes from Tables() — the model registry, not user input — so it can't
// be injected into the raw SQL below.
func streamTable(ctx context.Context, sqlDB *sql.DB, table string, csvw *csv.Writer, dbuf *bufio.Writer) (int, error) {
	// #nosec G202 -- table comes from Tables(), the model registry, and never
	// from a request. A placeholder cannot carry a table name.
	rows, err := sqlDB.QueryContext(ctx, "SELECT * FROM \""+table+"\"")
	if err != nil {
		return 0, fmt.Errorf("select %s: %w", table, err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return 0, err
	}
	types := make([]string, len(colTypes))
	for i, ct := range colTypes {
		types[i] = strings.ToUpper(ct.DatabaseTypeName())
	}

	if err := csvw.Write(cols); err != nil {
		return 0, err
	}

	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = "\"" + c + "\""
	}
	prefix := "INSERT INTO \"" + table + "\" (" + strings.Join(quoted, ", ") + ") VALUES ("

	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	rec := make([]string, len(cols))
	sqlVals := make([]string, len(cols))

	count := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return count, fmt.Errorf("scanning %s: %w", table, err)
		}
		// Both formatters consume each value immediately (into a string), so
		// the driver reusing its []byte buffer between rows is harmless — no
		// per-row copy needed.
		for i, v := range vals {
			rec[i] = csvFormat(v)
			sqlVals[i] = sqlFormat(v, types[i])
		}
		if err := csvw.Write(rec); err != nil {
			return count, err
		}
		if _, err := dbuf.WriteString(prefix + strings.Join(sqlVals, ", ") + ");\n"); err != nil {
			return count, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return count, err
	}
	if count > 0 {
		dbuf.WriteString("\n")
	}
	return count, nil
}

// csvFormat renders a scanned value for a spreadsheet. NULL becomes an empty cell.
func csvFormat(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case time.Time:
		return t.Format(time.RFC3339)
	case []byte:
		return string(t)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// sqlFormat renders a scanned value as a SQL literal.
//
// The database type name matters: Postgres drivers hand back JSONB, TEXT and
// BYTEA all as []byte. Mislabelling one breaks the restore with errors like
// "invalid input syntax for type json", so we branch on the column type.
func sqlFormat(v any, dbType string) string {
	if v == nil {
		return "NULL"
	}
	switch t := v.(type) {
	case time.Time:
		return quote(t.Format(time.RFC3339Nano))
	case bool:
		if t {
			return "TRUE"
		}
		return "FALSE"
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []byte:
		switch {
		case strings.Contains(dbType, "BYTEA") || strings.Contains(dbType, "BLOB"):
			return "'\\x" + hex.EncodeToString(t) + "'"
		default: // JSON, JSONB, TEXT, VARCHAR — all arrive as bytes
			return quote(string(t))
		}
	case string:
		return quote(t)
	default:
		return quote(fmt.Sprintf("%v", v))
	}
}

// quote wraps a SQL string literal, doubling embedded single quotes. The restore
// splitter understands exactly this escaping and nothing fancier.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ArchiveTo streams the backup ZIP to w, holding one row in memory at a time:
//
//	tables/<table>.csv — one per table, opens in any spreadsheet
//	dump.sql           — INSERTs parent->child, wrapped in BEGIN/COMMIT
//	metadata.json      — row counts, for verifying a restore
//
// A zip.Writer only allows one entry open at a time, but dump.sql spans every
// table while the CSV entries are per-table. So the SQL is streamed to a temp
// file alongside the CSVs, then copied into its own entry at the end. Nothing
// buffers the whole database — this is the memory-safe path the weekly cron and
// object-storage upload use.
func (s *Service) ArchiveTo(ctx context.Context, w io.Writer) (Manifest, error) {
	man := Manifest{GeneratedAt: time.Now().UTC(), RowCounts: map[string]int{}}

	tables, err := Tables(s.DB)
	if err != nil {
		return man, err
	}
	sqlDB, err := s.DB.DB()
	if err != nil {
		return man, err
	}

	dumpFile, err := os.CreateTemp("", "grit-dump-*.sql")
	if err != nil {
		return man, err
	}
	dumpPath := dumpFile.Name()
	defer os.Remove(dumpPath)
	defer dumpFile.Close()
	dbuf := bufio.NewWriter(dumpFile)

	dbuf.WriteString("-- Grit full-database backup\n")
	dbuf.WriteString("-- Restore: run migrations on an empty database, then replay this file.\n")
	dbuf.WriteString("--   grit restore backup.zip     (or)     psql \"$DATABASE_URL\" < dump.sql\n\n")
	dbuf.WriteString("BEGIN;\n\n")

	zw := zip.NewWriter(w)

	for _, table := range tables {
		cw, err := zw.Create("tables/" + table + ".csv")
		if err != nil {
			return man, err
		}
		csvw := csv.NewWriter(cw)

		count, err := streamTable(ctx, sqlDB, table, csvw, dbuf)
		if err != nil {
			return man, err
		}
		csvw.Flush()
		if err := csvw.Error(); err != nil {
			return man, err
		}

		man.RowCounts[table] = count
		man.TotalRows += count
	}

	dbuf.WriteString("COMMIT;\n")
	if err := dbuf.Flush(); err != nil {
		return man, err
	}
	if _, err := dumpFile.Seek(0, io.SeekStart); err != nil {
		return man, err
	}

	dw, err := zw.Create("dump.sql")
	if err != nil {
		return man, err
	}
	if _, err := io.Copy(dw, dumpFile); err != nil {
		return man, err
	}

	man.Tables = tables
	mw, err := zw.Create("metadata.json")
	if err != nil {
		return man, err
	}
	enc := json.NewEncoder(mw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(man); err != nil {
		return man, err
	}

	return man, zw.Close()
}

// Archive builds the whole archive in memory. Prefer ArchiveTo for large
// databases; this convenience wrapper is fine for small/local use and keeps the
// original signature for any caller that already depends on it.
func (s *Service) Archive(ctx context.Context) ([]byte, Manifest, error) {
	var buf bytes.Buffer
	man, err := s.ArchiveTo(ctx, &buf)
	if err != nil {
		return nil, man, err
	}
	return buf.Bytes(), man, nil
}

// Start inserts the RUNNING row so callers can return it immediately and let the
// client poll while Run does the slow part.
func (s *Service) Start(kind string) (*models.Backup, error) {
	rec := &models.Backup{Kind: kind, Status: "RUNNING"}
	if err := s.DB.Create(rec).Error; err != nil {
		return nil, err
	}
	return rec, nil
}

// Run builds the archive, uploads it, flips the row to READY, then prunes old
// archives. A failed prune never fails the backup — the archive is already safe.
func (s *Service) Run(ctx context.Context, rec *models.Backup) error {
	store := s.Store()
	if store == nil {
		s.fail(rec, ErrStorageUnconfigured)
		return ErrStorageUnconfigured
	}

	// Stream the archive to a temp file (constant memory) and upload from it,
	// rather than building the whole ZIP in RAM.
	tmp, err := os.CreateTemp("", "grit-backup-*.zip")
	if err != nil {
		s.fail(rec, err)
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	defer tmp.Close()

	man, err := s.ArchiveTo(ctx, tmp)
	if err != nil {
		s.fail(rec, err)
		return err
	}
	size, err := tmp.Seek(0, io.SeekEnd)
	if err != nil {
		s.fail(rec, err)
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		s.fail(rec, err)
		return err
	}

	key := fmt.Sprintf("backups/%s-%s.zip", time.Now().UTC().Format("2006-01-02"), rec.ID)
	// Private, and refused if STORAGE_PUBLIC_PREFIXES would make backups/ public.
	if err := store.Disk().Put(ctx, key, tmp, storage.PutOptions{ContentType: "application/zip", Visibility: storage.VisibilityPrivate}); err != nil {
		s.fail(rec, err)
		return err
	}

	counts, _ := json.Marshal(man.RowCounts)
	now := time.Now()
	rec.Status = "READY"
	rec.StorageKey = key
	rec.SizeBytes = size
	rec.TableCount = len(man.Tables)
	rec.RowCount = man.TotalRows
	rec.RowCounts = string(counts)
	rec.CompletedAt = &now
	if err := s.DB.Save(rec).Error; err != nil {
		return err
	}

	if err := s.RollingCleanup(ctx, KeepBackups); err != nil {
		log.Printf("[backup] retention cleanup failed (archive is safe): %v", err)
	}
	return nil
}

// Generate is Start + Run, for callers that don't need the row up front (the
// weekly cron and the CLI).
func (s *Service) Generate(ctx context.Context, kind string) (*models.Backup, error) {
	rec, err := s.Start(kind)
	if err != nil {
		return nil, err
	}
	if err := s.Run(ctx, rec); err != nil {
		return rec, err
	}
	return rec, nil
}

func (s *Service) fail(rec *models.Backup, cause error) {
	msg := cause.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	now := time.Now()
	rec.Status = "FAILED"
	rec.Error = msg
	rec.CompletedAt = &now
	_ = s.DB.Save(rec).Error
}

// RollingCleanup keeps the newest ~keep~ READY archives and deletes the rest from
// object storage. Rows are marked PURGED rather than removed, so the audit trail
// still shows a backup ran that week.
func (s *Service) RollingCleanup(ctx context.Context, keep int) error {
	stores := s.stores()
	if len(stores) == 0 {
		return nil
	}
	var ready []models.Backup
	if err := s.DB.Where("status = ?", "READY").Order("created_at desc").Find(&ready).Error; err != nil {
		return err
	}
	if len(ready) <= keep {
		return nil
	}
	for _, b := range ready[keep:] {
		if b.StorageKey != "" {
			// From every store it may be on. A key already gone is not an error.
			for _, store := range stores {
				if err := store.Delete(ctx, b.StorageKey); err != nil {
					return fmt.Errorf("deleting %s: %w", b.StorageKey, err)
				}
			}
		}
		if err := s.DB.Model(&models.Backup{}).Where("id = ?", b.ID).
			Updates(map[string]any{"status": "PURGED", "storage_key": ""}).Error; err != nil {
			return err
		}
	}
	return nil
}

// ManualRateLimited reports whether a MANUAL backup was already taken inside the
// window. Weekly (cron) backups bypass this.
func (s *Service) ManualRateLimited(window time.Duration) (bool, error) {
	var count int64
	err := s.DB.Model(&models.Backup{}).
		Where("kind = ? AND created_at > ?", "MANUAL", time.Now().Add(-window)).
		Count(&count).Error
	return count > 0, err
}

// validFrequencies is the closed set of backup periods the UI offers.
var validFrequencies = map[string]bool{"daily": true, "weekly": true, "monthly": true, "yearly": true}

// GetSchedule returns the singleton backup-schedule row, seeding the default
// (weekly at 02:00, enabled) on first read.
func (s *Service) GetSchedule() (models.BackupSchedule, error) {
	var sc models.BackupSchedule
	err := s.DB.First(&sc, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sc = models.BackupSchedule{ID: 1, Frequency: "weekly", Time: "02:00", Enabled: true}
		if cerr := s.DB.Create(&sc).Error; cerr != nil {
			return sc, cerr
		}
		return sc, nil
	}
	return sc, err
}

// SaveSchedule validates and persists the backup schedule (upsert of the
// singleton row).
func (s *Service) SaveSchedule(frequency, tod string, enabled bool) (models.BackupSchedule, error) {
	if !validFrequencies[frequency] {
		return models.BackupSchedule{}, fmt.Errorf("invalid frequency %q", frequency)
	}
	if _, _, err := parseHHMM(tod); err != nil {
		return models.BackupSchedule{}, fmt.Errorf("invalid time %q (want HH:MM)", tod)
	}
	sc := models.BackupSchedule{ID: 1, Frequency: frequency, Time: tod, Enabled: enabled}
	if err := s.DB.Save(&sc).Error; err != nil {
		return sc, err
	}
	return sc, nil
}

// DueNow reports whether an automatic backup should run at time ~now~. It's
// called on every scheduler tick: a backup is due when the schedule is enabled,
// the current period's scheduled time has passed, and no SCHEDULED backup has
// been taken yet in this period (which also makes a missed run catch up on the
// next tick).
func (s *Service) DueNow(now time.Time) (bool, error) {
	sc, err := s.GetSchedule()
	if err != nil {
		return false, err
	}
	if !sc.Enabled {
		return false, nil
	}
	anchor := scheduleAnchor(now, sc.Frequency, sc.Time)
	if now.Before(anchor) {
		return false, nil
	}
	var last models.Backup
	err = s.DB.Where("kind = ? AND status IN ? AND created_at >= ?",
		"SCHEDULED", []string{"READY", "RUNNING"}, anchor).First(&last).Error
	if err == nil {
		return false, nil // already ran this period
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	return true, nil
}

// parseHHMM parses a "HH:MM" 24-hour time-of-day.
func parseHHMM(s string) (int, int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, 0, err
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("out of range")
	}
	return h, m, nil
}

// scheduleAnchor returns the most recent scheduled datetime for the current
// period (server-local): today for daily, this week's Sunday for weekly, the
// 1st for monthly, Jan 1 for yearly — each at the configured time-of-day.
func scheduleAnchor(now time.Time, frequency, tod string) time.Time {
	h, m, err := parseHHMM(tod)
	if err != nil {
		h, m = 2, 0
	}
	y, mon, d := now.Date()
	loc := now.Location()
	switch frequency {
	case "daily":
		return time.Date(y, mon, d, h, m, 0, 0, loc)
	case "monthly":
		return time.Date(y, mon, 1, h, m, 0, 0, loc)
	case "yearly":
		return time.Date(y, time.January, 1, h, m, 0, 0, loc)
	default: // weekly — rewind to this week's Sunday
		start := time.Date(y, mon, d, h, m, 0, 0, loc)
		return start.AddDate(0, 0, -int(now.Weekday()))
	}
}
`
}

// backupRestoreGo replays an archive. Restore is the real deliverable — a backup
// you've never restored is a rumour — so it ships as a first-class command.
func backupRestoreGo() string {
	return `package backup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"{{MODULE}}/internal/appendonly"
	"{{MODULE}}/internal/erasure"
	"{{MODULE}}/internal/models"
)

// insertTable returns the table an INSERT statement writes to, or "" for any
// other statement.
func insertTable(stmt string) string {
	s := strings.TrimSpace(stmt)
	const prefix = "INSERT INTO \""
	if !strings.HasPrefix(s, prefix) {
		return ""
	}
	rest := s[len(prefix):]
	if i := strings.Index(rest, "\""); i > 0 {
		return rest[:i]
	}
	return ""
}

// replayOrder puts a dump's INSERTs into an order the foreign keys accept.
//
// The dump writes tables in models.Models() order, and the resource generator
// registers an --items child before its parent, so a straight replay inserted
// journal_lines before the journal_entries they point at and failed on the
// foreign key. Every project with line items had backups it could not restore.
// Reordering here rather than only in the backup rescues archives that were
// already written.
func replayOrder(db *gorm.DB, stmts []string) []string {
	groups := map[string][]string{}
	var tables, others []string
	for _, s := range stmts {
		t := insertTable(s)
		if t == "" {
			others = append(others, s)
			continue
		}
		if _, seen := groups[t]; !seen {
			tables = append(tables, t)
		}
		groups[t] = append(groups[t], s)
	}
	out := append([]string{}, others...)
	for _, t := range dependencyOrder(db, tables) {
		out = append(out, groups[t]...)
	}
	return out
}

// dependencyOrder sorts tables so each comes after the tables its foreign keys
// point at, read from the models' own relationships. Unrelated tables keep the
// order they had, and a cycle, which a foreign key cannot form without a
// nullable column, falls back to that order for the tables caught in it.
func dependencyOrder(db *gorm.DB, tables []string) []string {
	needs := map[string]map[string]bool{}
	link := func(child, parent string) {
		if child == "" || parent == "" || child == parent {
			return
		}
		if needs[child] == nil {
			needs[child] = map[string]bool{}
		}
		needs[child][parent] = true
	}
	for _, m := range models.Models() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			continue
		}
		s := stmt.Schema
		for _, rel := range s.Relationships.Relations {
			if rel.FieldSchema == nil {
				continue
			}
			switch rel.Type {
			case schema.BelongsTo:
				link(s.Table, rel.FieldSchema.Table)
			case schema.HasOne, schema.HasMany:
				link(rel.FieldSchema.Table, s.Table)
			case schema.Many2Many:
				if rel.JoinTable != nil {
					link(rel.JoinTable.Table, s.Table)
					link(rel.JoinTable.Table, rel.FieldSchema.Table)
				}
			}
		}
	}

	present := map[string]bool{}
	for _, t := range tables {
		present[t] = true
	}
	placed := map[string]bool{}
	var out []string
	for len(out) < len(tables) {
		progressed := false
		for _, t := range tables {
			if placed[t] {
				continue
			}
			ready := true
			for p := range needs[t] {
				if present[p] && !placed[p] {
					ready = false
					break
				}
			}
			if ready {
				out = append(out, t)
				placed[t] = true
				progressed = true
			}
		}
		if !progressed {
			for _, t := range tables {
				if !placed[t] {
					out = append(out, t)
					placed[t] = true
				}
			}
		}
	}
	return out
}

// reapplyErasures puts back the deletion-journal entries made after the backup
// was taken, and erases those people again.
//
// The journal is only ever appended to, so the archive's copy is a prefix of
// the one that was just replaced: the missing entries go back verbatim, hashes
// and all, and the chain verifies exactly as it did. Each person is then
// scrubbed again, because the archive holds them as they were before they asked
// to be forgotten.
func reapplyErasures(tx *gorm.DB, before []models.DeletionJournal) (int, error) {
	if len(before) == 0 {
		return 0, nil
	}
	var restored []models.DeletionJournal
	if err := tx.Select("hash").Find(&restored).Error; err != nil {
		return 0, fmt.Errorf("reading the restored journal: %w", err)
	}
	have := make(map[string]bool, len(restored))
	for _, j := range restored {
		have[j.Hash] = true
	}
	n := 0
	for _, j := range before {
		if have[j.Hash] {
			continue
		}
		entry := j
		if err := tx.Create(&entry).Error; err != nil {
			return n, fmt.Errorf("restoring journal entry %s: %w", j.ID, err)
		}
		if _, _, err := erasure.Scrub(tx, j.DeletedUserID); err != nil {
			return n, fmt.Errorf("erasing %s again: %w", j.DeletedUserID, err)
		}
		n++
	}
	return n, nil
}

// SplitStatements splits our generated dump.sql into executable statements.
//
// This is NOT a general SQL parser — it doesn't need to be. We generate the file
// ourselves and only ever emit numbers, NULL/TRUE/FALSE, and single-quoted
// literals with '' escaping. Tracking quote state is therefore exact. Splitting
// naively on ";" would corrupt any value containing a semicolon.
func SplitStatements(script string) []string {
	var out []string
	var cur strings.Builder
	inString := false

	rs := []rune(script)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if inString {
			cur.WriteRune(c)
			if c == '\'' {
				// '' is an escaped quote, not the end of the literal.
				if i+1 < len(rs) && rs[i+1] == '\'' {
					cur.WriteRune('\'')
					i++
					continue
				}
				inString = false
			}
			continue
		}
		switch c {
		case '\'':
			inString = true
			cur.WriteRune(c)
		case ';':
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
		default:
			cur.WriteRune(c)
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

// stripComments removes SQL "--" comments, but ONLY when they're real comments
// and not part of a quoted string value. The naive line-based version dropped
// any line beginning with "--", which corrupted multi-line string values whose
// continuation line happened to start with "--" (e.g. a note field). This walks
// the script tracking string state (with '' escape handling), so text inside a
// literal is never touched.
func stripComments(script string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(script); i++ {
		c := script[i]
		if inString {
			b.WriteByte(c)
			if c == '\'' {
				// A doubled '' is an escaped quote — stays inside the string.
				if i+1 < len(script) && script[i+1] == '\'' {
					b.WriteByte(script[i+1])
					i++
					continue
				}
				inString = false
			}
			continue
		}
		if c == '\'' {
			inString = true
			b.WriteByte(c)
			continue
		}
		// Outside a string, "--" begins a comment that runs to end of line.
		if c == '-' && i+1 < len(script) && script[i+1] == '-' {
			for i < len(script) && script[i] != '\n' {
				i++
			}
			if i < len(script) {
				b.WriteByte('\n')
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// maxEntryBytes is how much of one archive entry a restore will read.
//
// Two figures rather than one, because the two entries are nothing alike.
// metadata.json is a handful of fields and anything near a megabyte of it is
// already wrong. dump.sql is the database, so the figure has to be generous,
// and 2 GiB is where generous stops: the dump is read into a string and then
// into statements, so the real ceiling on a restore is memory rather than this
// constant. A dump approaching it needs a streaming restore, not a bigger
// number here.
//
// Returned as a pair of types rather than one, because the zip header is
// unsigned and io.LimitReader is signed, and a cast between them is exactly
// what a scanner is right to ask about even where the value is a constant it
// could have checked itself.
func maxEntryBytes(name string) (header uint64, read int64) {
	if name == "dump.sql" {
		return 2 << 30, 2 << 30 // 2 GiB
	}
	return 8 << 20, 8 << 20 // 8 MiB
}

// Restore replays a backup archive into the connected database inside a single
// transaction: either every row lands or nothing does.
//
// The archive carries DATA, not schema — run migrations on the target database
// first (cmd/restore does this for you).
func Restore(db *gorm.DB, zipPath string) (Manifest, error) {
	var man Manifest

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return man, fmt.Errorf("opening %s: %w", zipPath, err)
	}
	defer zr.Close()

	var dump string
	for _, f := range zr.File {
		switch f.Name {
		case "dump.sql", "metadata.json":
			rc, err := f.Open()
			if err != nil {
				return man, err
			}
			// Bounded, because a zip entry decompresses to whatever it likes
			// and io.ReadAll keeps going until the process dies. A few
			// kilobytes of archive can be gigabytes of entry, which makes an
			// unbounded read here a denial of service needing no access beyond
			// handing somebody a backup file.
			//
			// The size in the zip header is not the bound: a header is written
			// by whoever made the archive. It is read only to refuse early,
			// with a message naming what was claimed. The LimitReader is what
			// actually holds, and reading one byte past the limit is how an
			// entry that reached it is told apart from one that happens to be
			// exactly that long.
			claimed, allowed := maxEntryBytes(f.Name)
			if f.UncompressedSize64 > claimed {
				rc.Close()
				return man, fmt.Errorf("%s in the archive says it is %d bytes, and a restore reads at most %d", f.Name, f.UncompressedSize64, claimed)
			}
			data, err := io.ReadAll(io.LimitReader(rc, allowed+1))
			rc.Close()
			if err != nil {
				return man, err
			}
			if uint64(len(data)) > claimed {
				return man, fmt.Errorf("%s in the archive is larger than the %d bytes a restore reads, whatever its header claims", f.Name, claimed)
			}
			if f.Name == "dump.sql" {
				dump = string(data)
			} else {
				_ = json.Unmarshal(data, &man)
			}
		}
	}
	if dump == "" {
		return man, errors.New("dump.sql not found in archive")
	}

	stmts := SplitStatements(stripComments(dump))
	return man, db.Transaction(func(tx *gorm.DB) error {
		// Clear every table the dump repopulates BEFORE replaying it. Migrations
		// run first (cmd/restore) and seed baseline rows — the default roles —
		// and the dump carries its own authoritative copy of those same rows.
		// Without this, replaying the dump's ADMIN/EDITOR/USER inserts collides
		// with the freshly seeded ones on the unique role-name index and the
		// whole restore aborts: the backup becomes unrestorable. Truncating first
		// makes the restored database match the backup exactly, and makes restore
		// idempotent onto a non-empty schema. Table names come from the manifest,
		// derived from models.Models() — never user input — so this is not an
		// injection surface. RESTART IDENTITY resets sequences; CASCADE handles
		// foreign keys regardless of order.
		// The deletion journal as it stands, before the archive replaces it. An
		// erasure made after the backup was taken is here and not in the archive,
		// and replaying the archive alone brought the person back and lost the
		// proof they had ever asked to be forgotten.
		var journal []models.DeletionJournal
		if tx.Migrator().HasTable(&models.DeletionJournal{}) {
			if err := tx.Order("created_at asc, id asc").Find(&journal).Error; err != nil {
				return fmt.Errorf("reading the deletion journal: %w", err)
			}
		}

		// Append-only tables refuse TRUNCATE by trigger, which is right for every
		// writer except this one: a restore rewrites them wholesale. Suspended for
		// this transaction only, and switched back on before it commits.
		resume, err := appendonly.Suspend(tx)
		if err != nil {
			return err
		}
		if len(man.Tables) > 0 {
			quoted := make([]string, len(man.Tables))
			for i, t := range man.Tables {
				quoted[i] = "\"" + t + "\""
			}
			if err := tx.Exec("TRUNCATE " + strings.Join(quoted, ", ") + " RESTART IDENTITY CASCADE").Error; err != nil {
				return fmt.Errorf("clearing tables before restore: %w", err)
			}
		}

		for _, s := range replayOrder(tx, stmts) {
			switch strings.ToUpper(strings.TrimSpace(s)) {
			case "BEGIN", "COMMIT":
				continue // we own the transaction
			}
			if err := tx.Exec(s).Error; err != nil {
				head := s
				if len(head) > 120 {
					head = head[:120] + "..."
				}
				return fmt.Errorf("executing %q: %w", head, err)
			}
		}
		reapplied, err := reapplyErasures(tx, journal)
		if err != nil {
			return err
		}
		if reapplied > 0 {
			log.Printf("Re-applied %d erasure(s) made after this backup was taken", reapplied)
		}
		return resume()
	})
}
`
}

// backupHandlerGo exposes list / generate / download over REST. Mounted on the
// admin group — backups are an operator feature.
func backupHandlerGo() string {
	return `package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"{{MODULE}}/internal/authz"
	"{{MODULE}}/internal/backup"
	"{{MODULE}}/internal/models"
	"{{MODULE}}/internal/storage"
	"{{MODULE}}/internal/respond"
)

const (
	// manualBackupWindow rate-limits on-demand backups. The weekly cron bypasses it.
	manualBackupWindow = 24 * time.Hour
	// downloadURLTTL: long enough for a slow phone, short enough that a leaked
	// link stops working before anyone can use it.
	downloadURLTTL = 15 * time.Minute
	// backupTimeout bounds a single run so a hung upload can't wedge the worker.
	backupTimeout = 30 * time.Minute
)

// BackupHandler serves the full-database backup index.
type BackupHandler struct {
	DB      *gorm.DB
	Storage *storage.Storage
}

func (h *BackupHandler) svc() *backup.Service {
	return &backup.Service{DB: h.DB, Storage: h.Storage}
}

// List returns backups newest-first. Poll it while one is RUNNING.
func (h *BackupHandler) List(c *gin.Context) {
	var items []models.Backup
	if err := h.DB.WithContext(c.Request.Context()).Order("created_at desc").Limit(50).Find(&items).Error; err != nil {
		respond.Fail(c, respond.CodeInternalError, "Failed to list backups")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

// Generate starts a manual backup in the background and returns the RUNNING row
// immediately — a full dump can take a while. Poll List until it flips to READY.
func (h *BackupHandler) Generate(c *gin.Context) {
	if h.svc().Store() == nil {
		respond.Fail(c, respond.CodeStorageUnavailable, "Object storage is not configured")
		return
	}

	limited, err := h.svc().ManualRateLimited(manualBackupWindow)
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "Failed to check rate limit")
		return
	}
	if limited {
		respond.Fail(c, respond.CodeRateLimited, "A manual backup was already taken in the last 24 hours")
		return
	}

	rec, err := h.svc().Start("MANUAL")
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "Failed to start backup")
		return
	}

	go func(r models.Backup) {
		ctx, cancel := context.WithTimeout(context.Background(), backupTimeout)
		defer cancel()
		_ = h.svc().Run(ctx, &r)
	}(*rec)

	c.JSON(http.StatusAccepted, gin.H{"data": rec, "message": "Backup started"})
}

// Download mints a short-lived pre-signed URL so the client pulls the archive
// straight from object storage — no proxying a multi-hundred-MB file through the API.
func (h *BackupHandler) Download(c *gin.Context) {
	// An archive holds every table, confidential ones included, because a
	// backup that omits them does not restore the application and nobody
	// finds that out until the worst possible moment. So the control is here,
	// on taking the file off the server, rather than on what goes into it.
	//
	// Every confidential table, not any: a caller who may read patient
	// records and not payroll must not be handed a file containing payroll.
	// Without this, a --confidential resource is decorative, since an
	// administrator could download the whole database and open it locally.
	if table, ok := authz.MayReadEveryConfidentialTable(c.Request.Context()); !ok {
		respond.Fail(c, respond.CodeForbidden,
			"This archive contains confidential tables ("+table+" among them) and you do not "+
				"hold the permission to read them. A backup still runs and still restores; "+
				"downloading one requires the confidential grant for every such table.")
		return
	}

	if h.svc().Store() == nil {
		respond.Fail(c, respond.CodeStorageUnavailable, "Object storage is not configured")
		return
	}

	var b models.Backup
	if err := h.DB.WithContext(c.Request.Context()).First(&b, "id = ?", c.Param("id")).Error; err != nil {
		respond.Fail(c, respond.CodeNotFound, "Backup not found")
		return
	}
	if b.Status != "READY" || b.StorageKey == "" {
		respond.Fail(c, respond.CodeNotAvailable, "This backup is not available for download")
		return
	}

	// On the backups disk, or on the default store for an archive taken before
	// STORAGE_DISKS named one.
	url, err := h.svc().Locate(c.Request.Context(), b.StorageKey).GetSignedURL(c.Request.Context(), b.StorageKey, downloadURLTTL)
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "Failed to sign download URL")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{"url": url, "expires_in": int(downloadURLTTL.Seconds())},
	})
}

// GetSettings returns the automatic-backup schedule (frequency, time, enabled).
func (h *BackupHandler) GetSettings(c *gin.Context) {
	sc, err := h.svc().GetSchedule()
	if err != nil {
		respond.Fail(c, respond.CodeInternalError, "Failed to load backup schedule")
		return
	}
	// keep travels with the schedule because the admin says "N of 4" and that
	// 4 is backup.KeepBackups. Sending it is the difference between one number
	// and two that have to agree.
	c.JSON(http.StatusOK, gin.H{"data": sc, "meta": gin.H{"keep": backup.KeepBackups}})
}

// The automatic-backup schedule.
type BackupSettingsRequest struct {
	Frequency string ~json:"frequency"~
	Time      string ~json:"time"~
	Enabled   bool   ~json:"enabled"~
}

// UpdateSettings changes the automatic-backup schedule. The scheduler picks up
// the new period on its next tick — no restart needed.

func (h *BackupHandler) UpdateSettings(c *gin.Context) {
	var req BackupSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond.Fail(c, respond.CodeInvalidBody, err.Error())
		return
	}
	sc, err := h.svc().SaveSchedule(req.Frequency, req.Time, req.Enabled)
	if err != nil {
		respond.Fail(c, respond.CodeInvalidSchedule, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": sc, "message": "Backup schedule updated"})
}
`
}

// backupCmdMainGo powers ~grit backup~.
func backupCmdMainGo() string {
	return `package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"{{MODULE}}/internal/backup"
	"{{MODULE}}/internal/config"
	"{{MODULE}}/internal/database"
	"{{MODULE}}/internal/storage"
)

// Backs up every registered model to a ZIP (CSV per table + dump.sql +
// metadata.json). By default it uploads to the storage the API uses, or to the
// "backups" disk when STORAGE_DISKS defines one, and records the row;
// --output writes a local file instead and touches nothing else.
func main() {
	out := flag.String("output", "", "Write the archive to this local path instead of uploading")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	svc := &backup.Service{DB: db}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			log.Fatalf("Failed to create %s: %v", *out, err)
		}
		man, err := svc.ArchiveTo(ctx, f)
		if err != nil {
			f.Close()
			log.Fatalf("Backup failed: %v", err)
		}
		if err := f.Close(); err != nil {
			log.Fatalf("Failed to write %s: %v", *out, err)
		}
		var sizeKB float64
		if fi, err := os.Stat(*out); err == nil {
			sizeKB = float64(fi.Size()) / 1024
		}
		fmt.Printf("Backup written to %s: %d tables, %d rows, %.1f KB\n",
			*out, len(man.Tables), man.TotalRows, sizeKB)
		return
	}

	// The stores the API opens, from the same settings, so the archive lands
	// where the Data & Backup page looks for it: STORAGE_DRIVER=local included,
	// and the backups disk when there is one.
	storage.SetPublicPrefixes(cfg.StoragePublicPrefixes)
	if st, err := storage.Open(cfg.StorageDriver, cfg.Storage, storage.LocalConfig{
		Root:      cfg.Storage.LocalRoot,
		PublicURL: cfg.Storage.PublicURL,
		Secret:    cfg.Storage.URLSecret,
	}); err != nil {
		log.Printf("Default storage unavailable: %v", err)
	} else {
		svc.Storage = st
	}
	for _, named := range cfg.StorageDisks {
		if named.Name != backup.DiskName {
			continue
		}
		st, err := storage.Open(named.Driver, named.Storage, storage.LocalConfig{
			Root:      named.Storage.LocalRoot,
			PublicURL: named.Storage.PublicURL,
			Secret:    named.Storage.URLSecret,
		})
		if err != nil {
			log.Fatalf("The %q storage disk is not available: %v", named.Name, err)
		}
		storage.Disks.Add(named.Name, st)
	}
	store := svc.Store()
	if store == nil {
		log.Fatal("Storage is not configured\n(use --output <file> to write a local archive)")
	}

	rec, err := svc.Generate(ctx, "CLI")
	if err != nil {
		log.Fatalf("Backup failed: %v", err)
	}
	fmt.Printf("Backup %s uploaded to %s: %d tables, %d rows, %.1f KB\n",
		rec.ID, store.Describe(), rec.TableCount, rec.RowCount, float64(rec.SizeBytes)/1024)
}
`
}

// restoreCmdMainGo powers ~grit restore~ — the path you must test before you
// trust any of this.
func restoreCmdMainGo() string {
	return `package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"{{MODULE}}/internal/backup"
	"{{MODULE}}/internal/config"
	"{{MODULE}}/internal/database"
	"{{MODULE}}/internal/models"
)

// Replays a backup archive into the configured database. Runs migrations first
// (the archive carries data, not schema), then executes dump.sql in one
// transaction: every row lands, or none does.
func main() {
	migrate := flag.Bool("migrate", true, "Run migrations before restoring")
	flag.Parse()

	if flag.NArg() < 1 {
		log.Fatal("usage: restore [--migrate=false] <backup.zip>")
	}
	path := flag.Arg(0)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	if *migrate {
		fmt.Println("Running migrations...")
		if err := models.Migrate(db); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
	}

	fmt.Printf("Restoring %s ...\n", path)
	man, err := backup.Restore(db, path)
	if err != nil {
		log.Fatalf("Restore failed: %v", err)
	}

	fmt.Printf("Restored %d tables, %d rows (archive generated %s)\n",
		len(man.Tables), man.TotalRows, man.GeneratedAt.Format(time.RFC3339))
}
`
}
