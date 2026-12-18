package middleware

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"aidanwoods.dev/go-paseto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	serviceTokenType = "service"

	// ServiceTokenMetadataKey carries the service token on internal gRPC calls.
	// It is separate from "authorization" so a call can carry both a user
	// token and a service token without one overwriting the other.
	ServiceTokenMetadataKey = "x-service-token"

	// ServiceSocial is the service name the social server signs its calls with.
	ServiceSocial = "social"

	// ServiceNameKey stores the verified caller service name in the context.
	ServiceNameKey ContextKey = "service_name"
)

// ServiceTokenService issues and verifies short-lived tokens that prove an
// internal gRPC call comes from one of our own services.
type ServiceTokenService struct {
	key paseto.V4SymmetricKey
	ttl time.Duration
}

func NewServiceTokenService(hexKey string, ttl time.Duration) (*ServiceTokenService, error) {
	if ttl <= 0 {
		return nil, errors.New("service token ttl must be positive")
	}
	key, err := paseto.V4SymmetricKeyFromHex(hexKey)
	if err != nil {
		return nil, fmt.Errorf("invalid service paseto key: %w", err)
	}
	return &ServiceTokenService{key: key, ttl: ttl}, nil
}

// Issue creates a token for the named calling service.
func (s *ServiceTokenService) Issue(service string) (string, error) {
	if strings.TrimSpace(service) == "" {
		return "", errors.New("service name is required")
	}

	now := time.Now()
	tok := paseto.NewToken()
	tok.SetIssuedAt(now)
	tok.SetNotBefore(now)
	tok.SetExpiration(now.Add(s.ttl))
	tok.SetString("type", serviceTokenType)
	tok.SetString("svc", service)

	return tok.V4Encrypt(s.key, nil), nil
}

// Verify checks a service token and returns the calling service name.
func (s *ServiceTokenService) Verify(raw string) (string, error) {
	parser := paseto.NewParser()
	parser.AddRule(paseto.NotExpired())

	tok, err := parser.ParseV4Local(s.key, raw, nil)
	if err != nil {
		return "", fmt.Errorf("invalid service token: %w", err)
	}

	tokenType, err := tok.GetString("type")
	if err != nil || tokenType != serviceTokenType {
		return "", errors.New("wrong token type")
	}

	service, err := tok.GetString("svc")
	if err != nil || service == "" {
		return "", errors.New("token missing svc")
	}

	return service, nil
}

// GRPCServiceAuthForMethods requires a valid service token on the listed
// full method names, and only from the services allowed for that method.
// Methods not in rules pass through untouched.
func GRPCServiceAuthForMethods(verifier *ServiceTokenService, rules map[string][]string) grpc.UnaryServerInterceptor {
	allowed := make(map[string]map[string]struct{}, len(rules))
	for method, services := range rules {
		set := make(map[string]struct{}, len(services))
		for _, svc := range services {
			set[svc] = struct{}{}
		}
		allowed[method] = set
	}

	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		services, protected := allowed[info.FullMethod]
		if !protected {
			return handler(ctx, req)
		}

		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get(ServiceTokenMetadataKey)
		if len(values) == 0 || values[0] == "" {
			return nil, status.Error(codes.Unauthenticated, "service token is missing")
		}

		service, err := verifier.Verify(values[0])
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "invalid service token")
		}

		if _, ok := services[service]; !ok {
			return nil, status.Error(codes.PermissionDenied, "service is not allowed to call this method")
		}

		return handler(context.WithValue(ctx, ServiceNameKey, service), req)
	}
}

// ServiceCredentials attaches a service token to every outgoing gRPC call.
// The token is cached and re-issued shortly before it expires.
type ServiceCredentials struct {
	issuer  *ServiceTokenService
	service string

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

func NewServiceCredentials(issuer *ServiceTokenService, service string) *ServiceCredentials {
	return &ServiceCredentials{issuer: issuer, service: service}
}

func (c *ServiceCredentials) GetRequestMetadata(ctx context.Context, uri ...string) (map[string]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// refresh when less than 20% of the lifetime is left
	if c.token == "" || time.Until(c.expiresAt) < c.issuer.ttl/5 {
		token, err := c.issuer.Issue(c.service)
		if err != nil {
			return nil, err
		}
		c.token = token
		c.expiresAt = time.Now().Add(c.issuer.ttl)
	}

	return map[string]string{ServiceTokenMetadataKey: c.token}, nil
}

// RequireTransportSecurity is false because services talk over a private
// network in local/compose setups. Put TLS in front for public networks.
func (c *ServiceCredentials) RequireTransportSecurity() bool {
	return false
}
