// Package contacts — люди, теги, связи и «Вспомнить людей».
package contacts

import (
	"context"
	"database/sql"
	"strings"

	"diary/internal/db"
)

func init() { db.RegisterSoftDelete("contacts") }

// DefaultTags — теги нового пользователя (порядок как в макете).
var DefaultTags = []string{"Друзья", "Школа", "Вуз", "Семья", "Юрист", "Работа"}

// Contact — человек из книги контактов.
type Contact struct {
	ID          int64
	Name        string
	Phone       string
	Description string
	Occupation  string
	HowMet      string
	Birthday    string // MM-DD или пусто
	Note        string
	MemorySkip  bool
	CreatedAt   string
	Tags        []Tag
	Links       []Link
}

// Tag — тег контакта.
type Tag struct {
	ID   int64
	Name string
}

// Link — связь с другим контактом.
type Link struct {
	ID        int64
	OtherID   int64
	OtherName string
	Label     string
}

// Store — SQL-доступ к контактам. Все запросы фильтруются по user_id.
type Store struct{ DB *sql.DB }

// InitUser заводит теги нового пользователя.
func InitUser(ctx context.Context, tx *sql.Tx, uid int64) error {
	for i, n := range DefaultTags {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tags(user_id, name, sort, created_at) VALUES(?, ?, ?, ?)`, uid, n, i, db.Now()); err != nil {
			return err
		}
	}
	return nil
}

const contactCols = `id, name, phone, description, occupation, how_met, COALESCE(birthday, ''), note, memory_skip, created_at`

func scanContact(sc interface{ Scan(...any) error }) (*Contact, error) {
	var c Contact
	err := sc.Scan(&c.ID, &c.Name, &c.Phone, &c.Description, &c.Occupation, &c.HowMet, &c.Birthday, &c.Note, &c.MemorySkip, &c.CreatedAt)
	return &c, err
}

// List — все неудалённые контакты пользователя с тегами, по имени.
func (s *Store) List(ctx context.Context, uid int64) ([]*Contact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE user_id = ? AND deleted_at IS NULL ORDER BY created_at, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Contact
	byID := map[int64]*Contact{}
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
		byID[c.ID] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	trows, err := s.DB.QueryContext(ctx, `SELECT ct.contact_id, t.id, t.name FROM contact_tags ct JOIN tags t ON t.id = ct.tag_id
		WHERE ct.user_id = ? AND t.user_id = ? ORDER BY t.sort, t.id`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var cid int64
		var t Tag
		if err := trows.Scan(&cid, &t.ID, &t.Name); err != nil {
			return nil, err
		}
		if c := byID[cid]; c != nil {
			c.Tags = append(c.Tags, t)
		}
	}
	return out, trows.Err()
}

// Get — контакт с тегами и связями; nil, если нет или удалён.
func (s *Store) Get(ctx context.Context, uid, id int64) (*Contact, error) {
	c, err := scanContact(s.DB.QueryRowContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.name FROM contact_tags ct JOIN tags t ON t.id = ct.tag_id
		WHERE ct.user_id = ? AND ct.contact_id = ? ORDER BY t.sort, t.id`, uid, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			rows.Close()
			return nil, err
		}
		c.Tags = append(c.Tags, t)
	}
	rows.Close()
	lrows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.other_id, o.name, l.label FROM contact_links l JOIN contacts o ON o.id = l.other_id
		WHERE l.user_id = ? AND l.contact_id = ? AND o.deleted_at IS NULL ORDER BY l.id`, uid, id)
	if err != nil {
		return nil, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var l Link
		if err := lrows.Scan(&l.ID, &l.OtherID, &l.OtherName, &l.Label); err != nil {
			return nil, err
		}
		c.Links = append(c.Links, l)
	}
	return c, lrows.Err()
}

// Tags — теги пользователя по порядку.
func (s *Store) Tags(ctx context.Context, uid int64) ([]Tag, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name FROM tags WHERE user_id = ? ORDER BY sort, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Input — данные формы контакта.
type Input struct {
	Name, Phone, Description, Occupation, HowMet, Birthday, Note string
	TagIDs                                                       []int64
	NewTag                                                       string
	// RemoveLinks — id связей, которые нужно удалить; NewLinkTo/NewLinkLabel — новая связь.
	RemoveLinks  []int64
	NewLinkTo    int64
	NewLinkLabel string
}

// Save создаёт (id == 0) или обновляет контакт. Возвращает id.
func (s *Store) Save(ctx context.Context, uid, id int64, in Input) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var bday any
	if in.Birthday != "" {
		bday = in.Birthday
	}
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO contacts(user_id, name, phone, description, occupation, how_met, birthday, note, created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			uid, in.Name, in.Phone, in.Description, in.Occupation, in.HowMet, bday, in.Note, db.Now())
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE contacts SET name=?, phone=?, description=?, occupation=?, how_met=?, birthday=?, note=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
			in.Name, in.Phone, in.Description, in.Occupation, in.HowMet, bday, in.Note, id, uid)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return 0, sql.ErrNoRows
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM contact_tags WHERE contact_id = ? AND user_id = ?`, id, uid); err != nil {
			return 0, err
		}
	}
	tagIDs := append([]int64{}, in.TagIDs...)
	if nt := strings.TrimSpace(in.NewTag); nt != "" {
		var tid int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE user_id = ? AND name = ?`, uid, nt).Scan(&tid)
		if err == sql.ErrNoRows {
			res, err := tx.ExecContext(ctx, `INSERT INTO tags(user_id, name, sort, created_at) VALUES(?, ?, (SELECT COALESCE(MAX(sort),0)+1 FROM tags WHERE user_id = ?), ?)`, uid, nt, uid, db.Now())
			if err != nil {
				return 0, err
			}
			tid, _ = res.LastInsertId()
		} else if err != nil {
			return 0, err
		}
		tagIDs = append(tagIDs, tid)
	}
	for _, tid := range tagIDs {
		// Тег должен принадлежать этому же пользователю.
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO contact_tags(user_id, contact_id, tag_id, created_at)
			SELECT ?, ?, id, ? FROM tags WHERE id = ? AND user_id = ?`, uid, id, db.Now(), tid, uid); err != nil {
			return 0, err
		}
	}
	for _, lid := range in.RemoveLinks {
		if _, err := tx.ExecContext(ctx, `DELETE FROM contact_links WHERE id = ? AND user_id = ? AND contact_id = ?`, lid, uid, id); err != nil {
			return 0, err
		}
	}
	if in.NewLinkTo != 0 && in.NewLinkTo != id {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_links(user_id, contact_id, other_id, label, created_at)
			SELECT ?, ?, id, ?, ? FROM contacts WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, uid, id, strings.TrimSpace(in.NewLinkLabel), db.Now(), in.NewLinkTo, uid); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// SetDescription сохраняет «Кто это» (из «Вспомнить людей»).
func (s *Store) SetDescription(ctx context.Context, uid, id int64, text string) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE contacts SET description = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, text, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SetMemorySkip — «В архив»: больше не показывать в «Вспомнить людей» (true) или вернуть (false).
func (s *Store) SetMemorySkip(ctx context.Context, uid, id int64, skip bool) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE contacts SET memory_skip = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, skip, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// Delete — мягкое удаление.
func (s *Store) Delete(ctx context.Context, uid, id int64) (bool, error) {
	return db.SoftDelete(ctx, s.DB, "contacts", uid, id)
}

// Restore — отмена удаления.
func (s *Store) Restore(ctx context.Context, uid, id int64) (bool, error) {
	return db.Restore(ctx, s.DB, "contacts", uid, id)
}

// Names — id → имя всех контактов пользователя (для выбора в формах).
func (s *Store) Names(ctx context.Context, uid int64) ([]Contact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name FROM contacts WHERE user_id = ? AND deleted_at IS NULL ORDER BY name COLLATE NOCASE, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreatedBetween — контакты, добавленные в интервале дат [from, to) (created_at в UTC RFC3339).
func (s *Store) CreatedBetween(ctx context.Context, uid int64, fromUTC, toUTC string) ([]*Contact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE user_id = ? AND deleted_at IS NULL AND created_at >= ? AND created_at < ? ORDER BY created_at`, uid, fromUTC, toUTC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Contact
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
