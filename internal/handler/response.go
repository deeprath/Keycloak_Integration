package handler

import "github.com/gin-gonic/gin"

type SuccessResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
}

type ErrorResponse struct {
	Success bool      `json:"success"`
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

func OK(c *gin.Context, data interface{}, message string) {
	c.JSON(200, SuccessResponse{
		Success: true,
		Data:    data,
		Message: message,
	})
}

func Created(c *gin.Context, data interface{}, message string) {
	c.JSON(201, SuccessResponse{
		Success: true,
		Data:    data,
		Message: message,
	})
}

func Error(c *gin.Context, err *APIError) {
	response := ErrorResponse{
		Success: false,
		Code:    err.Code,
		Message: err.Message,
	}
	if err.Details.Field != "" {
		response.Details = err.Details
	}
	c.JSON(err.StatusCode, response)
}

func ErrorWithDetails(c *gin.Context, err *APIError, details interface{}) {
	response := ErrorResponse{
		Success: false,
		Code:    err.Code,
		Message: err.Message,
		Details: details,
	}
	c.JSON(err.StatusCode, response)
}
