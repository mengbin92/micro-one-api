package service

import (
	"context"
	stderrors "errors"
	"net"
	"strings"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	commonv1 "micro-one-api/api/common/v1"
	identityv1 "micro-one-api/api/identity/v1"
	"micro-one-api/app/identity/internal/biz"
	"micro-one-api/domain/authorization"
	"micro-one-api/pkg/errors"
	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/routingdto"
	"micro-one-api/platform/security/serviceidentity"
)

// IdentityService is the transport layer entry for identity-service.
type IdentityService struct {
	identityv1.UnimplementedIdentityServiceServer
	uc *biz.IdentityUsecase
}

type operatorCredentialKey struct{}

// WithOperatorCredential carries the caller's end-user session credential
// across the identity transport boundary. It is populated only by the
// authenticated admin-api path and is never accepted from a public request
// field.
func WithOperatorCredential(ctx context.Context, credential string, system bool) context.Context {
	return authorization.WithCredential(context.WithValue(context.WithValue(ctx, operatorCredentialKey{}, credential), operatorSystemKey{}, system), credential)
}

type operatorSystemKey struct{}

func operatorCredential(ctx context.Context) (string, bool) {
	credential, _ := ctx.Value(operatorCredentialKey{}).(string)
	system, _ := ctx.Value(operatorSystemKey{}).(bool)
	return credential, system
}

func NewIdentityService(uc *biz.IdentityUsecase) *IdentityService {
	return &IdentityService{uc: uc}
}

func (s *IdentityService) ValidateTokenModel(ctx context.Context, token, clientIP string) (*biz.Token, error) {
	return s.uc.ValidateToken(ctx, token, clientIP)
}

func (s *IdentityService) GetAuthSnapshotModel(ctx context.Context, token, clientIP string) (*biz.AuthSnapshot, error) {
	return s.uc.GetAuthSnapshot(ctx, token, clientIP)
}

func (s *IdentityService) GetUserModel(ctx context.Context, userID int64) (*biz.User, error) {
	return s.uc.GetUser(ctx, userID)
}

func (s *IdentityService) ValidateToken(ctx context.Context, req *identityv1.ValidateTokenRequest) (*identityv1.ValidateTokenReply, error) {
	mode, err := s.uc.AuthorizationMode(ctx)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	if mode == "iam" && !serviceidentity.HasSystemCapability(ctx, identityv1.IdentityService_ValidateToken_FullMethodName) {
		return nil, status.Error(codes.PermissionDenied, "dedicated token verification capability required")
	}
	user, err := s.uc.ValidateSessionToken(ctx, req.Token)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.ValidateTokenReply{
		Valid:   true,
		UserId:  user.ID,
		TokenId: 0,
		Message: "ok",
	}, nil
}

func (s *IdentityService) GetAuthSnapshot(ctx context.Context, req *identityv1.GetAuthSnapshotRequest) (*identityv1.GetAuthSnapshotReply, error) {
	mode, err := s.uc.AuthorizationMode(ctx)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	if mode == "iam" && !serviceidentity.HasSystemCapability(ctx, identityv1.IdentityService_GetAuthSnapshot_FullMethodName) {
		return nil, status.Error(codes.PermissionDenied, "dedicated token verification capability required")
	}
	snapshot, err := s.uc.GetAuthSnapshot(ctx, req.Token, req.ClientIp)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.GetAuthSnapshotReply{
		RoutingFacts:          routingdto.FactsToProto(snapshot.RoutingFacts),
		RoutingContextVersion: routingFactsVersion(snapshot.RoutingFacts != nil),
		UserId:                snapshot.UserID,
		TokenId:               snapshot.TokenID,
		TokenName:             snapshot.TokenName,
		Group:                 snapshot.Group,
		AllowedModels:         snapshot.AllowedModels,
		UserEnabled:           snapshot.UserEnabled,
		TokenEnabled:          snapshot.TokenEnabled,
	}, nil
}

func routingFactsVersion(present bool) int32 {
	if present {
		return 2
	}
	return 0
}

func (s *IdentityService) GetUser(ctx context.Context, req *identityv1.GetUserRequest) (*identityv1.GetUserReply, error) {
	ctx, err := s.managedIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	user, err := s.uc.GetManagedUser(ctx, req.UserId)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.GetUserReply{
		User: &commonv1.UserInfo{
			Id:                    user.ID,
			Username:              user.Username,
			DisplayName:           user.DisplayName,
			Email:                 user.Email,
			ContactFieldsVisible:  user.ContactFieldsVisible,
			Group:                 user.Group,
			Status:                user.Status,
			Role:                  user.Role,
			AuthorizationRevision: user.AuthorizationRevision, AuthorizationPolicyRevision: user.AuthorizationPolicyRevision,
		},
	}, nil
}

func (s *IdentityService) Login(ctx context.Context, req *identityv1.LoginRequest) (*identityv1.LoginResponse, error) {
	user, token, err := s.uc.Login(ctx, req.Username, req.Password, clientIPFromGRPC(ctx))
	var mfa *biz.MFARequired
	if stderrors.As(err, &mfa) {
		return &identityv1.LoginResponse{Success: true, MfaRequired: true, Challenge: mfa.Challenge}, nil
	}
	if stderrors.Is(err, biz.ErrIAMDependencyUnavailable) || stderrors.Is(err, biz.ErrMFAUnavailable) || stderrors.Is(err, biz.ErrChallengeUnavailable) {
		return nil, status.Error(codes.Unavailable, "login temporarily unavailable")
	}
	if err != nil {
		return &identityv1.LoginResponse{
			Success: false,
			Message: "invalid credentials",
		}, nil
	}
	return &identityv1.LoginResponse{
		Success: true,
		Message: "ok",
		Token:   token,
		UserId:  user.ID,
	}, nil
}

// clientIPFromGRPC extracts the client IP from gRPC metadata or the peer
// address. It checks the x-forwarded-for metadata header first (set by
// reverse proxies / admin-api proxies), then falls back to the gRPC peer
// address. Returns "" when no IP can be determined.
func clientIPFromGRPC(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get("x-forwarded-for"); len(vals) > 0 {
			if first, _, _ := strings.Cut(vals[0], ","); strings.TrimSpace(first) != "" {
				return strings.TrimSpace(first)
			}
		}
		if vals := md.Get("x-real-ip"); len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
			return strings.TrimSpace(vals[0])
		}
	}
	if pr, ok := peer.FromContext(ctx); ok && pr.Addr != nil {
		if host, _, err := net.SplitHostPort(pr.Addr.String()); err == nil && host != "" {
			return host
		}
		return pr.Addr.String()
	}
	return ""
}

func (s *IdentityService) Register(ctx context.Context, req *identityv1.RegisterRequest) (*identityv1.RegisterResponse, error) {
	user, err := s.uc.Register(ctx, req.Username, req.Password, req.Email, req.Group)
	if err != nil {
		return &identityv1.RegisterResponse{
			Success: false,
			Message: "registration failed",
		}, nil
	}
	return &identityv1.RegisterResponse{
		Success: true,
		Message: "ok",
		UserId:  user.ID,
	}, nil
}

func (s *IdentityService) CreateAccessToken(ctx context.Context, req *identityv1.CreateAccessTokenRequest) (*identityv1.CreateAccessTokenResponse, error) {
	if err := s.intrinsicUserContext(ctx, req.UserId); err != nil {
		return nil, err
	}
	token, err := s.uc.CreateAccessToken(ctx, req.UserId, req.Name, req.Models, req.ExpireAt, biz.CreateAccessTokenOptions{UnlimitedQuota: true, RoutingMode: req.RoutingMode, RoutingGroupID: req.RoutingGroupId, RoutingGroupIDs: req.RoutingGroupIds})
	if err != nil {
		var domainErr *kerrors.Error
		if stderrors.As(err, &domainErr) {
			return nil, mapIdentityErrorToGRPC(err)
		}
		return &identityv1.CreateAccessTokenResponse{
			Success: false,
			Message: "failed to create access token",
		}, nil
	}
	return &identityv1.CreateAccessTokenResponse{
		Success: true,
		Message: "ok",
		Token:   token.Key,
		TokenId: token.ID,
	}, nil
}

func (s *IdentityService) CreateRestrictedRoutingToken(ctx context.Context, req *identityv1.CreateRestrictedRoutingTokenRequest) (*identityv1.CreateAccessTokenResponse, error) {
	raw, err := securityCredential(ctx)
	if err != nil {
		return nil, err
	}
	const method = identityv1.IdentityService_CreateRestrictedRoutingToken_FullMethodName
	if serviceidentity.RPCMethod(ctx) != method || !serviceidentity.FromContext(ctx).CanCall(method) {
		return nil, status.Error(codes.PermissionDenied, "dedicated caller required")
	}
	if req.GetUserId() <= 0 {
		return nil, mapIdentityErrorToGRPC(biz.ErrRestrictedRoutingTokenInvalid)
	}
	user, err := s.uc.ValidateSessionToken(ctx, raw)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	if user.ID != req.GetUserId() {
		return nil, status.Error(codes.PermissionDenied, "self operation only")
	}
	token, err := s.uc.CreateRestrictedRoutingToken(ctx, user.ID, req.GetName(), req.GetRoutingGroupId(), req.GetModels(), req.GetExpireAt(), req.GetRemainQuota())
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.CreateAccessTokenResponse{Success: true, Message: "ok", Token: token.Key, TokenId: token.ID}, nil
}

func (s *IdentityService) ListUsers(ctx context.Context, req *identityv1.ListUsersRequest) (*identityv1.ListUsersResponse, error) {
	ctx, err := s.managedIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	users, total, err := s.uc.ListManagedUsers(ctx, req.Page, req.PageSize, req.Keyword, req.Group, req.Status)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	result := make([]*commonv1.UserInfo, len(users))
	for i, u := range users {
		result[i] = &commonv1.UserInfo{
			Id:                    u.ID,
			Username:              u.Username,
			DisplayName:           u.DisplayName,
			Email:                 u.Email,
			ContactFieldsVisible:  u.ContactFieldsVisible,
			Group:                 u.Group,
			Status:                u.Status,
			Role:                  u.Role,
			AuthorizationRevision: u.AuthorizationRevision, AuthorizationPolicyRevision: u.AuthorizationPolicyRevision,
		}
	}
	return &identityv1.ListUsersResponse{
		Users: result,
		Total: total,
	}, nil
}

func (s *IdentityService) CreateUser(ctx context.Context, req *identityv1.CreateUserRequest) (*identityv1.CreateUserResponse, error) {
	ctx, err := s.managedIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	user, err := s.uc.CreateManagedUser(ctx, biz.ManagedUserCreate{Username: req.Username, DisplayName: req.DisplayName, Email: req.Email, Password: req.Password, Group: req.Group, ExpectedPolicyRevision: req.ExpectedPolicyRevision, Reason: req.Reason})
	if err != nil {
		applogger.Log.Warn("CreateUser failed", zap.Error(err))
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.CreateUserResponse{
		Success: true,
		Message: "ok",
		UserId:  user.ID,
	}, nil
}

func (s *IdentityService) UpdateUser(ctx context.Context, req *identityv1.UpdateUserRequest) (*identityv1.UpdateUserResponse, error) {
	ctx, err := s.managedIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	patch := biz.ManagedUserPatch{DisplayName: req.DisplayName, Email: req.Email, Group: req.Group, Status: req.Status, Password: req.Password, ExpectedRevision: req.ExpectedRevision, ExpectedPolicyRevision: req.ExpectedPolicyRevision, Reason: req.Reason}
	if req.UpdateMask != nil {
		patch.Fields = req.UpdateMask.Paths
	}
	err = s.uc.UpdateManagedUser(ctx, req.UserId, patch)
	if err != nil {
		applogger.Log.Warn("UpdateUser failed", zap.Error(err))
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.UpdateUserResponse{
		Success: true,
		Message: "ok",
	}, nil
}

func (s *IdentityService) DeleteUser(ctx context.Context, req *identityv1.DeleteUserRequest) (*identityv1.DeleteUserResponse, error) {
	ctx, err := s.managedIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	err = s.uc.DeleteManagedUser(ctx, req.UserId, req.ExpectedRevision, req.ExpectedPolicyRevision, req.Reason)
	if err != nil {
		applogger.Log.Warn("DeleteUser failed", zap.Error(err))
		return nil, mapIdentityErrorToGRPC(err)
	}
	return &identityv1.DeleteUserResponse{
		Success: true,
		Message: "ok",
	}, nil
}

// serviceCallerKey marks a context as originating from a caller that
// presented a valid SERVICE_TOKEN (validated by the gRPC interceptor in
// internal/server/grpc.go). Its presence means the request is a trusted
// in-cluster service call, not an unauthenticated network request. Sensitive
// handlers additionally validate their end-user/operator credential.
type serviceCallerKey struct{}

// ServiceAuthenticatedContext stamps the service-caller marker into the
// context. It is called by the gRPC service-token interceptor after
// successful token validation so downstream handlers know the caller is a
// trusted service.
func ServiceAuthenticatedContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, serviceCallerKey{}, true)
}

// isServiceAuthenticated reports whether the context carries the
// service-caller marker (i.e. the request passed the service-token
// interceptor). When false the caller did not present a valid SERVICE_TOKEN.
func isServiceAuthenticated(ctx context.Context) bool {
	v, _ := ctx.Value(serviceCallerKey{}).(bool)
	return v
}

// ErrUnauthenticatedService is returned by handlers that require a valid
// service token or operator credential is absent or invalid.
var ErrUnauthenticatedService = status.Error(codes.Unauthenticated, "service token required")

func (s *IdentityService) SetUserRole(ctx context.Context, req *identityv1.SetUserRoleRequest) (*identityv1.SetUserRoleResponse, error) {
	// Require both service authentication and an independently validated
	// operator credential. The request field is only an identifier and never
	// establishes the caller's identity.
	if !isServiceAuthenticated(ctx) {
		return nil, ErrUnauthenticatedService
	}

	credential, system := operatorCredential(ctx)
	if credential == "" {
		return nil, ErrUnauthenticatedService
	}
	var operator *biz.User
	if system {
		if req.OperatorUserId != 0 {
			return nil, ErrUnauthenticatedService
		}
	} else if req.OperatorUserId > 0 {
		claimsUser, err := s.uc.ValidateSessionToken(ctx, credential)
		if err != nil || claimsUser.ID != req.OperatorUserId {
			return nil, ErrUnauthenticatedService
		}
		op, err := s.uc.GetUser(ctx, req.OperatorUserId)
		if err != nil {
			applogger.Log.Warn("SetUserRole operator lookup failed", zap.Error(err))
			return &identityv1.SetUserRoleResponse{
				Success: false,
				Message: "operator not found",
			}, nil
		}
		operator = op
	} else {
		return nil, ErrUnauthenticatedService
	}
	// operator == nil is only reachable here when the caller is
	// service-authenticated, the ADMIN_TOKEN was independently validated, and
	// OperatorUserId == 0. The persistent A4 runtime rejects this legacy
	// system-level role mutation; credential rescue has a dedicated usecase.
	// Explicit memory development mode keeps its compatibility behavior.
	user, err := s.uc.SetRole(ctx, operator, req.UserId, req.Role)
	if err != nil {
		applogger.Log.Warn("SetUserRole failed", zap.Error(err))
		return &identityv1.SetUserRoleResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}
	return &identityv1.SetUserRoleResponse{
		Success: true,
		Message: "ok",
		Role:    user.Role,
	}, nil
}

// ConsumeTokenQuota deducts the given amount from a token's remaining quota
// and marks it exhausted when it reaches zero. Called by relay-gateway after
// billing settles so per-key quota limits are enforced (review High #5).
func (s *IdentityService) ConsumeTokenQuota(ctx context.Context, req *identityv1.ConsumeTokenQuotaRequest) (*identityv1.ConsumeTokenQuotaReply, error) {
	mode, err := s.uc.AuthorizationMode(ctx)
	if err != nil {
		return nil, mapIdentityErrorToGRPC(err)
	}
	if mode == "iam" && !serviceidentity.HasSystemCapability(ctx, identityv1.IdentityService_ConsumeTokenQuota_FullMethodName) {
		return nil, status.Error(codes.PermissionDenied, "dedicated quota settlement capability required")
	}
	if !isServiceAuthenticated(ctx) {
		return nil, ErrUnauthenticatedService
	}
	if req.TokenId <= 0 || req.Amount <= 0 {
		return &identityv1.ConsumeTokenQuotaReply{
			Success: false,
			Message: "invalid token_id or amount",
		}, nil
	}
	remaining, err := s.uc.ConsumeTokenQuotaWithDedupe(ctx, req.UserId, req.TokenId, req.Amount, req.ReservationId)
	if err != nil {
		if req.ReservationId != "" {
			if stderrors.Is(err, biz.ErrTokenNotFound) {
				return nil, biz.ErrQuotaTargetMissing
			}
			if stderrors.Is(err, biz.ErrQuotaReceiptConflict) {
				return nil, err
			}
		}
		applogger.Log.Warn("ConsumeTokenQuota failed", zap.Error(err))
		return &identityv1.ConsumeTokenQuotaReply{
			Success: false,
			Message: err.Error(),
		}, nil
	}
	return &identityv1.ConsumeTokenQuotaReply{
		Success:   true,
		Remaining: remaining,
		Message:   "ok",
	}, nil
}

func mapIdentityErrorToGRPC(err error) error {
	if err == nil {
		return nil
	}
	if stderrors.Is(err, biz.ErrSessionRevoked) {
		return biz.IAMDecisionError(authorization.Decision{Reason: "SESSION_INVALID"})
	}
	// New domain errors already implement GRPCStatus with their typed reason.
	// Preserve those details instead of flattening migration/capability errors.
	var domainErr *kerrors.Error
	if stderrors.As(err, &domainErr) {
		return domainErr
	}

	mappedErr := errors.MapIdentityError(err)
	if structuredErr, ok := mappedErr.(*errors.Error); ok {
		var code codes.Code
		var message string
		switch structuredErr.Reason {
		// Genuine authentication failures: the credential is missing,
		// invalid, expired, or not found. These map to gRPC Unauthenticated
		// → HTTP 401.
		case errors.ReasonUnauthorized,
			errors.ReasonTokenExpired,
			errors.ReasonTokenNotFound,
			errors.ReasonUserNotFound:
			code = codes.Unauthenticated
			message = "authentication failed"
		// Token disabled is a policy decision, not a credential problem, so
		// it is forbidden (403) rather than unauthenticated.
		case errors.ReasonTokenDisabled:
			code = codes.PermissionDenied
			message = "token disabled"
		// Token subnet restriction violated: the credential is valid but
		// the source IP is not allowed.
		case errors.ReasonTokenSubnetViolation:
			code = codes.PermissionDenied
			message = "token subnet restriction violated"
		// Token quota exhausted: the credential is valid but the per-key
		// budget is spent. This is NOT an auth failure — mapping it to
		// NotFound/401 (the old behaviour) misled clients like cc-switch
		// into treating a valid key as wrong.
		case errors.ReasonTokenExhausted:
			code = codes.ResourceExhausted
			message = "token quota exhausted"
		case errors.ReasonUserDisabled,
			errors.ReasonModelForbidden:
			code = codes.PermissionDenied
			message = "permission denied"
		case errors.ReasonQuotaNotEnough:
			code = codes.ResourceExhausted
			message = "quota exhausted"
		default:
			code = codes.Internal
			message = "internal error"
		}
		applogger.Log.Warn("identity error", zap.String("reason", string(structuredErr.Reason)), zap.Error(err))
		return status.Error(code, message)
	}

	applogger.Log.Warn("unexpected identity error", zap.Error(err))
	return status.Error(codes.Internal, "internal error")
}
