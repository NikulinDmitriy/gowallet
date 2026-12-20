package handler

import (
	"net/http"
	
	customError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/service"
	"github.com/gin-gonic/gin"
)

type WalletHandler struct {
	svc service.WalletService
}

func NewWalletHander(svc service.WalletService) *WalletHandler {
	return &WalletHandler{svc: svc}
}

func (h *WalletHandler) GetMyWallet(c *gin.Context) {
	// user_id from jwt context
	userID := c.GetString("user_id")
	if userID == "" {
		c.Error(customError.ErrUnauthorized)
		return
	}
	
	wallet, err := h.svc.GetWalletByUserID(c.Request.Context(), userID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    wallet,
	})
	
}
