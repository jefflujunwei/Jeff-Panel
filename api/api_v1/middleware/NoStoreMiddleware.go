package middleware

import "github.com/gin-gonic/gin"

// NoStoreMiddleware prevents browsers and intermediary proxies from caching sensitive responses.
func NoStoreMiddleware(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Next()
}
