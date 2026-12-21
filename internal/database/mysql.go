package database

import (
	"net"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/go-sqlex/sqlex"
	"github.com/rafli024/go-library-api/internal/config"
)

// Open membuka koneksi ke MySQL dan langsung mengeceknya (ping).
func Open(cfg config.Config) (*sqlex.DB, error) {
	// mysql.Config menyusun DSN dengan benar, termasuk kalau password berisi karakter seperti @ atau /.
	dsn := mysql.NewConfig()
	dsn.User = cfg.DBUser
	dsn.Passwd = cfg.DBPassword
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(cfg.DBHost, cfg.DBPort)
	dsn.DBName = cfg.DBName
	dsn.ParseTime = true // kolom DATETIME dibaca sebagai time.Time, bukan []byte

	db, err := sqlex.Connect("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}

	// Saran dokumentasi driver: tutup koneksi lama sebelum MySQL memutusnya sendiri,
	// dan batasi jumlah koneksi supaya MySQL tidak kebanjiran.
	db.SetConnMaxLifetime(3 * time.Minute)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	return db, nil
}
