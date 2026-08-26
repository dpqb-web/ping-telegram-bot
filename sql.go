package main

import (
	"database/sql"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
)

const schema string = `
CREATE TABLE IF NOT EXISTS sessions (
	ID			BIGINT PRIMARY KEY,
	time_created	TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS hosts (
	ID			INTEGER PRIMARY KEY AUTOINCREMENT,
	addr			TEXT,
	name			TEXT,
	type			TEXT,
	working		BOOL DEFAULT TRUE,
	time_created	TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
`

var db *sql.DB
var dbPath = "db.sqlite"

// sessions

type Session struct {
	ID          int64  `json:"ID"`
	TimeCreated string `json:"time_created"`
}

func getSession() ([]Session, error) {
	rows, err := db.Query("SELECT ID, time_created FROM sessions ORDER BY time_created")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Session{}
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.TimeCreated); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func addSession(ID int64) error {
	_, err := db.Exec("INSERT OR IGNORE INTO sessions (ID) VALUES (?)", ID)
	return err
}

func delSession(ID int64) error {
	_, err := db.Exec("DELETE FROM sessions WHERE ID=?", ID)
	return err
}

// hosts

type Host struct {
	ID          int64  `json:"ID"`
	Addr        string `json:"addr"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Working     bool   `json:"working"`
	TimeCreated string `json:"time_created"`
}

func getHosts() ([]Host, error) {
	rows, err := db.Query("SELECT ID, addr, name, type, working, time_created FROM hosts ORDER BY time_created")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Host{}
	for rows.Next() {
		var h Host
		if err := rows.Scan(&h.ID, &h.Addr, &h.Name, &h.Type, &h.Working, &h.TimeCreated); err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	return list, rows.Err()
}

func getHostsByWorking(working bool) ([]Host, error) {
	rows, err := db.Query("SELECT ID, addr, name, type, working, time_created FROM hosts WHERE working=? ORDER BY time_created", working)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Host{}
	for rows.Next() {
		var h Host
		if err := rows.Scan(&h.ID, &h.Addr, &h.Name, &h.Type, &h.Working, &h.TimeCreated); err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	return list, rows.Err()
}

func getHostByName(name string) (*Host, error) {
	var h Host
	err := db.QueryRow("SELECT ID, addr, name, type, working, time_created FROM hosts WHERE name=?", name).
		Scan(&h.ID, &h.Addr, &h.Name, &h.Type, &h.Working, &h.TimeCreated)
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func addHost(addr, name, typ string) (int64, error) {
	res, err := db.Exec("INSERT INTO hosts (addr, name, type) VALUES (?,?,?)", addr, name, typ)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func delHostByName(name string) (int64, error) {
	res, err := db.Exec("DELETE FROM hosts WHERE name=?", name)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func setHostWorking(id int64, working bool) error {
	_, err := db.Exec("UPDATE hosts SET working=? WHERE ID=?", working, id)
	return err
}

// init

func sqlInit() error {
	var err error
	db, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}

	if _, err := db.Exec(schema); err != nil {
		return err
	}

	return migrate()
}

// migrate rebuilds tables that predate the current schema (e.g. the old
// "IP" column layout) so CREATE TABLE IF NOT EXISTS above stays consistent.
func migrate() error {
	rows, err := db.Query("PRAGMA table_info(hosts)")
	if err != nil {
		return err
	}
	defer rows.Close()

	hasAddr := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "addr" {
			hasAddr = true
		}
	}
	if hasAddr {
		return rows.Err()
	}

	if _, err := db.Exec("DROP TABLE IF EXISTS sessions"); err != nil {
		return err
	}
	if _, err := db.Exec("DROP TABLE IF EXISTS hosts"); err != nil {
		return err
	}
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	fmt.Println("[SQL] existing tables did not match the schema, rebuilt them")
	return nil
}

func sqlClose() {
	if db != nil {
		db.Close()
	}
}
