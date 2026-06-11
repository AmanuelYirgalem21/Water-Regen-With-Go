package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"
	"github.com/waterregen/backend/docs"
	"github.com/waterregen/backend/internal/auth"
	"github.com/waterregen/backend/internal/sms"
	"github.com/waterregen/backend/internal/store"
)

type application struct {
	config        config
	store         store.Storage
	logger        *zap.SugaredLogger
	authenticator auth.Authenticator
	sms           sms.Client
}

type config struct {
	addr       string
	db         dbConfig
	env        string
	version    string
	apiURL     string
	auth       authConfig
	sms        smsConfig
	resetToken resetTokenConfig
	oauth      oauthConfig
}

type oauthConfig struct {
	apple   appleoauthConfig
	google  googleoauthConfig
	netflix netflixoauthConfig
}

type googleoauthConfig struct {
	clientID     string
	clientSecret string
	redirectURL  string
}

type appleoauthConfig struct {
	clientID    string
	keyID       string
	teamID      string
	privateKey  string
	redirectURL string
}

type netflixoauthConfig struct {
	clientID     string
	clientSecret string
	redirectURL  string
}

type resetTokenConfig struct {
	exp time.Duration
}

type smsConfig struct {
	token      string
	identifier string
	exp        time.Duration
}

type authConfig struct {
	jwtToken     jwtTokenConfig
	refreshToken refreshTokenConfig
}

type refreshTokenConfig struct {
	extendBy time.Duration
	exp      time.Duration
}

type jwtTokenConfig struct {
	secret string
	exp    time.Duration
}

type dbConfig struct {
	addr         string
	maxOpenConns int
	maxIdleConns int
	maxIdleTime  string
}

func (app *application) mount() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)

	r.Use(middleware.Timeout(60 * time.Second))

	r.Route("/v1", func(r chi.Router) {

		docsURL := fmt.Sprintf("%s/swagger/doc.json", app.config.addr)
		r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL(docsURL)))

		r.Route("/auth", func(r chi.Router) {
			r.Post("/send-code/{codeType}", app.sendCodeHandler)
			r.Post("/verify-code/{codeType}", app.verifyCodeHandler)
			r.Post("/complete-profile", app.completeProfileHandler)
			r.Post("/refresh", app.refreshTokenHandler)
			r.Post("/login", app.loginHandler)
			r.Post("/reset-password", app.resetPasswordHandler)
			// r.Get("/google/login", app.googleLoginHandler)
			// r.Get("/google/callback", app.googleCallbackHandler)
			r.Post("/google/login", app.verifyGoogleAuthHandler)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("admin"))

			r.Get("/users", app.getCompletedUsersHandler)
			r.Get("/tanks/{userId}", app.getAdminUserTanksHandler)
			r.Get("/conditions/{tankId}", app.getAdminTankConditionsHandler)
		})

		r.Route("/users", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("normal_user"))

			r.Post("/change-phone/request", app.requestPhoneChangeHandler)
			r.Post("/change-phone/verify", app.verifyPhoneChangeHandler)
			r.Post("/change-password/request", app.requestPasswordChangeCodeHandler)
			r.Post("/change-password/confirm", app.confirmPasswordChangeHandler)
			r.Delete("/", app.deleteAccountDirectHandler)

			r.Post("/oauth/link", app.linkGoogleOAuthHandler)
			r.Post("/oauth/unlink", app.unlinkGoogleOAuthHandler)
		})

		// 1. ISOLATED ROUTE GROUP FOR TANKS RESOURCE PERIMETER
		r.Route("/tanks", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("normal_user"))
			r.Post("/", app.createTankHandler)
			r.Delete("/{id}", app.deleteTankHandler)
			r.Get("/", app.getAllUserTanksHandler)
			r.Get("/{id}", app.getTankByIdHandler)
			r.Patch("/{id}", app.updateTankHandler)
			r.Post("/aquaculture-overview/{tankId}", app.getAquacultureOverviewHandler)
		})

		r.Route("/husbandry", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("normal_user"))
			r.Post("/{id}", app.addHusbandryRecordHandler)
		})

		r.Route("/estimated-harvests", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("normal_user"))

			r.Post("/{tankId}", app.createEstimatedHarvestHandler)
			r.Post("/{tankId}/summary", app.getHarvestDataHandler)
		})

		r.Route("/conditions", func(r chi.Router) {
			r.Use(app.AuthTokenMiddleware)
			r.Use(app.RequireRole("normal_user"))
			r.Post("/{feedoralert}", app.createFeedOrAlertHandler)
			r.Delete("/{type}/{conditionId}", app.deleteConditionHandler)
			r.Post("/recurring", app.createRecurringConditionHandler)
			r.Post("/feed-increase", app.createFeedIncreaseConditionHandler)

		})

	})
	return r
}

func (app *application) run(mux http.Handler) error {
	//docs
	docs.SwaggerInfo.Version = app.config.version
	docs.SwaggerInfo.Host = app.config.apiURL
	docs.SwaggerInfo.BasePath = "/v1"

	srv := &http.Server{
		Addr:         app.config.addr,
		Handler:      mux,
		WriteTimeout: time.Second * 30,
		ReadTimeout:  time.Second * 10,
		IdleTimeout:  time.Minute,
	}

	log.Printf("Starting API server on %s", app.config.addr)

	return srv.ListenAndServe()
}
