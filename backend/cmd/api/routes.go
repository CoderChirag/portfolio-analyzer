package api

import (
	httpauthmiddleware "coderchirag/folio-tracker/lib/api/http/middlewares/auth"
	httprequestidmiddlware "coderchirag/folio-tracker/lib/api/http/middlewares/requestid"
	httpresponsewriter "coderchirag/folio-tracker/lib/api/http/middlewares/responsewriter"
	httpresponse "coderchirag/folio-tracker/lib/api/http/response"
	"coderchirag/folio-tracker/lib/apperr"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func registerRoutes(r *chi.Mux, svc *svcStore, handlers handlerStore) {
	Auth := httpauthmiddleware.Auth(svc.Accounts)

	r.Use(
		httprequestidmiddlware.RequestID,
		middleware.Logger,
		httpresponsewriter.ResponseWriter,
		middleware.Recoverer,
	)

	// Accounts
	r.Post("/signup", handlers.Accounts.SignUp)
	r.With(Auth).Route("/users", func(r chi.Router) {
		// Get User By Email.
		r.Get("/", handlers.Accounts.GetUser)

		// Get User By ID.
		r.Get("/{id}", handlers.Accounts.GetUserByID)

	})

	// Uploads
	r.With(Auth).Route("/import", func(r chi.Router) {
		r.Post("/stocks/transactions", handlers.Uploads.ImportStockTransactions)
		r.Get("/status", handlers.Uploads.ImportStatus)
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpresponse.JSONError(w, r, apperr.ErrNotFound)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpresponse.JSONError(w, r, httpresponse.ErrMethodNotAllowed)
	})
}
