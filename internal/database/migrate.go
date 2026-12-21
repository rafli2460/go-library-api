package database

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"strconv"
	"strings"

	"github.com/go-sqlex/sqlex"
)

// Migrate menjalankan file .sql yang belum pernah dijalankan, berurutan dari nomor terkecil.
// Nomor migrasi yang sudah jalan dicatat di tabel schema_migrations.
//
// ponytail: tidak ada lock. Kalau nanti backend dijalankan lebih dari satu instance sekaligus,
// bungkus dengan SELECT GET_LOCK('migrate', 60) supaya migrasi tidak jalan dobel.
func Migrate(db *sqlex.DB, files fs.FS) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INT      NOT NULL PRIMARY KEY,
		applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		return err
	}

	var current int
	err = db.Get(&current, "SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1")
	if err != nil && !errors.Is(err, sql.ErrNoRows) { // belum ada baris = belum ada migrasi = versi 0
		return err
	}

	names, err := fs.Glob(files, "*.sql") // hasilnya sudah urut nama: 001_..., 002_..., dst.
	if err != nil {
		return err
	}

	for _, name := range names {
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("nama file %s harus diawali angka, contoh 001_create_books.sql", name)
		}
		if version <= current {
			continue // sudah pernah dijalankan
		}
		if version != current+1 {
			return fmt.Errorf("migrasi %s loncat nomor: versi database %d, seharusnya berikutnya %03d", name, current, current+1)
		}

		query, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}

		// Di MySQL, CREATE/ALTER/DROP TABLE langsung tersimpan permanen dan tidak bisa dibatalkan
		// transaksi. Karena itu aturannya: satu file migrasi = satu perintah SQL.
		if _, err := db.Exec(string(query)); err != nil {
			return fmt.Errorf("migrasi %s gagal: %w", name, err)
		}
		if _, err := db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
			return fmt.Errorf("migrasi %s sudah jalan tapi gagal dicatat: %w", name, err)
		}

		log.Printf("migrasi %s selesai", name)
		current = version
	}
	return nil
}
