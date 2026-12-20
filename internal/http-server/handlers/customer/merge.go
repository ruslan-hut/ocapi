package customer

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

func Duplicates(log *slog.Logger, handler Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := log.With(
			sl.Module("http.handlers.customer"),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		if handler == nil {
			logger.Error("service not available")
			render.JSON(w, r, response.Error("Service not available"))
			return
		}

		duplicates, err := handler.CustomerDuplicates()
		if err != nil {
			logger.Error("read customer duplicates", sl.Err(err))
			render.JSON(w, r, response.Error(fmt.Sprintf("Read data failed: %v", err)))
			return
		}
		logger.Debug("customer duplicates listed", slog.Int("telephones", len(duplicates)))

		render.JSON(w, r, response.Ok(duplicates))
	}
}

func Merge(log *slog.Logger, handler Core) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger := log.With(
			sl.Module("http.handlers.customer"),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		if handler == nil {
			logger.Error("service not available")
			render.JSON(w, r, response.Error("Service not available"))
			return
		}

		var body entity.CustomerMergeRequest
		if err := render.Bind(r, &body); err != nil {
			logger.Error("bind request data", sl.Err(err))
			render.Status(r, 400)
			render.JSON(w, r, response.Error(fmt.Sprintf("Failed to decode: %v", err)))
			return
		}

		start := time.Now()
		results, err := handler.MergeCustomers(body.Data, body.DryRun)
		if err != nil {
			logger.Error("merge customers", sl.Err(err))
			render.JSON(w, r, response.Error(fmt.Sprintf("Merge failed: %v", err)))
			return
		}
		var failed, disabled int
		for _, res := range results {
			if res.Error != "" {
				failed++
			}
			disabled += len(res.Disabled)
		}
		logger.With(
			slog.Int("telephones", len(results)),
			slog.Int("failed", failed),
			slog.Int("disabled", disabled),
			slog.Bool("dry_run", body.DryRun),
			slog.Duration("duration", time.Since(start)),
		).Info("customers merged")

		render.JSON(w, r, response.Ok(results))
	}
}
