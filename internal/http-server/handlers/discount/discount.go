package discount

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

// Core is the business logic used by the discount handlers.
type Core interface {
	SyncOrderDiscounts(discounts []*entity.OrderDiscount) (*entity.SyncResult, error)
	SyncGroupPrices(prices []*entity.GroupPrice) (*entity.SyncResult, error)
}

// SyncOrder replaces the order sum discount thresholds.
func SyncOrder(log *slog.Logger, handler Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := log.With(
			sl.Module("http.handlers.discount"),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		if handler == nil {
			logger.Error("discount service not available")
			render.JSON(w, r, response.Error("Discount service not available"))
			return
		}

		var body entity.OrderDiscountSyncRequest
		if err := render.Bind(r, &body); err != nil {
			logger.Error("bind request data", sl.Err(err))
			render.Status(r, 400)
			render.JSON(w, r, response.Error(fmt.Sprintf("Failed to decode: %v", err)))
			return
		}
		logger = logger.With(slog.Int("size", len(body.Data)))

		start := time.Now()
		result, err := handler.SyncOrderDiscounts(body.Data)
		if err != nil {
			logger.Error("sync order discounts", sl.Err(err))
			render.JSON(w, r, response.Error(fmt.Sprintf("Save data failed: %v", err)))
			return
		}
		logger.With(
			slog.Int64("written", result.Written),
			slog.Int64("deleted", result.Deleted),
			slog.Duration("duration", time.Since(start)),
		).Info("order discounts synced")

		render.JSON(w, r, response.Ok(result))
	}
}

// SyncGroupPrice replaces the cart sum thresholds of customer group prices.
func SyncGroupPrice(log *slog.Logger, handler Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := log.With(
			sl.Module("http.handlers.discount"),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		if handler == nil {
			logger.Error("discount service not available")
			render.JSON(w, r, response.Error("Discount service not available"))
			return
		}

		var body entity.GroupPriceSyncRequest
		if err := render.Bind(r, &body); err != nil {
			logger.Error("bind request data", sl.Err(err))
			render.Status(r, 400)
			render.JSON(w, r, response.Error(fmt.Sprintf("Failed to decode: %v", err)))
			return
		}
		logger = logger.With(slog.Int("size", len(body.Data)))

		start := time.Now()
		result, err := handler.SyncGroupPrices(body.Data)
		if err != nil {
			logger.Error("sync group prices", sl.Err(err))
			render.JSON(w, r, response.Error(fmt.Sprintf("Save data failed: %v", err)))
			return
		}
		logger.With(
			slog.Int64("written", result.Written),
			slog.Int64("deleted", result.Deleted),
			slog.Duration("duration", time.Since(start)),
		).Info("group prices synced")

		render.JSON(w, r, response.Ok(result))
	}
}
