package bot

import (
	commonmid "github.com/Subilan/go-aliyunmc/internal/common/mid"

	"github.com/gin-gonic/gin"
)

// RequireLoopback 只放行直接来自本机回环地址的请求。
// 携带转发头的请求视为经过反向代理，即使代理与服务同机也拒绝，
// 避免 /bot-v1 通过反向代理暴露到外部。
func RequireLoopback() gin.HandlerFunc {
	return commonmid.RequireLoopback()
}
