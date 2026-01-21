package controller

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go-pan/internal/model"
)

// fakeUploadService implements service.UploadService in-memory
type fakeUploadService struct {
	tasks  map[int64]*model.UploadTask
	chunks map[int64]map[int]*model.UploadChunk // uploadID -> index -> chunk
	nextID int64
}

func newFakeUploadService() *fakeUploadService {
	return &fakeUploadService{tasks: make(map[int64]*model.UploadTask), chunks: make(map[int64]map[int]*model.UploadChunk), nextID: 1}
}

func (s *fakeUploadService) InitUpload(ctx *gin.Context, fileName string, fileSize int64, mimeType string, ownerID int64) (*model.UploadTask, error) {
	id := s.nextID
	s.nextID++
	task := &model.UploadTask{
		UploadID:       model.UploadIDString(id + 1000),
		FileName:       fileName,
		FileSize:       fileSize,
		MimeType:       mimeType,
		ChunkSize:      2 * 1024 * 1024,
		TotalChunks:    2,
		UploadedChunks: 0,
		IsComplete:     false,
		OwnerID:        &ownerID,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	s.tasks[int64(task.UploadID)] = task
	s.chunks[int64(task.UploadID)] = make(map[int]*model.UploadChunk)
	return task, nil
}

func (s *fakeUploadService) UploadChunk(ctx *gin.Context, uploadID int64, chunkIndex int, size int64, reader io.Reader) error {
	// require task exists to simulate FK
	if _, ok := s.tasks[uploadID]; !ok {
		return gin.Error{Err: io.EOF}
	}
	b, _ := io.ReadAll(reader)
	_ = b // we don't persist bytes in fake
	s.chunks[uploadID][chunkIndex] = &model.UploadChunk{UploadID: uploadID, ChunkIndex: chunkIndex, ChunkSize: int(size)}
	t := s.tasks[uploadID]
	t.UploadedChunks = len(s.chunks[uploadID])
	return nil
}

func (s *fakeUploadService) CompleteUpload(ctx *gin.Context, uploadID int64) error {
	t := s.tasks[uploadID]
	if t == nil {
		return gin.Error{Err: io.EOF}
	}
	if len(s.chunks[uploadID]) != t.TotalChunks {
		return gin.Error{Err: io.EOF}
	}
	t.IsComplete = true
	return nil
}

func (s *fakeUploadService) GetUploadStatus(ctx *gin.Context, uploadID int64) (*model.UploadTask, error) {
	return s.tasks[uploadID], nil
}

// reuse withTestUser from file_controller_test.go

func TestChunkUploadFlow_OK(t *testing.T) {
	gin.SetMode(gin.TestMode)

	fakeSvc := newFakeUploadService()
	h := &UploadHandler{UploadService: fakeSvc}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", model.UserInfo{ID: 1, Username: "testuser", IsGuest: false})
		c.Next()
	})
	r.POST("/init", h.InitUpload)
	r.POST("/chunk", h.UploadChunk)
	r.POST("/complete/:upload_id", h.CompleteUpload)
	r.GET("/status/:upload_id", h.GetUploadStatus)

	// 1) init
	initBody, _ := json.Marshal(map[string]interface{}{"file_name": "big.bin", "file_size": int64(5 * 1024 * 1024), "mime_type": "application/octet-stream"})
	req := httptest.NewRequest(http.MethodPost, "/init", bytes.NewReader(initBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("init status=%d body=%s", w.Code, w.Body.String())
	}
	var task model.UploadTask
	_ = json.Unmarshal(w.Body.Bytes(), &task)

	// 2) upload two chunks
	for i := 0; i < 2; i++ {
		buf := &bytes.Buffer{}
		mw := multipart.NewWriter(buf)
		_ = mw.WriteField("upload_id", strconv.FormatInt(int64(task.UploadID), 10))
		_ = mw.WriteField("chunk_index", strconv.Itoa(i))
		// set header size
		fw, _ := mw.CreateFormFile("file", "chunk.bin")
		_, _ = fw.Write([]byte("chunk"))
		_ = mw.Close()

		req2 := httptest.NewRequest(http.MethodPost, "/chunk", buf)
		req2.Header.Set("Content-Type", mw.FormDataContentType())
		req2.Header.Set("size", "5")
		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, req2)
		if w2.Code != http.StatusOK {
			t.Fatalf("chunk %d status=%d body=%s", i, w2.Code, w2.Body.String())
		}
	}

	// 3) complete
	req3 := httptest.NewRequest(http.MethodPost, "/complete/"+strconv.FormatInt(int64(task.UploadID), 10), nil)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("complete status=%d body=%s", w3.Code, w3.Body.String())
	}

	// 4) status
	req4 := httptest.NewRequest(http.MethodGet, "/status/"+strconv.FormatInt(int64(task.UploadID), 10), nil)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Fatalf("status status=%d body=%s", w4.Code, w4.Body.String())
	}
	var got model.UploadTask
	_ = json.Unmarshal(w4.Body.Bytes(), &got)
	if !got.IsComplete {
		t.Fatalf("expected complete=true, got=%v", got.IsComplete)
	}
}

func TestChunkUpload_ErrWithoutInit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fakeSvc := newFakeUploadService()
	h := &UploadHandler{UploadService: fakeSvc}
	r := gin.New()
	r.POST("/chunk", h.UploadChunk)

	buf := &bytes.Buffer{}
	mw := multipart.NewWriter(buf)
	_ = mw.WriteField("upload_id", "9999")
	_ = mw.WriteField("chunk_index", "0")
	fw, _ := mw.CreateFormFile("file", "chunk.bin")
	_, _ = fw.Write([]byte("chunk"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/chunk", buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("size", "5")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Fatalf("expected error when uploading without init, got 200")
	}
}
