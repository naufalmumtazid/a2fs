package idx

import "github.com/gin-gonic/gin"

func RegisterRoutes(r *gin.Engine) {
	idxGroup := r.Group("/idx")
	{
		idxGroup.GET("", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "Get all IDX"})
		})
		
		idxGroup.POST("", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "Create user"})
		})
	}
} 
