package database

import (
	"fmt"
	"log"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

var DB *sqlx.DB

func Connect(dsn string) {
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		log.Fatal("could not connect to database:", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)

	DB = db
	fmt.Println("Database connected successfully")
}