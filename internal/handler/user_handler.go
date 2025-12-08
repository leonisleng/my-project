package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"my-project/internal/service"
	apperrors "my-project/pkg/errors"
	"my-project/pkg/response"
)

// UserHandler handles user HTTP requests
type UserHandler struct {
	userService *service.UserService
}

// NewUserHandler creates a new UserHandler
func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

// Create godoc
// @Summary      Create a new user
// @Description  Create a new user with username, email and password
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        request  body      service.CreateUserRequest  true  "Create user request"
// @Success      200      {object}  response.Response{data=service.UserResponse}  "Success"
// @Failure      400      {object}  response.Response  "Bad Request - Invalid parameters"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users [post]
func (h *UserHandler) Create(c *gin.Context) {
	var req service.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	user, err := h.userService.Create(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, user)
}

// GetByID godoc
// @Summary      Get user by ID
// @Description  Get a single user by their ID
// @Tags         Users
// @Produce      json
// @Param        id   path      int  true  "User ID"  minimum(1)
// @Success      200  {object}  response.Response{data=service.UserResponse}  "Success"
// @Failure      400  {object}  response.Response  "Bad Request - Invalid user ID"
// @Failure      404  {object}  response.Response  "Not Found - User not found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users/{id} [get]
func (h *UserHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid user ID")
		return
	}

	user, err := h.userService.GetByID(c.Request.Context(), uint(id))
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, user)
}

// Update godoc
// @Summary      Update user
// @Description  Update an existing user's information
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        id       path      int                        true  "User ID"  minimum(1)
// @Param        request  body      service.UpdateUserRequest  true  "Update user request"
// @Success      200      {object}  response.Response{data=service.UserResponse}  "Success"
// @Failure      400      {object}  response.Response  "Bad Request - Invalid parameters"
// @Failure      404      {object}  response.Response  "Not Found - User not found"
// @Failure      500      {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users/{id} [put]
func (h *UserHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid user ID")
		return
	}

	var req service.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	user, err := h.userService.Update(c.Request.Context(), uint(id), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, user)
}

// Delete godoc
// @Summary      Delete user
// @Description  Delete a user by ID (soft delete)
// @Tags         Users
// @Produce      json
// @Param        id   path      int  true  "User ID"  minimum(1)
// @Success      200  {object}  response.Response  "Success"
// @Failure      400  {object}  response.Response  "Bad Request - Invalid user ID"
// @Failure      404  {object}  response.Response  "Not Found - User not found"
// @Failure      500  {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users/{id} [delete]
func (h *UserHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.BadRequest(c, "invalid user ID")
		return
	}

	if err := h.userService.Delete(c.Request.Context(), uint(id)); err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, nil)
}

// List godoc
// @Summary      List users
// @Description  Get a paginated list of users with optional filters
// @Tags         Users
// @Produce      json
// @Param        page       query     int     false  "Page number"              default(1)   minimum(1)
// @Param        page_size  query     int     false  "Page size"                default(10)  minimum(1)  maximum(100)
// @Param        keyword    query     string  false  "Search keyword (username/email/nickname)"
// @Param        status     query     int     false  "Filter by status (0=inactive, 1=active)"
// @Param        order_by   query     string  false  "Order by field (id/username/email/created_at/updated_at)"  default(created_at)
// @Param        desc       query     bool    false  "Order descending"         default(true)
// @Success      200        {object}  response.Response{data=response.PageData{list=[]service.UserResponse}}  "Success"
// @Failure      500        {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users [get]
func (h *UserHandler) List(c *gin.Context) {
	var req service.ListUserRequest

	// Parse pagination
	req.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	req.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "10"))

	// Parse filters
	req.Keyword = c.Query("keyword")
	req.OrderBy = c.DefaultQuery("order_by", "created_at")
	req.Desc = c.DefaultQuery("desc", "true") == "true"

	// Parse status (optional)
	if statusStr := c.Query("status"); statusStr != "" {
		status, err := strconv.ParseInt(statusStr, 10, 8)
		if err == nil {
			s := int8(status)
			req.Status = &s
		}
	}

	result, err := h.userService.List(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Page(c, result.List, result.Total, result.Page, result.PageSize)
}

// Search godoc
// @Summary      条件搜索用户
// @Description  根据多个条件组合查询用户列表（不分页）
// @Tags         Users
// @Produce      json
// @Param        username    query     string  false  "精确匹配用户名"
// @Param        email       query     string  false  "精确匹配邮箱"
// @Param        nickname    query     string  false  "模糊匹配昵称"
// @Param        status      query     int     false  "状态筛选 (0=inactive, 1=active)"
// @Param        start_time  query     string  false  "创建时间起始 (格式: 2006-01-02)"
// @Param        end_time    query     string  false  "创建时间截止 (格式: 2006-01-02)"
// @Success      200         {object}  response.Response{data=[]service.UserResponse}  "Success"
// @Failure      500         {object}  response.Response  "Internal Server Error"
// @Router       /api/v1/users/search [get]
func (h *UserHandler) Search(c *gin.Context) {
	var req service.SearchUserRequest

	req.Username = c.Query("username")
	req.Email = c.Query("email")
	req.Nickname = c.Query("nickname")
	req.StartTime = c.Query("start_time")
	req.EndTime = c.Query("end_time")

	if statusStr := c.Query("status"); statusStr != "" {
		status, err := strconv.ParseInt(statusStr, 10, 8)
		if err == nil {
			s := int8(status)
			req.Status = &s
		}
	}

	result, err := h.userService.Search(c.Request.Context(), &req)
	if err != nil {
		handleError(c, err)
		return
	}

	response.Success(c, result)
}

// handleError handles AppError and returns appropriate response
func handleError(c *gin.Context, err error) {
	if appErr, ok := err.(*apperrors.AppError); ok {
		response.ErrorWithCode(c, appErr.HTTPCode, appErr.Code, appErr.Message)
		return
	}
	response.InternalError(c, "internal server error")
}
