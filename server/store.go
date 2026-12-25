package main

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是 SQLite 里的玩家数据：谁、哪天扫了什么、拥有哪些干员。
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS players (
	id         INTEGER PRIMARY KEY,   -- Telegram 用户 ID
	name       TEXT NOT NULL,
	created_at TEXT NOT NULL,
	bonus      INTEGER NOT NULL DEFAULT 0   -- 赠送的次数，每天的次数用完后才扣，不过期
);

-- 每次扫描记一条，没扫到干员时 operator_id 为空
CREATE TABLE IF NOT EXISTS scans (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	player_id   INTEGER NOT NULL,
	day         TEXT NOT NULL,        -- 例如 2026-12-25，用来算每日次数
	words       TEXT NOT NULL,        -- 命中的触发词，逗号分隔
	operator_id TEXT NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS scans_player_day ON scans (player_id, day);

-- 图鉴：玩家拥有的干员，第一次获得时的触发词和照片
CREATE TABLE IF NOT EXISTS owned (
	player_id   INTEGER NOT NULL,
	operator_id TEXT NOT NULL,
	count       INTEGER NOT NULL,
	first_word  TEXT NOT NULL,
	photo       TEXT NOT NULL,        -- 照片文件名，在 photo_dir 下面
	first_at    TEXT NOT NULL,
	PRIMARY KEY (player_id, operator_id)
);
`

func openStore(path string) (*Store, error) {
	// gift 命令会在服务运行时另开一个进程写库，碰上对方正在写就等一会儿，不要直接报错
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// SQLite 同一时间只能有一个写入，限制成一个连接最省心
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := addBonusColumn(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// addBonusColumn 给老数据库补上 players.bonus 这一列，已经有了就什么都不做。
func addBonusColumn(db *sql.DB) error {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('players') WHERE name = 'bonus'`).Scan(&count)
	if err != nil || count > 0 {
		return err
	}
	_, err = db.Exec(`ALTER TABLE players ADD COLUMN bonus INTEGER NOT NULL DEFAULT 0`)
	return err
}

func (s *Store) Close() error {
	return s.db.Close()
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// SavePlayer 记下玩家，已经有了就更新名字。
func (s *Store) SavePlayer(p *Player) error {
	_, err := s.db.Exec(`
		INSERT INTO players (id, name, created_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name`,
		p.ID, p.Name, now())
	return err
}

// HitsOn 返回玩家在某一天获得了几次干员。
func (s *Store) HitsOn(playerID int64, day string) (int, error) {
	var count int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM scans
		WHERE player_id = ? AND day = ? AND operator_id != ''`,
		playerID, day).Scan(&count)
	return count, err
}

// Bonus 返回玩家还有几次赠送的次数。
func (s *Store) Bonus(playerID int64) (int, error) {
	var bonus int
	err := s.db.QueryRow(`SELECT bonus FROM players WHERE id = ?`, playerID).Scan(&bonus)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return bonus, err
}

// UseBonus 扣掉一次赠送的次数。
func (s *Store) UseBonus(playerID int64) error {
	_, err := s.db.Exec(`UPDATE players SET bonus = bonus - 1 WHERE id = ? AND bonus > 0`, playerID)
	return err
}

// Gift 给一个玩家加赠送次数，返回加完之后的数量。amount 可以是负数，最少扣到 0。
func (s *Store) Gift(playerID int64, amount int) (int, error) {
	result, err := s.db.Exec(`UPDATE players SET bonus = MAX(bonus + ?, 0) WHERE id = ?`, amount, playerID)
	if err != nil {
		return 0, err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return 0, errors.New("没有这个玩家，对方要先打开过一次小程序")
	}
	return s.Bonus(playerID)
}

// GiftAll 给所有已经玩过的玩家加赠送次数，返回玩家人数。
func (s *Store) GiftAll(amount int) (int, error) {
	result, err := s.db.Exec(`UPDATE players SET bonus = MAX(bonus + ?, 0)`, amount)
	if err != nil {
		return 0, err
	}
	changed, err := result.RowsAffected()
	return int(changed), err
}

// PlayerInfo 是 gift list 里的一行。
type PlayerInfo struct {
	ID    int64
	Name  string
	Bonus int
	Owned int // 图鉴里有几个干员
}

// Players 列出全部玩家。
func (s *Store) Players() ([]PlayerInfo, error) {
	rows, err := s.db.Query(`
		SELECT id, name, bonus, (SELECT COUNT(*) FROM owned WHERE player_id = players.id)
		FROM players ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []PlayerInfo
	for rows.Next() {
		var p PlayerInfo
		if err := rows.Scan(&p.ID, &p.Name, &p.Bonus, &p.Owned); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// AddScan 记一次扫描。没扫到干员时 operatorID 传空字符串。
func (s *Store) AddScan(playerID int64, day string, words []string, operatorID string) error {
	_, err := s.db.Exec(`
		INSERT INTO scans (player_id, day, words, operator_id, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		playerID, day, strings.Join(words, ","), operatorID, now())
	return err
}

// Has 返回玩家是否已经拥有这个干员。
func (s *Store) Has(playerID int64, operatorID string) (bool, error) {
	var count int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM owned WHERE player_id = ? AND operator_id = ?`,
		playerID, operatorID).Scan(&count)
	return count > 0, err
}

// AddOwned 给玩家加一个干员。
// 第一次获得时记下触发词和照片；已经有了就只把数量加一，word 和 photo 不会被用到。
func (s *Store) AddOwned(playerID int64, operatorID, word, photo string) error {
	_, err := s.db.Exec(`
		INSERT INTO owned (player_id, operator_id, count, first_word, photo, first_at)
		VALUES (?, ?, 1, ?, ?, ?)
		ON CONFLICT (player_id, operator_id) DO UPDATE SET count = count + 1`,
		playerID, operatorID, word, photo, now())
	return err
}

// Owned 是图鉴里的一条。
type Owned struct {
	Count     int    `json:"count"`
	FirstWord string `json:"first_word"`
	Photo     string `json:"photo"`
	FirstAt   string `json:"first_at"`
}

// OwnedBy 返回玩家拥有的全部干员，以干员 ID 为键。
func (s *Store) OwnedBy(playerID int64) (map[string]*Owned, error) {
	rows, err := s.db.Query(`
		SELECT operator_id, count, first_word, photo, first_at
		FROM owned WHERE player_id = ?`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	owned := map[string]*Owned{}
	for rows.Next() {
		var id string
		o := &Owned{}
		if err := rows.Scan(&id, &o.Count, &o.FirstWord, &o.Photo, &o.FirstAt); err != nil {
			return nil, err
		}
		owned[id] = o
	}
	return owned, rows.Err()
}
