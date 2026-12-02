package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/go-chi/cors"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
)

func corsSettingsMw(domains []string) func(next http.Handler) http.Handler {
	h := cors.Handler(cors.Options{
		AllowedOrigins:   domains,
		AllowedMethods:   []string{http.MethodGet, http.MethodPost},
		AllowedHeaders:   []string{"Content-Type"},
		ExposedHeaders:   []string{"Content-Type"},
		AllowCredentials: true,
	})

	return h
}

func loggerMw(log *clog.CustomLogger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		log := log.With(
			clog.Attr("component", "middleware/logger"),
		)

		fn := func(w http.ResponseWriter, r *http.Request) {
			entry := log.With(
				clog.Attr("method", r.Method),
				clog.Attr("path", r.URL.Path),
				clog.Attr("remote_addr", r.RemoteAddr),
				clog.Attr("user_agent", r.UserAgent()),
				clog.Attr("request_id", middleware.GetReqID(r.Context())),
			)

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			t1 := time.Now()
			defer func() {
				entry.DebugContext(r.Context(), "request completed",
					clog.Attr("status", ww.Status()),
					clog.Attr("bytes", ww.BytesWritten()),
					clog.Attr("duration", time.Since(t1)),
				)
			}()

			next.ServeHTTP(ww, r)
		}

		return http.HandlerFunc(fn)
	}
}

func traceMw(tracer *ctrace.CustomTracer) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fn := func(w http.ResponseWriter, r *http.Request) {
			ctx, span := tracer.StartNewRootSpan(r.Context(), fmt.Sprintf("%s: %s", r.Method, r.URL.Path))
			defer span.End()

			next.ServeHTTP(w, r.WithContext(ctx))
		}
		return http.HandlerFunc(fn)
	}
}
