package handler

import (
	"gin_study/internal/model"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *Handler) ShopByID(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	shop, err := h.services.Shop.ByID(c.Request.Context(), id)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, shop)
}

func (h *Handler) CreateShop(c *gin.Context) {
	var shop model.Shop
	if err := c.ShouldBindJSON(&shop); err != nil {
		parameterError(c)
		return
	}
	if err := h.services.Shop.Create(c.Request.Context(), &shop); err != nil {
		serverError(c, err)
		return
	}
	okResult(c, shop.ID)
}

func (h *Handler) UpdateShop(c *gin.Context) {
	var shop model.Shop
	if err := c.ShouldBindJSON(&shop); err != nil || shop.ID == 0 {
		parameterError(c)
		return
	}
	if err := h.services.Shop.Update(c.Request.Context(), &shop); err != nil {
		serverError(c, err)
		return
	}
	okEmpty(c)
}

func (h *Handler) ShopsByType(c *gin.Context) {
	typeID, err := strconv.ParseInt(c.Query("typeId"), 10, 64)
	if err != nil {
		parameterError(c)
		return
	}
	current, ok := currentPage(c)
	if !ok {
		return
	}
	// 可选坐标参数：传入则基于 GEO 查询附近商铺
	var x, y *float64
	if v := c.Query("x"); v != "" {
		xv, err := strconv.ParseFloat(v, 64)
		if err != nil {
			parameterError(c)
			return
		}
		x = &xv
	}
	if v := c.Query("y"); v != "" {
		yv, err := strconv.ParseFloat(v, 64)
		if err != nil {
			parameterError(c)
			return
		}
		y = &yv
	}
	shops, err := h.services.Shop.ByType(c.Request.Context(), typeID, current, x, y)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, shops)
}

func (h *Handler) ShopsByName(c *gin.Context) {
	current, ok := currentPage(c)
	if !ok {
		return
	}
	shops, err := h.services.Shop.ByName(c.Request.Context(), c.Query("name"), current)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, shops)
}

func (h *Handler) ShopTypes(c *gin.Context) {
	types, err := h.services.ShopType.List(c.Request.Context())
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, types)
}
