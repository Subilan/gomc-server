package lab

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAllocatedIPRouteIsInternalOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	Bind(engine)

	testCases := []struct {
		name       string
		path       string
		remoteAddr string
		wantStatus int
	}{
		{
			name:       "公网请求被拒绝",
			path:       InternalAllocatedIPPath,
			remoteAddr: "203.0.113.10:54321",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "代理请求被拒绝",
			path:       InternalAllocatedIPPath,
			remoteAddr: "127.0.0.1:54321",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "旧路由已移除",
			path:       "/lab-v1/server/ip",
			remoteAddr: "127.0.0.1:54321",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.name == "代理请求被拒绝" {
				req.Header.Set("X-Forwarded-For", "203.0.113.10")
			}

			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("状态码 = %d，期望 %d", recorder.Code, tc.wantStatus)
			}
		})
	}
}
