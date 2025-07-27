package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/ecd/bookshelf-aws/pkg/auth"
	"github.com/ecd/bookshelf-aws/pkg/models"
)



func HandleRequest(ctx context.Context, request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract user ID from JWT claims
	userID, err := auth.GetUserID(request)
	if err != nil {
		slog.Error("Failed to extract user ID", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Body:       "Unauthorized: Could not extract user ID",
		}, nil
	}

	id := request.PathParameters["id"]
	if id == "" {
		return events.APIGatewayProxyResponse{StatusCode: 400, Body: "book ID is required"}, nil
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		slog.Error("Failed to load AWS configuration", "error", err)
		return events.APIGatewayProxyResponse{StatusCode: 500}, nil
	}

	client := dynamodb.NewFromConfig(cfg)

	pk, sk := models.DynamoDBKeys(userID, id)
	input := &dynamodb.GetItemInput{
		TableName: &[]string{"books"}[0],
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: pk},
			"SK": &types.AttributeValueMemberS{Value: sk},
		},
	}

	result, err := client.GetItem(ctx, input)
	if err != nil {
		slog.Error("Failed to get item from DynamoDB", "error", err, "user_id", userID, "book_id", id)
		return events.APIGatewayProxyResponse{StatusCode: 500}, nil
	}

	if result.Item == nil {
		return events.APIGatewayProxyResponse{StatusCode: 404, Body: "book not found"}, nil
	}

	book, err := models.FromDynamoDBAttributeMap(result.Item)
	if err != nil {
		slog.Error("Failed to unmarshal book data", "error", err, "user_id", userID, "book_id", id)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Internal Server Error"}, nil
	}

	// Create the API response
	apiBook := book.ToAPIResponse()

	body, err := json.Marshal(apiBook)
	if err != nil {
		slog.Error("Failed to marshal book response", "error", err, "user_id", userID, "book_id", id)
		return events.APIGatewayProxyResponse{StatusCode: 500}, nil
	}

	return events.APIGatewayProxyResponse{
		StatusCode: 200,
		Headers:    map[string]string{"Content-Type": "application/json"},
		Body:       string(body),
	}, nil
}

func main() {
	// If the LAMBDA_TASK_ROOT environment variable is not set, we're running locally.
	if os.Getenv("LAMBDA_TASK_ROOT") == "" {
		// Create a dummy request for local testing with a sample book ID.
		request := events.APIGatewayProxyRequest{
			PathParameters: map[string]string{
				"id": "a1b2c3d4-e5f6-7890-1234-567890abcdef", // The Way of Kings ID
			},
		}

		// Call the handler directly.
		response, err := HandleRequest(context.Background(), request)
		if err != nil {
			slog.Error("Handler failed during local execution", "error", err)
			os.Exit(1)
		}

		// Print the response details to stdout.
		fmt.Println("--- Local execution ---")
		fmt.Printf("Status Code: %d\n", response.StatusCode)
		if response.StatusCode == 200 {
			// Pretty print JSON
			var prettyJSON map[string]interface{}
			json.Unmarshal([]byte(response.Body), &prettyJSON)
			prettyBody, _ := json.MarshalIndent(prettyJSON, "", "  ")
			fmt.Println(string(prettyBody))
		} else {
			fmt.Printf("Response Body: %s\n", response.Body)
		}

	} else {
		// Start the Lambda handler in the AWS environment.
		lambda.Start(HandleRequest)
	}
}
