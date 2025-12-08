package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"my-project/internal/service"
	"my-project/pkg/response"
)

// OrderHandler handles order HTTP requests
type OrderHandler struct {
	orderService *service.OrderService
}

// NewOrderHandler creates a new OrderHandler
func NewOrderHandler(orderService *service.OrderService) *OrderHandler {
	return &OrderHandler{orderService: orderService}
}

// Create godoc
// @Summary      Create a new order
// @Description  Create a new order with items (idempotent with X-Idempotency-Key header)
// @Tags         Orders
// @Accept       json
// @Produce      json
// @Param        X-Idempotency-Key  header    string                      false  "Idempotency key for duplicate prevention"
// @Param        request            body      service.CreateOrderRequest  true   "Create order request"
// @Success      200                {object}  response.Response{data=service.OrderResponse}  "Success"
// @Failure      400                {object}  response.Response  "Bad Request"
// @Failure      409                {object}  response.Response  "Conflict - Duplicate request"
// @Failure      500                {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders [post]
func (h *OrderHandler) Create(c *gin.Context) {
	var req service.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Get or generate idempotency key
	idempotencyKey := c.GetHeader("X-Idempotency-Key")
	if idempotencyKey == "" {
		idempotencyKey = uuid.New().String()
	}

	order, err := h.orderService.Create(c.Request.Context(), idempotencyKey, &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, order)
}

// GetByID godoc
// @Summary      Get order by ID
// @Description  Get a single order by ID with items
// @Tags         Orders
// @Produce      json
// @Param        id   path      int  true  "Order ID"  minimum(1)
// @Success      200  {object}  response.Response{data=service.OrderResponse}  "Success"
// @Failure      400  {object}  response.Response  "Bad Request"
// @Failure      404  {object}  response.Response  "Not Found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/{id} [get]
func (h *OrderHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid order ID")
		return
	}

	order, err := h.orderService.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, order)
}

// GetByOrderNo godoc
// @Summary      Get order by order number
// @Description  Get a single order by order number with items
// @Tags         Orders
// @Produce      json
// @Param        order_no  path      string  true  "Order Number"
// @Success      200       {object}  response.Response{data=service.OrderResponse}  "Success"
// @Failure      404       {object}  response.Response  "Not Found"
// @Failure      500       {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/no/{order_no} [get]
func (h *OrderHandler) GetByOrderNo(c *gin.Context) {
	orderNo := c.Param("order_no")
	if orderNo == "" {
		response.BadRequest(c, "order number is required")
		return
	}

	order, err := h.orderService.GetByOrderNo(c.Request.Context(), orderNo)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, order)
}

// Pay godoc
// @Summary      Pay for an order
// @Description  Process payment for an order (idempotent with X-Idempotency-Key header)
// @Tags         Orders
// @Accept       json
// @Produce      json
// @Param        id                 path      int                       true   "Order ID"
// @Param        X-Idempotency-Key  header    string                    false  "Idempotency key for duplicate prevention"
// @Param        request            body      service.PayOrderRequest   true   "Pay order request"
// @Success      200                {object}  response.Response{data=service.OrderResponse}  "Success"
// @Failure      400                {object}  response.Response  "Bad Request - Order cannot be paid"
// @Failure      404                {object}  response.Response  "Not Found"
// @Failure      409                {object}  response.Response  "Conflict - Payment in progress"
// @Failure      500                {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/{id}/pay [post]
func (h *OrderHandler) Pay(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid order ID")
		return
	}

	var req service.PayOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Get or generate idempotency key
	idempotencyKey := c.GetHeader("X-Idempotency-Key")
	if idempotencyKey == "" {
		idempotencyKey = uuid.New().String()
	}

	order, err := h.orderService.Pay(c.Request.Context(), uint(id), idempotencyKey, &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, order)
}

// Cancel godoc
// @Summary      Cancel an order
// @Description  Cancel a pending order and restore stock
// @Tags         Orders
// @Produce      json
// @Param        id   path      int  true  "Order ID"  minimum(1)
// @Success      200  {object}  response.Response{data=service.OrderResponse}  "Success"
// @Failure      400  {object}  response.Response  "Bad Request - Order cannot be cancelled"
// @Failure      404  {object}  response.Response  "Not Found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/{id}/cancel [post]
func (h *OrderHandler) Cancel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid order ID")
		return
	}

	order, err := h.orderService.Cancel(c.Request.Context(), uint(id))
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, order)
}

// List godoc
// @Summary      List orders
// @Description  Get a paginated list of orders with optional filters
// @Tags         Orders
// @Produce      json
// @Param        page       query     int   false  "Page number"     default(1)
// @Param        page_size  query     int   false  "Page size"       default(10)
// @Param        user_id    query     int   false  "Filter by user ID"
// @Param        status     query     int   false  "Filter by status (0=pending, 1=paid, 2=shipped, 3=completed, -1=cancelled)"
// @Param        order_by   query     string false "Order by field"  default(created_at)
// @Param        desc       query     bool  false  "Order descending" default(true)
// @Success      200        {object}  response.Response{data=response.PageData{list=[]service.OrderResponse}}  "Success"
// @Failure      500        {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders [get]
func (h *OrderHandler) List(c *gin.Context) {
	var req service.ListOrderRequest

	req.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	req.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "10"))
	req.OrderBy = c.DefaultQuery("order_by", "created_at")
	req.Desc = c.DefaultQuery("desc", "true") == "true"

	if userIDStr := c.Query("user_id"); userIDStr != "" {
		userID, err := strconv.ParseUint(userIDStr, 10, 32)
		if err == nil {
			uid := uint(userID)
			req.UserID = &uid
		}
	}

	if statusStr := c.Query("status"); statusStr != "" {
		status, err := strconv.ParseInt(statusStr, 10, 8)
		if err == nil {
			s := int8(status)
			req.Status = &s
		}
	}

	result, err := h.orderService.List(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Page(c, result.List, result.Total, result.Page, result.PageSize)
}

// Search godoc
// @Summary      条件搜索订单
// @Description  根据多个条件组合查询订单列表（不分页）
// @Tags         Orders
// @Produce      json
// @Param        order_no       query     string  false  "精确匹配订单号"
// @Param        user_id        query     int     false  "用户ID"
// @Param        status         query     int     false  "状态筛选 (0=pending, 1=paid, 2=shipped, 3=completed, -1=cancelled)"
// @Param        min_total      query     number  false  "最低金额"
// @Param        max_total      query     number  false  "最高金额"
// @Param        is_paid        query     bool    false  "是否已支付"
// @Param        start_time     query     string  false  "创建时间起始 (格式: 2006-01-02)"
// @Param        end_time       query     string  false  "创建时间截止 (格式: 2006-01-02)"
// @Param        pay_start_time query     string  false  "支付时间起始 (格式: 2006-01-02)"
// @Param        pay_end_time   query     string  false  "支付时间截止 (格式: 2006-01-02)"
// @Success      200            {object}  response.Response{data=[]service.OrderResponse}  "Success"
// @Failure      500            {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/search [get]
func (h *OrderHandler) Search(c *gin.Context) {
	var req service.SearchOrderRequest

	req.OrderNo = c.Query("order_no")
	req.StartTime = c.Query("start_time")
	req.EndTime = c.Query("end_time")
	req.PayStartTime = c.Query("pay_start_time")
	req.PayEndTime = c.Query("pay_end_time")

	if userIDStr := c.Query("user_id"); userIDStr != "" {
		userID, err := strconv.ParseUint(userIDStr, 10, 32)
		if err == nil {
			uid := uint(userID)
			req.UserID = &uid
		}
	}

	if statusStr := c.Query("status"); statusStr != "" {
		status, err := strconv.ParseInt(statusStr, 10, 8)
		if err == nil {
			s := int8(status)
			req.Status = &s
		}
	}

	if minTotalStr := c.Query("min_total"); minTotalStr != "" {
		minTotal, err := strconv.ParseFloat(minTotalStr, 64)
		if err == nil {
			req.MinTotal = &minTotal
		}
	}

	if maxTotalStr := c.Query("max_total"); maxTotalStr != "" {
		maxTotal, err := strconv.ParseFloat(maxTotalStr, 64)
		if err == nil {
			req.MaxTotal = &maxTotal
		}
	}

	if isPaidStr := c.Query("is_paid"); isPaidStr != "" {
		isPaid := isPaidStr == "true"
		req.IsPaid = &isPaid
	}

	result, err := h.orderService.Search(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, result)
}

// GetMyOrders godoc
// @Summary      获取当前用户订单
// @Description  获取当前登录用户的所有订单
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  response.Response{data=[]service.OrderResponse}  "Success"
// @Failure      401  {object}  response.Response  "Unauthorized - 未登录或Token无效"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/orders/my [get]
func (h *OrderHandler) GetMyOrders(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "unauthorized")
		return
	}

	result, err := h.orderService.GetUserOrders(c.Request.Context(), userID.(uint))
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, result)
}
