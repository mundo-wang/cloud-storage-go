package provider

import (
	"context"
	"go-pan/internal/storage"
)

type StorageProvider interface {
	GetUserStorage(ctx context.Context, userID string) (storage.Storage, error)
	//GetPublicStorage() storage.Storage
	//GetTempStorage() storage.Storage
}
