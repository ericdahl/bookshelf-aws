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
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/ecd/bookshelf-aws/pkg/auth"
)

const tableName = "books"

// ddbClient is the DynamoDB client.
var ddbClient *dynamodb.Client

// BookUpdateRequest represents the request payload for updating a book.
type BookUpdateRequest struct {
	Title      *string  `json:"title,omitempty"`
	Author     *string  `json:"author,omitempty"`
	Series     *string  `json:"series,omitempty"`
	Status     *string  `json:"status,omitempty"`
	Rating     *int     `json:"rating,omitempty"`
	Review     *string  `json:"review,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	StartedAt  *string  `json:"started_at,omitempty"`
	FinishedAt *string  `json:"finished_at,omitempty"`
	Thumbnail  *string  `json:"thumbnail,omitempty"`
	Type       *string  `json:"type,omitempty"`
	Comments   *string  `json:"comments,omitempty"`
}

// Book represents a book record for DynamoDB.
type Book struct {
	PK         string   `dynamodbav:"PK"`
	SK         string   `dynamodbav:"SK"`
	ID         string   `dynamodbav:"id"`
	Title      string   `dynamodbav:"Title"`
	Author     string   `dynamodbav:"Author"`
	Series     string   `dynamodbav:"Series,omitempty"`
	Status     string   `dynamodbav:"status"`
	Rating     *int     `dynamodbav:"rating,omitempty"`
	Review     string   `dynamodbav:"review,omitempty"`
	Tags       []string `dynamodbav:"tags,omitempty"`
	StartedAt  string   `dynamodbav:"started_at,omitempty"`
	FinishedAt string   `dynamodbav:"finished_at,omitempty"`
	Thumbnail  string   `dynamodbav:"thumbnail,omitempty"`
	Type       string   `dynamodbav:"type,omitempty"`
	Comments   string   `dynamodbav:"comments,omitempty"`
}

// APIBook is the structure for the API response.
type APIBook struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Author     string   `json:"author"`
	Series     string   `json:"series,omitempty"`
	Status     string   `json:"status"`
	Rating     *int     `json:"rating,omitempty"`
	Review     string   `json:"review,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	Thumbnail  string   `json:"thumbnail"`
	Type       string   `json:"type,omitempty"`
	Comments   string   `json:"comments,omitempty"`
}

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
	var updateRequest BookUpdateRequest
	if err := json.Unmarshal([]byte(request.Body), &updateRequest); err != nil {
		slog.Error("Error parsing request body", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusBadRequest,
			Body:       "Invalid request body",
		}, nil
	}

	// Validate status if provided
	if updateRequest.Status != nil {
		validStatuses := map[string]bool{
			"WANT_TO_READ": true,
			"READING":      true,
			"READ":         true,
		}
		if !validStatuses[*updateRequest.Status] {
			return events.APIGatewayProxyResponse{
				StatusCode: http.StatusBadRequest,
				Body:       "Invalid status. Must be one of: WANT_TO_READ, READING, READ",
			}, nil
		}
	}

	// First, get the existing book to ensure it exists and belongs to this user
	tableNameVar := tableName
	getInput := &dynamodb.GetItemInput{
		TableName: &tableNameVar,
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "USER#" + userID},
			"SK": &types.AttributeValueMemberS{Value: "BOOK#" + bookID},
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
	var existingBook Book
	err = attributevalue.UnmarshalMap(getResult.Item, &existingBook)
	if err != nil {
		slog.Error("Error unmarshalling existing book", "error", err, "userID", userID, "bookID", bookID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error",
		}, nil
	}

	// Update the book with new values
	updatedBook := existingBook
	if updateRequest.Title != nil {
		updatedBook.Title = *updateRequest.Title
	}
	if updateRequest.Author != nil {
		updatedBook.Author = *updateRequest.Author
	}
	if updateRequest.Series != nil {
		updatedBook.Series = *updateRequest.Series
	}
	if updateRequest.Status != nil {
		updatedBook.Status = *updateRequest.Status
	}
	if updateRequest.Rating != nil {
		updatedBook.Rating = updateRequest.Rating
	}
	if updateRequest.Review != nil {
		updatedBook.Review = *updateRequest.Review
	}
	if updateRequest.Tags != nil {
		updatedBook.Tags = updateRequest.Tags
	}
	if updateRequest.StartedAt != nil {
		updatedBook.StartedAt = *updateRequest.StartedAt
	}
	if updateRequest.FinishedAt != nil {
		updatedBook.FinishedAt = *updateRequest.FinishedAt
	}
	if updateRequest.Thumbnail != nil {
		updatedBook.Thumbnail = *updateRequest.Thumbnail
	}
	if updateRequest.Type != nil {
		updatedBook.Type = *updateRequest.Type
	}
	if updateRequest.Comments != nil {
		updatedBook.Comments = *updateRequest.Comments
	}

	// Marshal the updated book to DynamoDB attributes
	item, err := attributevalue.MarshalMap(updatedBook)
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
	apiBook := APIBook{
		ID:         updatedBook.ID,
		Title:      updatedBook.Title,
		Author:     updatedBook.Author,
		Series:     updatedBook.Series,
		Status:     updatedBook.Status,
		Rating:     updatedBook.Rating,
		Review:     updatedBook.Review,
		Tags:       updatedBook.Tags,
		StartedAt:  updatedBook.StartedAt,
		FinishedAt: updatedBook.FinishedAt,
		Thumbnail:  updatedBook.Thumbnail,
		Type:       updatedBook.Type,
		Comments:   updatedBook.Comments,
	}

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