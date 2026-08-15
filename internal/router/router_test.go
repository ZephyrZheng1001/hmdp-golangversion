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
		"POST /user/code":                       false,
		"POST /user/login":                      false,
		"GET /user/:id":                         false,
		"GET /user/info/:id":                    false,
		"GET /shop/:id":                         false,
		"GET /shop/of/type":                     false,
		"GET /shop/of/name":                     false,
		"GET /shop-type/list":                   false,
		"POST /shop":                            false,
		"PUT /shop":                             false,
		"GET /voucher/list/:shopId":             false,
		"POST /voucher":                         false,
		"POST /voucher/seckill":                 false,
		"GET /blog/hot":                         false,
		"GET /blog/:id":                         false,
		"GET /blog/likes/:id":                   false,
		"GET /blog/of/user":                     false,
		"GET /follow/or/not/:id":                false,
		"GET /user/me":                          false,
		"POST /user/logout":                     false,
		"POST /user/sign":                       false,
		"GET /user/sign/count":                  false,
		"PUT /follow/:id/true":                  false,
		"PUT /follow/:id/false":                 false,
		"GET /follow/common/:id":                false,
		"POST /blog":                            false,
		"PUT /blog/like/:id":                    false,
		"GET /blog/of/me":                       false,
		"GET /blog/of/follow":                   false,
		"POST /voucher-order/seckill/:id":       false,
		"POST /voucher-order/seckill/async/:id": false,
		"POST /upload/blog":                     false,
		"GET /upload/blog/delete":               false,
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
