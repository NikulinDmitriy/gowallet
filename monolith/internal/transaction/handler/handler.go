package handler

import (
	"strconv"

	customError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/transaction/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type TransactionHandler struct {
	svc service.TransactionService
}

func NewTransactionHandler(svc service.TransactionService) *TransactionHandler {
	return &TransactionHandler{svc: svc}
}

func (h *TransactionHandler) Transfer(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		c.Error(customError.ErrUnauthorized)
		return
	}
	values := c.Request.Header.Values("Idempotency-Key")
	if len(values) != 1 || len(values[0]) != 36 {
		c.Error(customError.ErrInvalidKey)
		return
	}
	key, err := uuid.Parse(values[0])
	if err != nil || key == uuid.Nil {
		c.Error(customError.ErrInvalidKey)
		return
	}

	var req model.TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(customError.ErrBadRequest)
		return
	}
	result, err := h.svc.Transfer(c.Request.Context(), userID, key, req)
	if err != nil {
		if err == customError.ErrTransferBusy {
			c.Header("Retry-After", "1")
		}
		c.Error(err)
		return
	}
	c.Header("Idempotency-Replayed", strconv.FormatBool(result.Replayed))
	c.Data(result.Response.StatusCode, "application/json; charset=utf-8", result.Response.Body)
}
