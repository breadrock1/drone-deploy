package form

// Success example
type Success struct {
	Status  int    `json:"status" example:"200"`
	Message string `json:"message" example:"Done"`
}

func SuccessResponse(msg string) Success {
	return Success{
		Status:  200,
		Message: msg,
	}
}

// BadRequestError example
type BadRequestError struct {
	Status  int    `json:"status" example:"400"`
	Message string `json:"message" example:"Bad Request message"`
}

// NotFoundError example
type NotFoundError struct {
	Status  int    `json:"status" example:"404"`
	Message string `json:"message" example:"Not found"`
}

// InternalServerError example
type InternalServerError struct {
	Status  int    `json:"status" example:"500"`
	Message string `json:"message" example:"Internal server error message"`
}
