package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/middleware"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/handler"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const transferPath = "/api/v1/transactions/transfer"
const payload = `{"receiver_email":"Bob@example.com","amount":10.10,"description":"Lunch"}`

func TestInvalidTransfer(t *testing.T) {
	logger.InitLogger()
	router := gin.New()
	router.Use(middleware.ErrorHandler(), func(c *gin.Context) { c.Set("user_id", "sender") })
	router.POST(transferPath, handler.NewTransactionHandler(nil).Transfer)
	key := uuid.NewString()
	for _, tc := range []struct {
		name string
		keys []string
		body string
	}{
		{"missing key", nil, payload},
		{"duplicate header", []string{key, key}, payload},
		{"invalid UUID", []string{"abc"}, payload},
		{"nil UUID", []string{uuid.Nil.String()}, payload},
		{"zero amount", []string{key}, `{"receiver_email":"bob@example.com","amount":0}`},
		{"fractional cent", []string{key}, `{"receiver_email":"bob@example.com","amount":0.001}`},
		{"missing receiver", []string{key}, `{"amount":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, transferPath, strings.NewReader(tc.body))
			for _, value := range tc.keys {
				req.Header.Add("Idempotency-Key", value)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d: %s", rec.Code, rec.Body)
			}
		})
	}
}
