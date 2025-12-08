package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"my-project/internal/service"
	"my-project/pkg/response"
)

// ProductHandler handles product HTTP requests
type ProductHandler struct {
	productService *service.ProductService
}

// NewProductHandler creates a new ProductHandler
func NewProductHandler(productService *service.ProductService) *ProductHandler {
	return &ProductHandler{productService: productService}
}

// Create godoc
// @Summary      Create a new product
// @Description  Create a new product with name, description, price and stock
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        request  body      service.CreateProductRequest  true  "Create product request"
// @Success      200      {object}  response.Response{data=service.ProductResponse}  "Success"
// @Failure      400      {object}  response.Response  "Bad Request"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products [post]
func (h *ProductHandler) Create(c *gin.Context) {
	var req service.CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	product, err := h.productService.Create(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, product)
}

// GetByID godoc
// @Summary      Get product by ID
// @Description  Get a single product by ID
// @Tags         Products
// @Produce      json
// @Param        id   path      int  true  "Product ID"  minimum(1)
// @Success      200  {object}  response.Response{data=service.ProductResponse}  "Success"
// @Failure      400  {object}  response.Response  "Bad Request"
// @Failure      404  {object}  response.Response  "Not Found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products/{id} [get]
func (h *ProductHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid product ID")
		return
	}

	product, err := h.productService.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, product)
}

// Update godoc
// @Summary      Update product
// @Description  Update an existing product
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        id       path      int                           true  "Product ID"  minimum(1)
// @Param        request  body      service.UpdateProductRequest  true  "Update product request"
// @Success      200      {object}  response.Response{data=service.ProductResponse}  "Success"
// @Failure      400      {object}  response.Response  "Bad Request"
// @Failure      404      {object}  response.Response  "Not Found"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products/{id} [put]
func (h *ProductHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid product ID")
		return
	}

	var req service.UpdateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	product, err := h.productService.Update(c.Request.Context(), uint(id), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, product)
}

// Delete godoc
// @Summary      Delete product
// @Description  Delete a product by ID
// @Tags         Products
// @Produce      json
// @Param        id   path      int  true  "Product ID"  minimum(1)
// @Success      200  {object}  response.Response  "Success"
// @Failure      400  {object}  response.Response  "Bad Request"
// @Failure      404  {object}  response.Response  "Not Found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products/{id} [delete]
func (h *ProductHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid product ID")
		return
	}

	if err := h.productService.Delete(c.Request.Context(), uint(id)); err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, nil)
}

// List godoc
// @Summary      List products
// @Description  Get a paginated list of products with optional filters
// @Tags         Products
// @Produce      json
// @Param        page       query     int     false  "Page number"     default(1)
// @Param        page_size  query     int     false  "Page size"       default(10)
// @Param        keyword    query     string  false  "Search keyword"
// @Param        status     query     int     false  "Filter by status"
// @Param        min_price  query     number  false  "Minimum price"
// @Param        max_price  query     number  false  "Maximum price"
// @Param        order_by   query     string  false  "Order by field"  default(created_at)
// @Param        desc       query     bool    false  "Order descending" default(true)
// @Success      200        {object}  response.Response{data=response.PageData{list=[]service.ProductResponse}}  "Success"
// @Failure      500        {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products [get]
func (h *ProductHandler) List(c *gin.Context) {
	var req service.ListProductRequest

	req.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	req.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "10"))
	req.Keyword = c.Query("keyword")
	req.OrderBy = c.DefaultQuery("order_by", "created_at")
	req.Desc = c.DefaultQuery("desc", "true") == "true"

	if statusStr := c.Query("status"); statusStr != "" {
		status, err := strconv.ParseInt(statusStr, 10, 8)
		if err == nil {
			s := int8(status)
			req.Status = &s
		}
	}

	if minPriceStr := c.Query("min_price"); minPriceStr != "" {
		minPrice, err := strconv.ParseFloat(minPriceStr, 64)
		if err == nil {
			req.MinPrice = &minPrice
		}
	}

	if maxPriceStr := c.Query("max_price"); maxPriceStr != "" {
		maxPrice, err := strconv.ParseFloat(maxPriceStr, 64)
		if err == nil {
			req.MaxPrice = &maxPrice
		}
	}

	result, err := h.productService.List(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Page(c, result.List, result.Total, result.Page, result.PageSize)
}

// DeductStock godoc
// @Summary      Deduct product stock
// @Description  Deduct stock for a product (with distributed lock protection)
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        id       path      int                        true  "Product ID"
// @Param        request  body      service.DeductStockRequest true  "Deduct stock request"
// @Success      200      {object}  response.Response  "Success"
// @Failure      400      {object}  response.Response  "Bad Request - Insufficient stock"
// @Failure      404      {object}  response.Response  "Not Found"
// @Failure      409      {object}  response.Response  "Conflict - Request in progress"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products/{id}/stock/deduct [post]
func (h *ProductHandler) DeductStock(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid product ID")
		return
	}

	var req service.DeductStockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Use idempotency key from header if provided
	idempotencyKey := c.GetHeader("X-Idempotency-Key")
	if idempotencyKey != "" {
		err = h.productService.DeductStockIdempotent(c.Request.Context(), idempotencyKey, uint(id), req.Quantity)
	} else {
		err = h.productService.DeductStock(c.Request.Context(), uint(id), req.Quantity)
	}

	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, gin.H{"message": "stock deducted successfully"})
}

// RestoreStock godoc
// @Summary      Restore product stock
// @Description  Restore stock for a product (for order cancellation)
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        id       path      int                        true  "Product ID"
// @Param        request  body      service.DeductStockRequest true  "Restore stock request"
// @Success      200      {object}  response.Response  "Success"
// @Failure      400      {object}  response.Response  "Bad Request"
// @Failure      404      {object}  response.Response  "Not Found"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/products/{id}/stock/restore [post]
func (h *ProductHandler) RestoreStock(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid product ID")
		return
	}

	var req service.DeductStockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.productService.RestoreStock(c.Request.Context(), uint(id), req.Quantity); err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, gin.H{"message": "stock restored successfully"})
}
