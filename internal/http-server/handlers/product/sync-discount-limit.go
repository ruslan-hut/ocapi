package product

import (
	"fmt"
	"log/slog"
	"net/http"
	"ocapi/entity"
	"ocapi/internal/lib/api/response"
	"ocapi/internal/lib/sl"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
)

// SyncDiscountLimit sets discount limits of the products in the request.
func SyncDiscountLimit(log *slog.Logger, handler Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := log.With(
			sl.Module("http.handlers.product"),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		if handler == nil {
			logger.Error("product service not available")
			render.JSON(w, r, response.Error("Product service not available"))
			return
		}

		var body entity.ProductDiscountLimitSyncRequest
		if err := render.Bind(r, &body); err != nil {
			logger.Error("bind request data", sl.Err(err))
			render.Status(r, 400)
			render.JSON(w, r, response.Error(fmt.Sprintf("Failed to decode: %v", err)))
			return
		}
		logger = logger.With(slog.Int("size", len(body.Data)))

		start := time.Now()
		result, err := handler.SyncProductDiscountLimits(body.Data)
		if err != nil {
			logger.Error("sync discount limits", sl.Err(err))
			render.JSON(w, r, response.Error(fmt.Sprintf("Save data failed: %v", err)))
			return
		}
		if len(result.SkippedProducts) > 0 {
			logger.Warn("discount limits: unknown products", slog.Any("product_uid", result.SkippedProducts))
		}
		logger.With(
			slog.Int64("written", result.Written),
			slog.Int("skipped", len(result.SkippedProducts)),
			slog.Duration("duration", time.Since(start)),
		).Info("product discount limits synced")

		render.JSON(w, r, response.Ok(result))
	}
}
