package app

import (
	"log/slog"
	"net/http"
	"strings"

	feedbackv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/feedback/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
)

type feedbackBody struct {
	WasInStock *bool  `json:"wasInStock"`
	Rating     int32  `json:"rating"`
	Comment    string `json:"comment"`
}

func feedbackHandler(client ports.FeedbackClient, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := identityFrom(r)
		if !patientOnly(w, identity) {
			return
		}
		var body feedbackBody
		if !decodeBody(w, r, &body) || body.WasInStock == nil || body.Rating < 0 || body.Rating > 5 || len([]rune(body.Comment)) > 500 {
			writeError(w, http.StatusBadRequest, "invalid feedback request")
			return
		}
		ctx, cancel := callContext(r)
		defer cancel()
		resp, err := client.SubmitFeedback(ctx, &feedbackv1.SubmitFeedbackRequest{
			HoldId: r.PathValue("holdId"), UserId: identity.UserID, WasInStock: *body.WasInStock, Rating: body.Rating, Comment: strings.TrimSpace(body.Comment),
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		writeProtoStatus(w, http.StatusCreated, resp.GetFeedback())
	}
}

// pharmacyFeedbackHandler serves GET /api/v1/pharmacies/{pharmacyId}/feedback
// (SCRUM-152): one page of what patients said after collecting at the
// pharmacy, newest first, so the pharmacy can act on it. Like the dashboard's
// other pharmacy routes, only the pharmacy's own staff and admins may read it
// (ownPharmacy), and a page holds at most 100 items. Feedback returns no
// patient IDs, so none reach the pharmacy.
func pharmacyFeedbackHandler(client ports.FeedbackClient, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := identityFrom(r)
		if !ownPharmacy(w, r, identity) {
			return
		}
		page, ok := pageRequest(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid feedback list parameters")
			return
		}
		ctx, cancel := callContext(r)
		defer cancel()
		resp, err := client.ListPharmacyFeedback(ctx, &feedbackv1.ListPharmacyFeedbackRequest{
			PharmacyId: r.PathValue("pharmacyId"),
			Page:       page,
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		writeProtoStatus(w, http.StatusOK, resp)
	}
}
