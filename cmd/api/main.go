package main

import (
	"log"

	"github.com/waterregen/backend/internal/env"
	"github.com/waterregen/backend/internal/store"
	"github.com/waterregen/backend/internal/db"
	_ "github.com/lib/pq"
)

func main() {


	// fmt.Println("=== Active Environment Variables ===")
	
	// // Loop through and print every variable injected into this process
	// for _, env := range os.Environ() {
	// 	fmt.Println(env)
	// }
	
	// fmt.Println("====================================")


	cfg := config{
		addr: ":" + env.GetString("PORT", "8080"),	
		db: dbConfig{
			addr: env.GetString("DB_ADDR", ""),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 30),
			maxIdleTime: env.GetString("DB_MAX_IDLE_TIME", "15m"),
		},
	}




	if cfg.db.addr == "" {
		log.Fatal("Database connection string is required")
	}




	db, err := db.NewDB(cfg.db.addr, cfg.db.maxOpenConns, cfg.db.maxIdleConns, cfg.db.maxIdleTime)
	if err != nil {
		log.Fatalf("Error connecting to database: %v", err)
	}
	defer db.Close()
	log.Println("Successfully connected to database")





	store := store.NewStorage(db) 
	

	app := &application{
		config: cfg,
		store: store,
	}

	mux := app.mount()

	log.Fatal(app.run(mux))	

}