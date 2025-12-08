package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "my-project/api/proto/user/v1"
	"my-project/internal/service"
)

// Ensure UserRPCServer implements userv1.UserServiceServer
var _ userv1.UserServiceServer = (*UserRPCServer)(nil)

// UserRPCServer 用户gRPC服务实现
type UserRPCServer struct {
	userv1.UnimplementedUserServiceServer
	userService *service.UserService
}

// NewUserRPCServer 创建用户gRPC服务
func NewUserRPCServer(userService *service.UserService) *UserRPCServer {
	return &UserRPCServer{
		userService: userService,
	}
}

// GetUser 获取用户信息
func (s *UserRPCServer) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	if req.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "user id is required")
	}

	user, err := s.userService.GetByID(ctx, uint(req.Id))
	if err != nil {
		return nil, status.Error(codes.NotFound, "user not found")
	}

	return &userv1.GetUserResponse{
		User: toProtoUser(user),
	}, nil
}

// GetUsers 批量获取用户信息
func (s *UserRPCServer) GetUsers(ctx context.Context, req *userv1.GetUsersRequest) (*userv1.GetUsersResponse, error) {
	if len(req.Ids) == 0 {
		return &userv1.GetUsersResponse{Users: []*userv1.User{}}, nil
	}

	ids := make([]uint, len(req.Ids))
	for i, id := range req.Ids {
		ids[i] = uint(id)
	}

	users, err := s.userService.GetByIDs(ctx, ids)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get users")
	}

	protoUsers := make([]*userv1.User, len(users))
	for i, user := range users {
		protoUsers[i] = toProtoUser(user)
	}

	return &userv1.GetUsersResponse{Users: protoUsers}, nil
}

// SearchUsers 搜索用户
func (s *UserRPCServer) SearchUsers(ctx context.Context, req *userv1.SearchUsersRequest) (*userv1.SearchUsersResponse, error) {
	searchReq := &service.SearchUserRequest{
		Username:  req.Username,
		Email:     req.Email,
		Nickname:  req.Nickname,
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
	}

	if req.Status != nil {
		statusVal := int8(*req.Status)
		searchReq.Status = &statusVal
	}

	users, err := s.userService.Search(ctx, searchReq)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to search users")
	}

	protoUsers := make([]*userv1.User, len(users))
	for i, user := range users {
		protoUsers[i] = toProtoUser(user)
	}

	return &userv1.SearchUsersResponse{Users: protoUsers}, nil
}

// CreateUser 创建用户
func (s *UserRPCServer) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.CreateUserResponse, error) {
	if req.Username == "" || req.Email == "" || req.Password == "" {
		return nil, status.Error(codes.InvalidArgument, "username, email and password are required")
	}

	createReq := &service.RegisterRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
		Nickname: req.Nickname,
	}

	user, err := s.userService.Register(ctx, createReq)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &userv1.CreateUserResponse{
		User: toProtoUser(user),
	}, nil
}

// UpdateUser 更新用户
func (s *UserRPCServer) UpdateUser(ctx context.Context, req *userv1.UpdateUserRequest) (*userv1.UpdateUserResponse, error) {
	if req.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "user id is required")
	}

	updateReq := &service.UpdateUserRequest{}
	if req.Nickname != nil {
		updateReq.Nickname = *req.Nickname
	}
	if req.Avatar != nil {
		updateReq.Avatar = *req.Avatar
	}

	user, err := s.userService.Update(ctx, uint(req.Id), updateReq)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &userv1.UpdateUserResponse{
		User: toProtoUser(user),
	}, nil
}

// toProtoUser 转换为proto User
func toProtoUser(user *service.UserResponse) *userv1.User {
	return &userv1.User{
		Id:        uint64(user.ID),
		Username:  user.Username,
		Email:     user.Email,
		Nickname:  user.Nickname,
		Avatar:    user.Avatar,
		Status:    int32(user.Status),
		CreatedAt: user.CreatedAt,
	}
}
