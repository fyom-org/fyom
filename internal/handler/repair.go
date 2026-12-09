package handler

import (
	"encoding/json"
	"net/http"

	"github.com/fyom/fyom/internal/repository"
	"github.com/fyom/fyom/internal/service"
	"github.com/fyom/fyom/pkg/errors"
	"github.com/fyom/fyom/pkg/response"
)

// RepairHandler handles POST /api/v1/admin/repair (admin-only route,
// registered under the RequireAdmin admin group in server.go).
type RepairHandler struct {
	repairService *service.RepairService
}

// NewRepairHandler creates a new RepairHandler.
func NewRepairHandler(db *repository.DB, mediaRepo *repository.MediaRepository, libraryRepo *repository.LibraryRepository, providerRepo *repository.ProviderRepository) *RepairHandler {
	return &RepairHandler{
		repairService: service.NewRepairService(db, mediaRepo, libraryRepo, providerRepo),
	}
}

// RepairRequest controls a repair run. DryRun defaults to true when
// omitted: repairs are never applied implicitly through the API.
type RepairRequest struct {
	LibraryID string `json:"library_id"`
	DryRun    *bool  `json:"dry_run"`
}

// Repair runs legacy corruption repair. Query/body dry_run both work;
// an explicit body value wins over the query parameter.
func (h *RepairHandler) Repair(w http.ResponseWriter, r *http.Request) {
	apply := false
	if dq := r.URL.Query().Get("dry_run"); dq != "" {
		apply = dq == "false" || dq == "0"
	}

	var req RepairRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.DryRun != nil {
		apply = !*req.DryRun
	}

	report, err := h.repairService.Repair(r.Context(), service.RepairOptions{
		LibraryID: req.LibraryID,
		Apply:     apply,
	})
	if err != nil {
		if appErr, ok := errors.IsAppError(err); ok {
			response.AppError(w, appErr)
			return
		}
		response.ErrorCode(w, http.StatusInternalServerError, errors.CodeInternal, err.Error())
		return
	}

	response.Success(w, report)
}
