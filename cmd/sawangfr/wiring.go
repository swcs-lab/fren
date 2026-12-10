package main

import (
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/internal/usecase"
)

// newUseCase wires domain ports to the store implementation.
func newUseCase(st *store.Store) *usecase.App {
	return usecase.New(usecase.Deps{
		Persons:  st,
		Vectors:  st,
		Reviews:  st,
		Logs:     st,
		Settings: st,
	})
}
