package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/top-coins/pkg/clog"
	"github.com/top-coins/pkg/ctrace"
)

type response struct {
	Status int          `json:"status"`
	Body   responseBody `json:"body"`
}

type responseBody struct {
	Info map[string]any `json:"info,omitempty"`
}

func (cr *CustomRouter) mustSendResponseJSON(ctx context.Context, w http.ResponseWriter, status int, bodyInfo map[string]any) {
	const fnName = "send response json"

	resp := response{
		Status: status,
	}

	if len(bodyInfo) != 0 {
		resp.Body.Info = bodyInfo
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		ctrace.FailSpan(ctrace.SpanFromCtx(ctx), err)
		cr.log.ErrorContext(ctx, "Can't send response", clog.Attr("error", err), clog.Attr("func", fnName))
	}
}
