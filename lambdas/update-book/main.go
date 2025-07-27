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

// ddbClient is the DynamoDB client.
var ddbClient *dynamodb.Client

func init() {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		slog.Error("unable to load SDK config", "error", err)
		os.Exit(1)
	}
	ddbClient = dynamodb.NewFromConfig(cfg)
}


// handler is the Lambda function handler.
func handler(request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract user ID from JWT claims
	userID, err := auth.GetUserID(request)
	if err != nil {
		slog.Error("Error extracting user ID", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Body:       "Unauthorized: Could not extract user ID",
		}, nil
	}

	// Get the book ID from path parameters
	bookID := request.PathParameters["id"]
	if bookID == "" {
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusBadRequest,
			Body:       "Book ID is required",
		}, nil
	}

	// Parse the request body
	var updateRequest models.UpdateRequest
	if err := json.Unmarshal([]byte(request.Body), &updateRequest); err != nil {
		slog.Error("Error parsing request body", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusBadRequest,
			Body:       "Invalid request body",
		}, nil
	}


	// First, get the existing book to ensure it exists and belongs to this user
	tableNameVar := "books"
	pk, sk := models.DynamoDBKeys(userID, bookID)
	getInput := &dynamodb.GetItemInput{
		TableName: &tableNameVar,
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: pk},
			"SK": &types.AttributeValueMemberS{Value: sk},
		},
	}

	getResult, err := ddbClient.GetItem(context.TODO(), getInput)
	if err != nil {
		slog.Error("Error getting item from DynamoDB", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	if getResult.Item == nil {
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusNotFound,
			Body:       "Book not found",
		}, nil
	}

	// Unmarshal existing book
	existingBook, err := models.FromDynamoDBAttributeMap(getResult.Item)
	if err != nil {
		slog.Error("Error unmarshalling existing book", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	// Update the book with new values
	if err := existingBook.ApplyUpdate(updateRequest); err != nil {
		slog.Error("Error validating update request", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusBadRequest,
			Body:       err.Error(),
		}, nil
	}

	// Marshal the updated book to DynamoDB attributes
	item, err := existingBook.DynamoDBAttributeMap()
	if err != nil {
		slog.Error("Error marshalling updated book to DynamoDB attributes", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	// Put the updated item in DynamoDB
	putInput := &dynamodb.PutItemInput{
		TableName: &tableNameVar,
		Item:      item,
	}

	_, err = ddbClient.PutItem(context.TODO(), putInput)
	if err != nil {
		slog.Error("Error putting updated item to DynamoDB", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	// Create the API response
	apiBook := existingBook.ToAPIResponse()

	body, err := json.Marshal(apiBook)
	if err != nil {
		slog.Error("Error marshalling JSON", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	return events.APIGatewayProxyResponse{
		StatusCode: http.StatusOK,
		Headers: map[string]string{
			"Content-Type": "application/json",
		},
		Body: string(body),
	}, nil
}

func main() {
	// If the LAMBDA_TASK_ROOT environment variable is not set, we're running locally.
	if os.Getenv("LAMBDA_TASK_ROOT") == "" {
		// Create a dummy request for local testing.
		request := events.APIGatewayProxyRequest{
			PathParameters: map[string]string{
				"id": "a1b2c3d4-e5f6-7890-1234-567890abcdef", // The Way of Kings ID
			},
			Body: `{
				"rating": 8,
				"review": "Updated review after local testing",
				"status": "READ"
			}`,
		}

		// Call the handler directly.
		response, err := handler(request)
		if err != nil {
			slog.Error("handler failed", "error", err)
			os.Exit(1)
		}

		// Print the response details to stdout.
		fmt.Println("--- Local execution ---")
		fmt.Printf("Status Code: %d\n", response.StatusCode)
		if response.StatusCode == http.StatusOK {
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
		lambda.Start(handler)
	}
} 