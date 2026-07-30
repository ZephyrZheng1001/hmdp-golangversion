package router

import (
	"testing"

	"gin_study/internal/handler"

	"github.com/gin-gonic/gin"
)

func TestRouterBuilderBuildRegistersRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	server := NewRouterBuilder(&handler.Handler{}, nil).Build(":0")
	engine, ok := server.Handler.(*gin.Engine)
	if !ok {
		t.Fatalf("server handler type = %T, want *gin.Engine", server.Handler)
	}

	expected := map[string]bool{
		"POST /user/code":           false,
		"POST /user/login":          false,
		"GET /shop/:id":             false,
		"GET /shop/of/type":         false,
		"GET /shop/of/name":         false,
		"GET /shop-type/list":       false,
		"GET /voucher/list/:shopId": false,
		"GET /blog/hot":             false,
		"GET /user/info/:id":        false,
		"GET /user/me":              false,
		"POST /shop":                false,
		"PUT /shop":                 false,
		"POST /voucher":             false,
		"POST /voucher/seckill":     false,
		"POST /blog":                false,
		"PUT /blog/like/:id":        false,
		"GET /blog/of/me":           false,
		"POST /upload/blog":         false,
		"GET /upload/blog/delete":   false,
	}

	routes := engine.Routes()
	if len(routes) != len(expected) {
		t.Fatalf("registered route count = %d, want %d", len(routes), len(expected))
	}
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if _, exists := expected[key]; !exists {
			t.Errorf("unexpected route %s", key)
			continue
		}
		expected[key] = true
	}
	for route, registered := range expected {
		if !registered {
			t.Errorf("route %s was not registered", route)
		}
	}
}