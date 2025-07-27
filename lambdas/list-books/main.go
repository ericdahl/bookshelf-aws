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
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/ecd/bookshelf-aws/pkg/auth"
	"github.com/ecd/bookshelf-aws/pkg/models"
)

const tableName = "books"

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

	status, statusOK := request.QueryStringParameters["status"]
	tableNameVar := tableName
	userPK := models.UserPK(userID)

	var books []models.Book

	if statusOK {
		// If status is provided, we need to query the user's books and filter by status
		// Since we changed the data model, we query by PK and filter by status
		queryInput := &dynamodb.QueryInput{
			TableName:              &tableNameVar,
			KeyConditionExpression: aws.String("PK = :pk"),
			FilterExpression:       aws.String("#status = :status"),
			ExpressionAttributeNames: map[string]string{
				"#status": "status",
			},
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":pk":     &types.AttributeValueMemberS{Value: userPK},
				":status": &types.AttributeValueMemberS{Value: status},
			},
		}

		var queryOutput *dynamodb.QueryOutput
		queryOutput, err = ddbClient.Query(context.TODO(), queryInput)
		if err != nil {
			slog.Error("Error querying DynamoDB", "error", err)
		}
		if err == nil {
			slog.Debug("DynamoDB items retrieved", "items", queryOutput.Items)
			books, err = models.FromDynamoDBAttributeMapList(queryOutput.Items)
			if err != nil {
				slog.Error("Error unmarshalling items", "error", err)
			}
		}
	} else {
		// If no status parameter, query all books for this user
		queryInput := &dynamodb.QueryInput{
			TableName:              &tableNameVar,
			KeyConditionExpression: aws.String("PK = :pk"),
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":pk": &types.AttributeValueMemberS{Value: userPK},
			},
		}

		var queryOutput *dynamodb.QueryOutput
		queryOutput, err = ddbClient.Query(context.TODO(), queryInput)
		if err == nil {
			books, err = models.FromDynamoDBAttributeMapList(queryOutput.Items)
		}
	}

	if err != nil {
		slog.Error("Error processing DynamoDB request", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       "Internal Server Error: Could not process book data",
		}, nil
	}

	if statusOK && len(books) == 0 {
		body, _ := json.Marshal([]models.APIResponse{})
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusOK,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: string(body),
		}, nil
	}

	// Map to API response structure
	apiBooks := models.ToAPIResponseList(books)

	body, err := json.Marshal(apiBooks)
	if err != nil {
		slog.Error("Error marshalling JSON", "error", err)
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
		request := events.APIGatewayProxyRequest{}

		// Call the handler directly.
		response, err := handler(request)
		if err != nil {
			slog.Error("FATAL: handler failed", "error", err)
			os.Exit(1)
		}

		// Print the response body to stdout.
		fmt.Println("--- Local execution ---")
		// pretty print json
		var prettyJSON []map[string]interface{}
		json.Unmarshal([]byte(response.Body), &prettyJSON)
		prettyBody, _ := json.MarshalIndent(prettyJSON, "", "  ")
		fmt.Println(string(prettyBody))

	} else {
		// Start the Lambda handler in the AWS environment.
		lambda.Start(handler)
	}
}
