package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/ecd/bookshelf-aws/pkg/auth"
	"github.com/ecd/bookshelf-aws/pkg/models"
	"github.com/jung-kurt/gofpdf"
)

const tableName = "books"

var (
	ddbClient  *dynamodb.Client
	s3Client   *s3.Client
	bucketName = os.Getenv("EXPORTS_BUCKET_NAME")
)

type ExportRequest struct {
	Format  string            `json:"format"`
	Filters map[string]string `json:"filters,omitempty"`
}

type ExportResponse struct {
	DownloadURL string `json:"download_url"`
	Format      string `json:"format"`
	Filename    string `json:"filename"`
	ExpiresAt   string `json:"expires_at"`
}

func init() {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		slog.Error("unable to load SDK config", "error", err)
		os.Exit(1)
	}
	ddbClient = dynamodb.NewFromConfig(cfg)
	s3Client = s3.NewFromConfig(cfg)
}

func getAllUserBooks(ctx context.Context, userID string, filters map[string]string) ([]models.Book, error) {
	userPK := models.UserPK(userID)

	queryInput := &dynamodb.QueryInput{
		TableName:              aws.String(tableName),
		KeyConditionExpression: aws.String("PK = :pk"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": &types.AttributeValueMemberS{Value: userPK},
		},
	}

	// Apply status filter if provided
	if status, exists := filters["status"]; exists {
		queryInput.FilterExpression = aws.String("#status = :status")
		queryInput.ExpressionAttributeNames = map[string]string{
			"#status": "status",
		}
		queryInput.ExpressionAttributeValues[":status"] = &types.AttributeValueMemberS{Value: status}
	}

	result, err := ddbClient.Query(ctx, queryInput)
	if err != nil {
		return nil, fmt.Errorf("failed to query books: %v", err)
	}

	books, err := models.FromDynamoDBAttributeMapList(result.Items)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal books: %v", err)
	}

	return books, nil
}

func generateCSV(books []models.Book) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	// Write header
	header := []string{
		"Title", "Author", "Series", "Status", "Rating",
		"Started Date", "Finished Date", "Tags", "Type",
		"Review", "Comments", "Thumbnail",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	// Write data rows
	for _, book := range books {
		rating := ""
		if book.Rating != nil {
			rating = strconv.Itoa(*book.Rating)
		}

		tags := strings.Join(book.Tags, "; ")

		record := []string{
			book.Title,
			book.Author,
			book.Series,
			book.Status,
			rating,
			book.StartedAt,
			book.FinishedAt,
			tags,
			book.Type,
			book.Review,
			book.Comments,
			book.Thumbnail,
		}

		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	return buf.Bytes(), writer.Error()
}

func generateJSON(books []models.Book) ([]byte, error) {
	return json.MarshalIndent(books, "", "  ")
}

func generatePDF(books []models.Book) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	// Add title
	pdf.SetFont("Arial", "B", 20)
	pdf.Cell(190, 12, "My Bookshelf")
	pdf.Ln(20)

	// Add metadata
	pdf.SetFont("Arial", "", 10)
	pdf.Cell(190, 8, fmt.Sprintf("Exported on: %s", time.Now().Format("January 2, 2006")))
	pdf.Ln(8)
	pdf.Cell(190, 8, fmt.Sprintf("Total books: %d", len(books)))
	pdf.Ln(15)

	// Group books by status
	statusGroups := make(map[string][]models.Book)
	for _, book := range books {
		statusGroups[book.Status] = append(statusGroups[book.Status], book)
	}

	// Status order for display
	statusOrder := []string{"Want to Read", "Currently Reading", "Read"}

	for _, status := range statusOrder {
		booksInStatus, exists := statusGroups[status]
		if !exists || len(booksInStatus) == 0 {
			continue
		}

		// Status header
		pdf.SetFont("Arial", "B", 14)
		pdf.Cell(190, 10, status)
		pdf.Ln(12)

		// Books in this status
		pdf.SetFont("Arial", "", 10)
		for _, book := range booksInStatus {
			// Check if we need a new page
			if pdf.GetY() > 250 {
				pdf.AddPage()
			}

			// Book title
			pdf.SetFont("Arial", "B", 11)
			title := book.Title
			if len(title) > 80 {
				title = title[:80] + "..."
			}
			pdf.Cell(190, 6, title)
			pdf.Ln(6)

			// Author
			pdf.SetFont("Arial", "", 10)
			pdf.Cell(190, 5, fmt.Sprintf("by %s", book.Author))
			pdf.Ln(5)

			// Series if exists
			if book.Series != "" {
				pdf.Cell(190, 5, fmt.Sprintf("Series: %s", book.Series))
				pdf.Ln(5)
			}

			// Rating if exists
			if book.Rating != nil && *book.Rating > 0 {
				stars := strings.Repeat("★", *book.Rating) + strings.Repeat("☆", 10-*book.Rating)
				pdf.Cell(190, 5, fmt.Sprintf("Rating: %s (%d/10)", stars, *book.Rating))
				pdf.Ln(5)
			}

			// Type
			if book.Type != "" && book.Type != "book" {
				pdf.Cell(190, 5, fmt.Sprintf("Type: %s", strings.Title(book.Type)))
				pdf.Ln(5)
			}

			// Dates
			if book.StartedAt != "" || book.FinishedAt != "" {
				dateInfo := "Dates: "
				if book.StartedAt != "" {
					dateInfo += fmt.Sprintf("Started %s", book.StartedAt)
				}
				if book.FinishedAt != "" {
					if book.StartedAt != "" {
						dateInfo += ", "
					}
					dateInfo += fmt.Sprintf("Finished %s", book.FinishedAt)
				}
				pdf.Cell(190, 5, dateInfo)
				pdf.Ln(5)
			}

			// Tags
			if len(book.Tags) > 0 {
				tagsStr := strings.Join(book.Tags, ", ")
				if len(tagsStr) > 100 {
					tagsStr = tagsStr[:100] + "..."
				}
				pdf.Cell(190, 5, fmt.Sprintf("Tags: %s", tagsStr))
				pdf.Ln(5)
			}

			// Comments/Review
			if book.Comments != "" || book.Review != "" {
				comment := book.Comments
				if book.Review != "" {
					if comment != "" {
						comment += " | Review: " + book.Review
					} else {
						comment = "Review: " + book.Review
					}
				}
				if len(comment) > 150 {
					comment = comment[:150] + "..."
				}
				pdf.SetFont("Arial", "I", 9)
				pdf.Cell(190, 5, comment)
				pdf.Ln(5)
				pdf.SetFont("Arial", "", 10)
			}

			pdf.Ln(3) // Space between books
		}

		pdf.Ln(8) // Space between sections
	}

	// Create buffer and write PDF
	var buf bytes.Buffer
	err := pdf.Output(&buf)
	if err != nil {
		return nil, fmt.Errorf("failed to generate PDF: %v", err)
	}

	return buf.Bytes(), nil
}

func uploadToS3(ctx context.Context, data []byte, filename string) (string, error) {
	if bucketName == "" {
		return "", fmt.Errorf("EXPORTS_BUCKET_NAME environment variable not set")
	}

	// Upload file to S3
	_, err := s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(filename),
		Body:   bytes.NewReader(data),
		Metadata: map[string]string{
			"created-at": time.Now().UTC().Format(time.RFC3339),
		},
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload to S3: %v", err)
	}

	// Generate pre-signed URL (15 minutes expiry)
	presigner := s3.NewPresignClient(s3Client)
	request, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(filename),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = time.Minute * 15
	})
	if err != nil {
		return "", fmt.Errorf("failed to generate pre-signed URL: %v", err)
	}

	return request.URL, nil
}

func handler(ctx context.Context, request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	// Extract user ID from JWT claims
	userID, err := auth.GetUserID(request)
	if err != nil {
		slog.Error("failed to extract user ID", "error", err)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusUnauthorized,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Unauthorized: Could not extract user ID"}`,
		}, nil
	}

	// Parse request body
	var exportReq ExportRequest
	if request.Body != "" {
		if err := json.Unmarshal([]byte(request.Body), &exportReq); err != nil {
			return events.APIGatewayProxyResponse{
				StatusCode: http.StatusBadRequest,
				Headers: map[string]string{
					"Content-Type": "application/json",
				},
				Body: `{"error": "Invalid JSON in request body"}`,
			}, nil
		}
	}

	// Default format to CSV if not specified
	if exportReq.Format == "" {
		exportReq.Format = "csv"
	}

	// Validate format
	if exportReq.Format != "csv" && exportReq.Format != "json" && exportReq.Format != "pdf" {
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusBadRequest,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Invalid format. Supported formats: csv, json, pdf"}`,
		}, nil
	}

	// Get all user's books
	books, err := getAllUserBooks(ctx, userID, exportReq.Filters)
	if err != nil {
		slog.Error("failed to get user books", "error", err, "user_id", userID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Failed to retrieve books"}`,
		}, nil
	}

	// Generate export data
	var data []byte
	var fileExtension string

	switch exportReq.Format {
	case "csv":
		data, err = generateCSV(books)
		fileExtension = "csv"
	case "json":
		data, err = generateJSON(books)
		fileExtension = "json"
	case "pdf":
		data, err = generatePDF(books)
		fileExtension = "pdf"
	}

	if err != nil {
		slog.Error("failed to generate export data", "error", err, "format", exportReq.Format, "user_id", userID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Failed to generate export data"}`,
		}, nil
	}

	// Generate unique filename
	timestamp := time.Now().UTC().Format("20060102-150405")
	filename := fmt.Sprintf("exports/%s/books-%s.%s", userID, timestamp, fileExtension)

	// Upload to S3 and get signed URL
	downloadURL, err := uploadToS3(ctx, data, filename)
	if err != nil {
		slog.Error("failed to upload to S3", "error", err, "filename", filename, "user_id", userID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Failed to upload export file"}`,
		}, nil
	}

	// Prepare response
	response := ExportResponse{
		DownloadURL: downloadURL,
		Format:      exportReq.Format,
		Filename:    fmt.Sprintf("books-%s.%s", timestamp, fileExtension),
		ExpiresAt:   time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339),
	}

	responseBody, err := json.Marshal(response)
	if err != nil {
		slog.Error("failed to marshal response", "error", err, "user_id", userID)
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Headers: map[string]string{
				"Content-Type": "application/json",
			},
			Body: `{"error": "Failed to generate response"}`,
		}, nil
	}

	return events.APIGatewayProxyResponse{
		StatusCode: http.StatusOK,
		Headers: map[string]string{
			"Content-Type": "application/json",
		},
		Body: string(responseBody),
	}, nil
}

func main() {
	if os.Getenv("LAMBDA_TASK_ROOT") == "" {
		// Local testing
		fmt.Println("--- Local execution mode ---")
		fmt.Println("Set EXPORTS_BUCKET_NAME environment variable for S3 operations")

		// Create a test request
		testReq := events.APIGatewayProxyRequest{
			Body: `{"format": "csv"}`,
			RequestContext: events.APIGatewayProxyRequestContext{
				Authorizer: map[string]interface{}{
					"jwt": map[string]interface{}{
						"claims": map[string]interface{}{
							"sub": "test-user-id",
						},
					},
				},
			},
		}

		response, err := handler(context.Background(), testReq)
		if err != nil {
			slog.Error("handler failed", "error", err)
			os.Exit(1)
		}

		fmt.Printf("Status Code: %d\n", response.StatusCode)
		fmt.Printf("Response Body: %s\n", response.Body)
	} else {
		lambda.Start(handler)
	}
}
