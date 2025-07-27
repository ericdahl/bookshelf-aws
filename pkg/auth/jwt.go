package auth

import (
	"fmt"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
)

// GetUserID extracts the user ID from the JWT claims in the request context
func GetUserID(request events.APIGatewayProxyRequest) (string, error) {
	// For HTTP API with JWT authorizer, the claims are nested under jwt.claims
	jwt, ok := request.RequestContext.Authorizer["jwt"].(map[string]interface{})
	if !ok {
		slog.Warn("No JWT found in authorizer context", "authorizer_context", request.RequestContext.Authorizer)
		return "", fmt.Errorf("no jwt found in authorizer context")
	}
	
	claims, ok := jwt["claims"].(map[string]interface{})
	if !ok {
		slog.Warn("No claims found in JWT context", "jwt_context", jwt)
		return "", fmt.Errorf("no claims found in jwt context")
	}
	
	// Try accessing the 'sub' claim first (standard JWT subject claim)
	if sub, ok := claims["sub"].(string); ok {
		slog.Debug("Found user ID in 'sub' claim", "user_id", sub)
		return sub, nil
	}
	
	// Try cognito:username as fallback
	if cognitoUsername, ok := claims["cognito:username"].(string); ok {
		slog.Debug("Found user ID in 'cognito:username' claim", "user_id", cognitoUsername)
		return cognitoUsername, nil
	}
	
	// Debug: log the actual claims structure if we can't find the user ID
	slog.Error("No user ID found in JWT claims", "claims", claims)
	
	return "", fmt.Errorf("no user ID found in JWT claims")
}