package handler

import (
	"gin_study/internal/dto"
	"gin_study/internal/middleware"
	"gin_study/internal/model"
	"gin_study/internal/service"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (h *Handler) CreateVoucher(c *gin.Context) {
	var voucher model.Voucher
	if err := c.ShouldBindJSON(&voucher); err != nil {
		parameterError(c)
		return
	}
	if err := h.services.Voucher.Create(c.Request.Context(), &voucher); err != nil {
		serverError(c, err)
		return
	}
	okResult(c, voucher.ID)
}

func (h *Handler) CreateSeckillVoucher(c *gin.Context) {
	var voucher model.Voucher
	if err := c.ShouldBindJSON(&voucher); err != nil {
		parameterError(c)
		return
	}
	if err := h.services.Voucher.CreateSeckill(c.Request.Context(), &voucher); err != nil {
		serverError(c, err)
		return
	}
	okResult(c, voucher.ID)
}

func (h *Handler) VouchersByShop(c *gin.Context) {
	shopID, err := strconv.ParseInt(c.Param("shopId"), 10, 64)
	if err != nil {
		parameterError(c)
		return
	}
	vouchers, err := h.services.Voucher.ByShop(c.Request.Context(), shopID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, vouchers)
}

func (h *Handler) SeckillVoucher(c *gin.Context) {
	user, exists := middleware.CurrentUser(c)
	if !exists {
		c.JSON(200, dto.Fail("请先登录"))
		return
	}

	voucherID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		parameterError(c)
		return
	}

	orderID, err := h.services.Voucher.SeckillVoucher(service.WithLockID(c.Request.Context()), user.ID, voucherID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, orderID)
}

func (h *Handler) AsyncSecKillVoucher(c *gin.Context) {
	user, exists := middleware.CurrentUser(c)
	if !exists {
		c.JSON(200, dto.Fail("请先登录"))
		return
	}

	voucherID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		parameterError(c)
		return
	}

	orderID, err := h.services.Voucher.AsyncSecKillVoucher(c.Request.Context(), user.ID, voucherID)
	if err != nil {
		serverError(c, err)
		return
	}
	okResult(c, orderID)
}
