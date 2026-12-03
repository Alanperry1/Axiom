package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"axiom/internal/config"
	"axiom/internal/detection"
	_ "github.com/mattn/go-sqlite3"
)

type Store struct{ db *sql.DB }

type Event struct {
	ID       int64   `json:"id"`
	Time     int64   `json:"time"`
	IP       string  `json:"ip"`
	Method   string  `json:"method"`
	Path     string  `json:"path"`
	Status   int     `json:"status"`
	Action   string  `json:"action"`
	Threat   string  `json:"threat"`
	Severity string  `json:"severity"`
	Latency  float64 `json:"latency_ms"`
}

type Block struct {
	IP      string `json:"ip"`
	Reason  string `json:"reason"`
	Created int64  `json:"created_at"`
	Expires int64  `json:"expires_at"`
}

type Bucket struct {
	Time    int64   `json:"time"`
	Total   int     `json:"total"`
	Blocked int     `json:"blocked"`
	Threats int     `json:"threats"`
	Latency float64 `json:"latency_ms"`
}

type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Stats struct {
	Bucket
	Series    []Bucket `json:"series"`
	Breakdown []Count  `json:"breakdown"`
}

func Open(path string, defaults config.Settings, rules []config.Rule) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	// A single writer serializes threshold decisions and rule/settings changes.
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err = s.initialize(defaults, rules); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) initialize(defaults config.Settings, rules []config.Rule) error {
	_, err := s.db.Exec(`PRAGMA busy_timeout=5000;
	PRAGMA journal_mode=WAL;
	CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS rules(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, severity TEXT NOT NULL, pattern TEXT NOT NULL, enabled INTEGER NOT NULL);
	CREATE TABLE IF NOT EXISTS requests(id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, ip TEXT NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL, status INTEGER NOT NULL, action TEXT NOT NULL, threat TEXT NOT NULL, severity TEXT NOT NULL, latency REAL NOT NULL);
	CREATE INDEX IF NOT EXISTS requests_ts ON requests(ts);
	CREATE INDEX IF NOT EXISTS incidents_id ON requests(id) WHERE threat!='';
	CREATE TABLE IF NOT EXISTS blocks(ip TEXT PRIMARY KEY, reason TEXT NOT NULL, created INTEGER NOT NULL, expires INTEGER NOT NULL);
	CREATE TABLE IF NOT EXISTS strikes(ip TEXT NOT NULL, ts INTEGER NOT NULL);
	CREATE INDEX IF NOT EXISTS strikes_ip_time ON strikes(ip,ts);
	CREATE INDEX IF NOT EXISTS strikes_ts ON strikes(ts);`)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow("SELECT count(*) FROM settings").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if err = defaults.Validate(); err != nil {
			return err
		}
		if _, err = detection.Compile(rules); err != nil {
			return err
		}
		value, err := json.Marshal(defaults)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO settings VALUES(1,?)", string(value)); err != nil {
			return err
		}
		for _, r := range rules {
			if _, err = tx.Exec(insertRule, r.Name, r.Severity, r.Pattern, r.Enabled); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) Settings() (config.Settings, error) {
	var out config.Settings
	var v string
	if err := s.db.QueryRow("SELECT value FROM settings WHERE id=1").Scan(&v); err != nil {
		return out, err
	}
	err := json.Unmarshal([]byte(v), &out)
	return out, err
}

func (s *Store) SaveSettings(v config.Settings) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE settings SET value=? WHERE id=1", string(data))
	return err
}

const insertRule = "INSERT INTO rules(name,severity,pattern,enabled) VALUES(?,?,?,?)"

func (s *Store) Rules() ([]config.Rule, error) {
	rows, err := s.db.Query("SELECT id,name,severity,pattern,enabled FROM rules ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []config.Rule{}
	for rows.Next() {
		var r config.Rule
		if err = rows.Scan(&r.ID, &r.Name, &r.Severity, &r.Pattern, &r.Enabled); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func affected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) SaveRule(r config.Rule) (int64, error) {
	if r.ID == 0 {
		res, err := s.db.Exec(insertRule, r.Name, r.Severity, r.Pattern, r.Enabled)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	err := affected(s.db.Exec("UPDATE rules SET name=?,severity=?,pattern=?,enabled=? WHERE id=?", r.Name, r.Severity, r.Pattern, r.Enabled, r.ID))
	return r.ID, err
}

func (s *Store) DeleteRule(id int64) error {
	return affected(s.db.Exec("DELETE FROM rules WHERE id=?", id))
}

func (s *Store) IsBlocked(ip string, now int64) (bool, error) {
	var present bool
	err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM blocks WHERE ip=? AND (expires=0 OR expires>?))", ip, now).Scan(&present)
	return present, err
}

func (s *Store) Blocks(now int64) ([]Block, error) {
	rows, err := s.db.Query("SELECT ip,reason,created,expires FROM blocks WHERE expires=0 OR expires>? ORDER BY created DESC,ip", now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Block{}
	for rows.Next() {
		var b Block
		if err = rows.Scan(&b.IP, &b.Reason, &b.Created, &b.Expires); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Block(b Block) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO blocks(ip,reason,created,expires) VALUES(?,?,?,?)", b.IP, b.Reason, b.Created, b.Expires)
	return err
}

func (s *Store) Unblock(ip string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = affected(tx.Exec("DELETE FROM blocks WHERE ip=?", ip)); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM strikes WHERE ip=?", ip); err != nil {
		return err
	}
	return tx.Commit()
}

// Record commits the audit row and any automatic block together.
func (s *Store) Record(e *Event, c config.Settings) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("INSERT INTO requests(ts,ip,method,path,status,action,threat,severity,latency) VALUES(?,?,?,?,?,?,?,?,?)", e.Time, e.IP, e.Method, e.Path, e.Status, e.Action, e.Threat, e.Severity, e.Latency)
	if err != nil {
		return err
	}
	if e.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if e.Threat != "" || e.Action == "rate_limited" {
		cutoff := e.Time - int64(c.Window)*1000
		if _, err = tx.Exec("DELETE FROM strikes WHERE ts<?", cutoff); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO strikes VALUES(?,?)", e.IP, e.Time); err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM strikes WHERE ip=? AND ts>=?", e.IP, cutoff).Scan(&count); err != nil {
			return err
		}
		if count >= c.Threshold {
			if _, err = tx.Exec(`INSERT INTO blocks VALUES(?,?,?,?) ON CONFLICT(ip) DO UPDATE SET reason=excluded.reason,created=excluded.created,expires=excluded.expires WHERE blocks.expires!=0 AND blocks.expires<=excluded.created`, e.IP, "Automatic threshold", e.Time, e.Time+int64(c.Block)*1000); err != nil {
				return err
			}
			if _, err = tx.Exec("DELETE FROM strikes WHERE ip=?", e.IP); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) Events(incidents bool, limit int, before int64) ([]Event, error) {
	q := "SELECT id,ts,ip,method,path,status,action,threat,severity,latency FROM requests WHERE 1=1"
	args := []any{}
	if incidents {
		q += " AND threat!=''"
	}
	if before > 0 {
		q += " AND id<?"
		args = append(args, before)
	}
	rows, err := s.db.Query(q+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err = rows.Scan(&e.ID, &e.Time, &e.IP, &e.Method, &e.Path, &e.Status, &e.Action, &e.Threat, &e.Severity, &e.Latency); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) Stats(now time.Time, span time.Duration) (Stats, error) {
	const bins = 48
	out := Stats{Series: make([]Bucket, bins), Breakdown: []Count{}}
	start := now.Add(-span).UnixMilli()
	width := span.Milliseconds() / bins
	if width <= 0 {
		return out, errors.New("invalid time range")
	}
	for i := range out.Series {
		out.Series[i].Time = start + int64(i)*width
	}
	out.Time = now.UnixMilli()
	tx, err := s.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT min(47,(ts-?)/?),count(*),sum(action IN ('blocked','rate_limited','rejected')),sum(threat!=''),sum(latency) FROM requests WHERE ts BETWEEN ? AND ? GROUP BY 1`, start, width, start, out.Time)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var i int
		var b Bucket
		var sum float64
		if err = rows.Scan(&i, &b.Total, &b.Blocked, &b.Threats, &sum); err != nil {
			rows.Close()
			return out, err
		}
		b.Time = out.Series[i].Time
		b.Latency = sum / float64(b.Total)
		out.Series[i] = b
		out.Total += b.Total
		out.Blocked += b.Blocked
		out.Threats += b.Threats
		out.Latency += sum
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	if out.Total > 0 {
		out.Latency /= float64(out.Total)
	}
	rows, err = tx.Query("SELECT threat,count(*) FROM requests WHERE ts BETWEEN ? AND ? AND threat!='' GROUP BY threat ORDER BY count(*) DESC,threat", start, out.Time)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Count
		if err = rows.Scan(&c.Name, &c.Count); err != nil {
			return out, err
		}
		out.Breakdown = append(out.Breakdown, c)
	}
	return out, rows.Err()
}
