package utils

import (
	"fmt"
	"github.com/google/uuid"
)

func GenObjectKey() string {
	uuidKey := uuid.New().String()
	return fmt.Sprintf("%s", uuidKey)
}
