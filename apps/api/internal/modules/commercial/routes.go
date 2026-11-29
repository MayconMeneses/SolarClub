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
		r.Get("/opportunities/{opportunityId}/timeline", h.getTimeline)
		r.Post("/opportunities/{opportunityId}/activities", h.createActivity)
		r.Get("/opportunities/{opportunityId}/proposals", h.listProposals)
		r.Post("/opportunities/{opportunityId}/proposals", h.createProposal)
		r.Get("/proposals/{proposalId}", h.getProposal)
		r.Post("/proposals/{proposalId}/versions", h.createProposalVersion)
		r.Get("/proposals/{proposalId}/versions/{number}", h.getProposalVersion)
		r.Put("/proposals/{proposalId}/versions/{number}", h.saveProposalDraft)
		r.Post("/proposals/{proposalId}/versions/{number}/send", h.sendProposalVersion)
		r.Post("/proposals/{proposalId}/versions/{number}/accept", h.acceptProposalVersion)
		r.Get("/commercial/owners", h.listAssignableOwners)
		r.Get("/commercial/exceptions", h.listCommercialExceptions)
		r.Get("/opportunities/{opportunityId}/tasks", h.listTasks)
		r.Post("/opportunities/{opportunityId}/tasks", h.createTask)
		r.Post("/opportunities/{opportunityId}/tasks/{taskId}/complete", h.completeTask)
		r.Get("/opportunities/{opportunityId}/documents", h.listOpportunityDocuments)
		r.Post("/opportunities/{opportunityId}/documents/upload-intents", h.createUploadIntent)
		r.Post("/documents/{documentId}/complete", h.completeDocumentUpload)
		r.Post("/documents/{documentId}/download-url", h.createDownloadURL)
		r.Get("/projects/{projectId}/documents", h.listProjectDocuments)
		r.Get("/projects", h.listProjects)
		r.Get("/projects/{projectId}", h.getProject)
		r.Get("/projects/{projectId}/members", h.listProjectMembers)
		r.Post("/projects/{projectId}/members", h.addProjectMember)
		r.Delete("/projects/{projectId}/members/{membershipId}", h.removeProjectMember)
		r.Get("/projects/{projectId}/pendings", h.listProjectPendings)
		r.Post("/projects/{projectId}/pendings", h.createProjectPending)
		r.Patch("/projects/{projectId}/pendings/{pendingId}", h.updateProjectPending)
		r.Get("/projects/{projectId}/facts", h.listProjectFacts)
		r.Post("/projects/{projectId}/facts", h.recordProjectFact)
		r.Get("/project-pendings/overdue", h.listOverdueProjectPendings)
		r.Get("/projects/{projectId}/costs", h.listProjectCosts)
		r.Post("/projects/{projectId}/costs", h.createProjectCost)
		r.Patch("/projects/{projectId}/costs/{costId}", h.updateProjectCost)
	})
}
