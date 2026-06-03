package main

import (
	"log"
	"time"

	"go.uber.org/zap"

	_ "github.com/lib/pq"
	"github.com/waterregen/backend/internal/auth"
	"github.com/waterregen/backend/internal/db"
	"github.com/waterregen/backend/internal/env"
	"github.com/waterregen/backend/internal/sms"
	"github.com/waterregen/backend/internal/store"
)

//	@title			Water Regen API
//	@description	This is a sample server celler server.
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	API Support
//	@contact.url	http://www.swagger.io/support
//	@contact.email	support@swagger.io

//	@license.name	Apache 2.0
//	@license.url	http://www.apache.org/licenses/LICENSE-2.0.html

//	@BasePath	/v1

//	@securityDefinitions.apikey	ApiKeyAuth
//	@in							header
//	@name						Authorization
//	@description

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
			addr:         env.GetString("DB_ADDR", ""),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 30),
			maxIdleTime:  env.GetString("DB_MAX_IDLE_TIME", "15m"),
		},
		env:     env.GetString("ENV", "development"),
		version: env.GetString("VERSION", "1.0.0"),
		apiURL:  env.GetString("API_URL", "http://localhost:8080"),
		auth: authConfig{
			jwtToken: jwtTokenConfig{
				secret: env.GetString("JWT_SECRET", ""),
				exp:    env.GetDuration("JWT_EXP", time.Hour*24),
			},
			refreshToken: refreshTokenConfig{
				exp:      env.GetDuration("REFRESH_TOKEN_EXP", time.Hour*24*7),
				extendBy: env.GetDuration("EXTEND_REFRESH_TOKEN_BY", time.Hour*24),
			},
		},
		oauth: oauthConfig{
			google: googleoauthConfig{
				clientID:     env.GetString("GOOGLE_CLIENT_ID", ""),
				clientSecret: env.GetString("GOOGLE_CLIENT_SECRET", ""),
				redirectURL:  env.GetString("GOOGLE_REDIRECT_URL", ""),
			},
		},
		sms: smsConfig{
			token:      env.GetString("AFROMESSAGE_TOKEN", ""),
			identifier: env.GetString("AFROMESSAGE_IDENTIFIER", ""),
			exp:        env.GetDuration("SMS_CODE_EXP", time.Minute*5),
		},
		resetToken: resetTokenConfig{
			exp: env.GetDuration("RESET_TOKEN_EXP", time.Minute*10),
		},
	}

	// Logger
	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	logger.Infow("Active Environment", "env", cfg.env)
	logger.Infow("ADDR", "addr", cfg.addr)
	logger.Infow("API URL", "apiURL", cfg.apiURL)
	logger.Infow("Version", "version", cfg.version)
	logger.Infow("Database Address", "dbAddr", cfg.db.addr)
	logger.Infow("Max Open Connections", "maxOpenConns", cfg.db.maxOpenConns)
	logger.Infow("Max Idle Connections", "maxIdleConns", cfg.db.maxIdleConns)
	logger.Infow("Max Idle Time", "maxIdleTime", cfg.db.maxIdleTime)

	if cfg.db.addr == "" {
		logger.Fatal("Database connection string is required")
	}

	db, err := db.NewDB(cfg.db.addr, cfg.db.maxOpenConns, cfg.db.maxIdleConns, cfg.db.maxIdleTime)
	if err != nil {
		logger.Fatalf("Error connecting to database: %v", err)
	}
	defer db.Close()
	logger.Info("Successfully connected to database")

	// Instantiate client engine
	smsClient, err := sms.NewAfroMessageClient(cfg.sms.token, cfg.sms.identifier)
	if err != nil {
		logger.Fatalw("failed initializing third-party sms gateway core routing channels", "error", err)
	}

	// Authenticator
	jwtAuthenticator := auth.NewJWTAuthenticator(
		cfg.auth.jwtToken.secret,
		cfg.auth.jwtToken.exp,
	)

	store := store.NewStorage(db)

	app := &application{
		config:        cfg,
		store:         store,
		logger:        logger,
		authenticator: jwtAuthenticator,
		sms:           smsClient,
	}

	mux := app.mount()

	log.Fatal(app.run(mux))

}
