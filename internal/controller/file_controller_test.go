package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"

	"go-pan/internal/model"
	"go-pan/internal/storage/provider"
)

// fakeFileMetaService implements service.FileMetaService for tests
type fakeFileMetaService struct {
	files  map[int64]*model.FileMetadata
	nextID int64
}

func newFakeFileMetaService() *fakeFileMetaService {
	return &fakeFileMetaService{files: make(map[int64]*model.FileMetadata), nextID: 1}
}

func (f *fakeFileMetaService) Create(_ context.Context, meta *model.FileMetadata) error {
	if meta.ID == 0 {
		meta.ID = f.nextID
		f.nextID++
	}
	f.files[meta.ID] = meta
	return nil
}

func (f *fakeFileMetaService) GetByID(_ context.Context, id int64) (*model.FileMetadata, error) {
	return f.files[id], nil
}

func (f *fakeFileMetaService) MarkDeleted(_ context.Context, id int64) error {
	if m, ok := f.files[id]; ok {
		m.IsDeleted = true
	}
	return nil
}

func (f *fakeFileMetaService) ListFilesByParent(_ context.Context, ownerID int64, parentID int64) ([]*model.FileMetadata, error) {
	var list []*model.FileMetadata
	for _, v := range f.files {
		if v.OwnerID == ownerID && v.ParentID == parentID && !v.IsDeleted {
			list = append(list, v)
		}
	}
	return list, nil
}

// middleware to inject test user
func withTestUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user", model.UserInfo{ID: 1, Username: "testuser", IsGuest: false})
		c.Next()
	}
}

func TestFileUploadAndDownload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	prov := provider.NewLocalFileStorageProvider(tmpDir)
	fakeSvc := newFakeFileMetaService()

	h := &FileHandler{LocalFileStorageProvider: prov, FileMetaService: fakeSvc}

	r := gin.New()
	r.Use(withTestUser())
	r.POST("/upload", h.Upload)
	r.GET("/download/:id", h.Download)

	// multipart upload request
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	fw, err := writer.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = io.Copy(fw, bytes.NewBufferString("hello world"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", resp.Code, resp.Body.String())
	}

	var payload map[string]interface{}
	_ = json.Unmarshal(resp.Body.Bytes(), &payload)
	fileIDFloat, ok := payload["fileID"].(float64)
	if !ok {
		t.Fatalf("missing fileID: %v", payload)
	}
	fileID := int64(fileIDFloat)

	// assert file saved on disk
	userDir := filepath.Join(tmpDir, "testuser")
	if _, err := os.Stat(userDir); err != nil {
		t.Fatalf("user dir not exists: %v", err)
	}

	// ensure meta for download exists (Upload already saved via service)
	if _, exists := fakeSvc.files[fileID]; !exists {
		fakeSvc.files[fileID] = &model.FileMetadata{ID: fileID, OwnerID: 1, ParentID: 0, Name: "hello.txt", StorageKey: payload["objectKey"].(string), MimeType: "text/plain"}
	}

	// download
	req2 := httptest.NewRequest(http.MethodGet, "/download/"+strconv.FormatInt(fileID, 10), nil)
	resp2 := httptest.NewRecorder()
	r.ServeHTTP(resp2, req2)
	if resp2.Code != http.StatusOK {
		t.Fatalf("download status=%d body=%s", resp2.Code, resp2.Body.String())
	}
}
