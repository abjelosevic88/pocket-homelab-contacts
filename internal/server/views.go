package server

import (
	"encoding/json"
	"net/http"
)

// Saved smart lists (filter presets per user).

func (s *Server) handleListViews(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSavedViews(r.Context(), me(r))
	if err != nil {
		s.fail(w, err, "views")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateView(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string          `json:"name"`
		Icon    string          `json:"icon"`
		Filters json.RawMessage `json:"filters"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	v, err := s.store.CreateSavedView(r.Context(), me(r), in.Name, in.Icon, in.Filters)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.touch()
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleDeleteView(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSavedView(r.Context(), me(r), idParam(r, "id")); err != nil {
		s.fail(w, err, "delete view")
		return
	}
	s.touch()
	w.WriteHeader(http.StatusNoContent)
}
