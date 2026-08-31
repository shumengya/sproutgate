package handlers

import "sproutgate-backend/internal/storage"

type Handler struct {
	store *storage.Store
}

func NewHandler(store *storage.Store) *Handler {
	return &Handler{store: store}
}
