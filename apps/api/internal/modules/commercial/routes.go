package commercial

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Mount registra as rotas comerciais sob /api/v1, todas exigindo sessão.
func (h *Handlers) Mount(r chi.Router, requireSession func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireSession)
		r.Get("/customers", h.listCustomers)
		r.Post("/customers", h.createCustomer)
		r.Get("/customers/{customerId}", h.getCustomer)
		r.Patch("/customers/{customerId}", h.updateCustomer)
		r.Get("/customers/{customerId}/contacts", h.listContacts)
		r.Post("/customers/{customerId}/contacts", h.createContact)
		r.Get("/opportunities", h.listOpportunities)
		r.Post("/opportunities", h.createOpportunity)
		r.Get("/opportunities/{opportunityId}", h.getOpportunity)
		r.Patch("/opportunities/{opportunityId}", h.updateOpportunity)
		r.Get("/opportunities/{opportunityId}/activities", h.listActivities)
		r.Post("/opportunities/{opportunityId}/activities", h.createActivity)
	})
}
