package api

import (
	"context"
	"net/http"
)

func handleCreate[Req, Resp any](w http.ResponseWriter, r *http.Request, create func(context.Context, Req) (Resp, error)) {
	var req Req
	if !decodeJSONBody(w, r, &req) {
		return
	}
	created, err := create(r.Context(), req)
	writeResult(w, http.StatusCreated, created, err)
}

func handleUpdate[Req, Resp any](w http.ResponseWriter, r *http.Request, id int64, update func(context.Context, int64, Req) (Resp, error)) {
	var req Req
	if !decodeJSONBody(w, r, &req) {
		return
	}
	updated, err := update(r.Context(), id, req)
	writeResult(w, http.StatusOK, updated, err)
}

// Collections accept POST, individual resources accept PUT and DELETE.
// Metadata updates allow partial fields, so create and update have separate types.
func handleResourceWrites[CreateReq, UpdateReq, Resp any](
	w http.ResponseWriter,
	r *http.Request,
	label string,
	create func(context.Context, CreateReq) (Resp, error),
	update func(context.Context, int64, UpdateReq) (Resp, error),
	remove func(context.Context, int64) error,
) {
	raw := r.PathValue("id")
	if raw == "" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		handleCreate(w, r, create)
		return
	}
	id, ok := readPathID(w, raw, label)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		handleUpdate(w, r, id, update)
	case http.MethodDelete:
		writeDeleted(w, remove(r.Context(), id))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
