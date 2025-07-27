package models

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

// Book status constants
const (
	StatusWantToRead = "WANT_TO_READ"
	StatusReading    = "READING"
	StatusRead       = "READ"
)

var ValidStatuses = map[string]bool{
	StatusWantToRead: true,
	StatusReading:    true,
	StatusRead:       true,
}

// Book represents the complete book record for DynamoDB storage
type Book struct {
	// DynamoDB keys
	PK string `dynamodbav:"PK" json:"-"`
	SK string `dynamodbav:"SK" json:"-"`

	// Core fields
	ID     string `dynamodbav:"id" json:"id"`
	Title  string `dynamodbav:"Title" json:"title"`
	Author string `dynamodbav:"Author" json:"author"`

	// Optional fields
	Series     string   `dynamodbav:"Series,omitempty" json:"series,omitempty"`
	Status     string   `dynamodbav:"status" json:"status"`
	Rating     *int     `dynamodbav:"rating,omitempty" json:"rating,omitempty"`
	Review     string   `dynamodbav:"review,omitempty" json:"review,omitempty"`
	Tags       []string `dynamodbav:"tags,omitempty" json:"tags,omitempty"`
	StartedAt  string   `dynamodbav:"started_at,omitempty" json:"started_at,omitempty"`
	FinishedAt string   `dynamodbav:"finished_at,omitempty" json:"finished_at,omitempty"`
	Thumbnail  string   `dynamodbav:"thumbnail,omitempty" json:"thumbnail,omitempty"`
	Type       string   `dynamodbav:"type,omitempty" json:"type,omitempty"`
	Comments   string   `dynamodbav:"comments,omitempty" json:"comments,omitempty"`
}

// CreateRequest represents a request to create a new book
type CreateRequest struct {
	Title      string   `json:"title" validate:"required"`
	Author     string   `json:"author" validate:"required"`
	Series     string   `json:"series,omitempty"`
	Status     string   `json:"status,omitempty"`
	Rating     *int     `json:"rating,omitempty"`
	Review     string   `json:"review,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	Thumbnail  string   `json:"thumbnail,omitempty"`
	Type       string   `json:"type,omitempty"`
	Comments   string   `json:"comments,omitempty"`
}

// UpdateRequest represents a request to update an existing book
type UpdateRequest struct {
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

// APIResponse represents the book data returned by API endpoints
type APIResponse struct {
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
	Thumbnail  string   `json:"thumbnail,omitempty"`
	Type       string   `json:"type,omitempty"`
	Comments   string   `json:"comments,omitempty"`
}

// UserPK generates the partition key for a user
func UserPK(userID string) string {
	return "USER#" + userID
}

// BookSK generates the sort key for a book
func BookSK(bookID string) string {
	return "BOOK#" + bookID
}

// DynamoDBKeys returns the PK and SK for DynamoDB operations
func DynamoDBKeys(userID, bookID string) (string, string) {
	return UserPK(userID), BookSK(bookID)
}

// NewBook creates a new Book from a CreateRequest
func NewBook(userID string, req CreateRequest) (*Book, error) {
	if err := ValidateCreateRequest(req); err != nil {
		return nil, err
	}

	bookID := uuid.New().String()

	// Set default status if not provided
	status := req.Status
	if status == "" {
		status = StatusWantToRead
	}

	return &Book{
		PK:         UserPK(userID),
		SK:         BookSK(bookID),
		ID:         bookID,
		Title:      req.Title,
		Author:     req.Author,
		Series:     req.Series,
		Status:     status,
		Rating:     req.Rating,
		Review:     req.Review,
		Tags:       req.Tags,
		StartedAt:  req.StartedAt,
		FinishedAt: req.FinishedAt,
		Thumbnail:  req.Thumbnail,
		Type:       req.Type,
		Comments:   req.Comments,
	}, nil
}

// ToAPIResponse converts a Book to APIResponse
func (b *Book) ToAPIResponse() APIResponse {
	return APIResponse{
		ID:         b.ID,
		Title:      b.Title,
		Author:     b.Author,
		Series:     b.Series,
		Status:     b.Status,
		Rating:     b.Rating,
		Review:     b.Review,
		Tags:       b.Tags,
		StartedAt:  b.StartedAt,
		FinishedAt: b.FinishedAt,
		Thumbnail:  b.Thumbnail,
		Type:       b.Type,
		Comments:   b.Comments,
	}
}

// ToAPIResponseList converts a slice of Books to APIResponse slice
func ToAPIResponseList(books []Book) []APIResponse {
	apiBooks := make([]APIResponse, len(books))
	for i, book := range books {
		apiBooks[i] = book.ToAPIResponse()
	}
	return apiBooks
}

// ApplyUpdate applies an UpdateRequest to an existing Book
func (b *Book) ApplyUpdate(req UpdateRequest) error {
	if err := ValidateUpdateRequest(req); err != nil {
		return err
	}

	if req.Title != nil {
		b.Title = *req.Title
	}
	if req.Author != nil {
		b.Author = *req.Author
	}
	if req.Series != nil {
		b.Series = *req.Series
	}
	if req.Status != nil {
		b.Status = *req.Status
	}
	if req.Rating != nil {
		b.Rating = req.Rating
	}
	if req.Review != nil {
		b.Review = *req.Review
	}
	if req.Tags != nil {
		b.Tags = req.Tags
	}
	if req.StartedAt != nil {
		b.StartedAt = *req.StartedAt
	}
	if req.FinishedAt != nil {
		b.FinishedAt = *req.FinishedAt
	}
	if req.Thumbnail != nil {
		b.Thumbnail = *req.Thumbnail
	}
	if req.Type != nil {
		b.Type = *req.Type
	}
	if req.Comments != nil {
		b.Comments = *req.Comments
	}

	return nil
}

// ValidateCreateRequest validates a CreateRequest
func ValidateCreateRequest(req CreateRequest) error {
	if req.Title == "" {
		return fmt.Errorf("title is required")
	}
	if req.Author == "" {
		return fmt.Errorf("author is required")
	}
	if req.Status != "" && !ValidStatuses[req.Status] {
		return fmt.Errorf("invalid status. Must be one of: WANT_TO_READ, READING, READ")
	}
	return nil
}

// ValidateUpdateRequest validates an UpdateRequest
func ValidateUpdateRequest(req UpdateRequest) error {
	if req.Status != nil && !ValidStatuses[*req.Status] {
		return fmt.Errorf("invalid status. Must be one of: WANT_TO_READ, READING, READ")
	}
	return nil
}

// ValidateStatus validates a status string
func ValidateStatus(status string) error {
	if !ValidStatuses[status] {
		return fmt.Errorf("invalid status. Must be one of: WANT_TO_READ, READING, READ")
	}
	return nil
}

// DynamoDBAttributeMap returns the book as a DynamoDB attribute map
func (b *Book) DynamoDBAttributeMap() (map[string]types.AttributeValue, error) {
	return attributevalue.MarshalMap(b)
}

// FromDynamoDBAttributeMap creates a Book from DynamoDB attributes
func FromDynamoDBAttributeMap(attrs map[string]types.AttributeValue) (*Book, error) {
	var book Book
	err := attributevalue.UnmarshalMap(attrs, &book)
	return &book, err
}

// FromDynamoDBAttributeMapList creates a Book slice from DynamoDB attributes
func FromDynamoDBAttributeMapList(items []map[string]types.AttributeValue) ([]Book, error) {
	books := make([]Book, len(items))
	for i, item := range items {
		if err := attributevalue.UnmarshalMap(item, &books[i]); err != nil {
			return nil, err
		}
	}
	return books, nil
}