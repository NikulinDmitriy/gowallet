package middleware

import (
	"context"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// read from request header 
		corId := c.GetHeader("X-Correlation-ID")
		if corId == "" {
			corId = uuid.New().String()
		}
		
		// set in request context 
		ctx := context.WithValue(c.Request.Context(), logger.CorrelationIDKey, corId)
		c.Request = c.Request.WithContext(ctx)
		
		// set response header
		c.Header("X-Correlation-ID", corId)
		
		// continue
		c.Next()
	}
}
